package engine

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/store"
)

type job struct {
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	reason    string
	completed atomic.Int64
	total     atomic.Int64
	speed     atomic.Uint64
	eta       atomic.Int64
}
type Engine struct {
	youtube  map[string]youtubeContext
	s        *store.Store
	tempRoot string
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	actionMu sync.Mutex
	settings model.Settings
	jobs     map[string]*job
	subs     map[chan model.Event]struct{}
	wake     chan struct{}
	closed   bool
	wg       sync.WaitGroup
	rateMu   sync.Mutex
	rateNext time.Time
}

func New(s *store.Store, tempRoot string) (*Engine, error) {
	root, err := safeDirectory(tempRoot, true)
	if err != nil {
		return nil, err
	}
	cfg, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if err = validateSettings(cfg); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{s: s, tempRoot: root, ctx: ctx, cancel: cancel, settings: cfg, jobs: map[string]*job{}, subs: map[chan model.Event]struct{}{}, wake: make(chan struct{}, 1)}
	list, err := s.List()
	if err != nil {
		cancel()
		return nil, err
	}
	for _, d := range list {
		if d.Status != "completed" && d.Status != "failed" && d.Status != "cancelled" && d.Status != "paused" {
			d.Status = "paused"
			d.Speed = 0
			d.ETA = -1
			if err = s.Save(&d); err != nil {
				cancel()
				return nil, err
			}
		}
	}
	e.wg.Add(1)
	go e.scheduler()
	return e, nil
}
func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	for _, j := range e.jobs {
		j.reason = "paused"
		j.cancel()
	}
	e.cancel()
	e.mu.Unlock()
	e.wg.Wait()
	e.mu.Lock()
	for ch := range e.subs {
		close(ch)
		delete(e.subs, ch)
	}
	e.mu.Unlock()
	return nil
}
func (e *Engine) notify() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}
func (e *Engine) Settings() (model.Settings, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings, nil
}
func (e *Engine) UpdateSettings(s model.Settings) error {
	if err := validateSettings(s); err != nil {
		return err
	}
	if err := e.s.SaveSettings(s); err != nil {
		return err
	}
	e.mu.Lock()
	e.settings = s
	e.mu.Unlock()
	e.rateMu.Lock()
	e.rateNext = time.Time{}
	e.rateMu.Unlock()
	e.publish(model.Event{Type: "settings", Settings: &s})
	e.notify()
	return nil
}
func (e *Engine) List() ([]model.Download, error) {
	ds, err := e.s.List()
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range ds {
		if j := e.jobs[ds[i].ID]; j != nil {
			ds[i].Completed = j.completed.Load()
			ds[i].Speed = math.Float64frombits(j.speed.Load())
			ds[i].ETA = j.eta.Load()
		}
	}
	return ds, nil
}
func (e *Engine) Get(id string) (model.Download, error) {
	d, err := e.s.Get(id)
	if err != nil {
		return d, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if j := e.jobs[id]; j != nil {
		d.Completed = j.completed.Load()
		d.Speed = math.Float64frombits(j.speed.Load())
		d.ETA = j.eta.Load()
	}
	return d, nil
}
func (e *Engine) Subscribe() (<-chan model.Event, func()) {
	ch := make(chan model.Event, 32)
	e.mu.Lock()
	if e.closed {
		close(ch)
	} else {
		e.subs[ch] = struct{}{}
	}
	e.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			e.mu.Lock()
			if _, ok := e.subs[ch]; ok {
				delete(e.subs, ch)
				close(ch)
			}
			e.mu.Unlock()
		})
	}
}
func (e *Engine) publish(event model.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.subs {
		select {
		case ch <- event:
		default:
		}
	}
}
func (e *Engine) changed(id string) {
	if d, err := e.Get(id); err == nil {
		e.publish(model.Event{Type: "download", Download: &d})
	}
}

func (e *Engine) Add(req model.AddRequest) ([]model.Download, error) {
	if len(req.URLs) == 0 {
		return nil, errors.New("añade al menos una URL")
	}
	if len(req.URLs) > 1 && (req.Filename != "" || req.ExpectedSHA256 != "") {
		return nil, errors.New("nombre y SHA-256 personalizado requieren una sola URL")
	}
	if err := validateHash(req.ExpectedSHA256); err != nil {
		return nil, err
	}
	if req.Stream != "" && (len(req.URLs) != 1 || (req.Stream != DirectFile && streamExtension(req.Stream) == "")) {
		return nil, errors.New("formato de streaming inválido")
	}
	cfg, _ := e.Settings()
	dir := req.Directory
	if dir == "" {
		dir = cfg.DownloadDirectory
	}
	root, err := safeDirectory(dir, true)
	if err != nil {
		return nil, err
	}
	out := make([]model.Download, 0, len(req.URLs))
	seen := map[string]bool{}
	for _, raw := range req.URLs {
		u, err := validateURL(raw)
		if err != nil {
			return nil, err
		}
		name := req.Filename
		if req.Stream == "" {
			if _, err := youtubeURL(raw); err == nil {
				return nil, errors.New("este enlace abre una página de YouTube. Abre el video en el navegador y elige el formato desde la extensión BrokenDownloader")
			}
		}
		if strings.HasPrefix(req.Stream, "youtube:") {
			canonical, err := youtubeURL(raw)
			if err != nil {
				return nil, err
			}
			u, _ = validateURL(canonical)
			if name == "" {
				name = "YouTube-" + u.Query().Get("v") + "-" + strings.Split(req.Stream, ":")[1]
			}
		}
		if name == "" {
			name = path.Base(u.Path)
			if name == "/" || name == "." || name == "" {
				name = "download"
			}
		}
		if ext := streamExtension(req.Stream); ext != "" && !strings.EqualFold(path.Ext(name), ext) {
			if req.Filename == "" && path.Ext(name) != "" {
				name = strings.TrimSuffix(name, path.Ext(name))
			}
			name += ext
		}
		if err = validFilename(name); err != nil {
			return nil, err
		}
		dir := root
		if req.Directory == "" {
			dir, err = safeDirectory(filepath.Join(root, downloadCategory(name)), true)
			if err != nil {
				return nil, err
			}
		}
		key := strings.ToLower(filepath.Join(dir, name))
		if seen[key] {
			return nil, fmt.Errorf("destino duplicado en el lote: %s", name)
		}
		seen[key] = true
		if _, err = os.Lstat(filepath.Join(dir, name)); err == nil {
			return nil, fmt.Errorf("el archivo ya existe: %s", name)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		status := "queued"
		if req.StartPaused {
			status = "paused"
		}
		out = append(out, model.Download{ID: newID(), URL: u.String(), Stream: req.Stream, Filename: name, Directory: dir, Status: status, Total: -1, ETA: -1, ExpectedSHA256: strings.ToLower(req.ExpectedSHA256)})
	}
	// Reserve all destinations before waking the scheduler; roll back this batch on failure.
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, errors.New("motor cerrado")
	}
	for i := range out {
		if err = e.s.Save(&out[i]); err != nil {
			for j := 0; j < i; j++ {
				_ = e.s.Delete(out[j].ID)
			}
			e.mu.Unlock()
			return nil, fmt.Errorf("destino ya reservado o no disponible: %w", err)
		}
	}
	e.mu.Unlock()
	for i := range out {
		d := out[i]
		e.publish(model.Event{Type: "download", Download: &d})
		_ = e.s.Event(d.ID, "added", "Descarga añadida")
	}
	e.notify()
	return out, nil
}
func (e *Engine) Action(id, action string) error {
	e.actionMu.Lock()
	defer e.actionMu.Unlock()
	switch action {
	case "pause", "resume", "cancel", "delete", "retry", "restart":
	default:
		return errors.New("acción desconocida")
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errors.New("motor cerrado")
	}
	j := e.jobs[id]
	interrupt := action == "pause" || action == "cancel" || action == "delete" || action == "restart"
	if j != nil && interrupt {
		j.reason = "paused"
		if action != "pause" {
			j.reason = "cancelled"
		}
		j.cancel()
	}
	e.mu.Unlock()
	if j != nil && interrupt {
		<-j.done
	}
	e.mu.Lock()
	d, err := e.s.Get(id)
	if err != nil {
		e.mu.Unlock()
		return err
	}
	if action == "cancel" && d.Status == "completed" {
		e.mu.Unlock()
		return nil
	}
	if action == "resume" || action == "retry" || action == "restart" {
		if e.jobs[id] != nil {
			e.mu.Unlock()
			return nil
		}
		if d.Status == "completed" {
			e.mu.Unlock()
			return errors.New("la descarga ya está completa")
		}
		if action == "restart" {
			if err = e.removeParts(id); err == nil {
				err = e.s.ReplaceSegments(id, nil)
			}
			if err != nil {
				e.mu.Unlock()
				return err
			}
			d.Completed, d.Total, d.ETag, d.LastModified = 0, -1, "", ""
		}
		d.Status = "queued"
		d.Error = ""
	} else if action == "pause" {
		if d.Status != "completed" && d.Status != "failed" && d.Status != "cancelled" {
			d.Status = "paused"
		}
	} else if action == "cancel" {
		if d.Status != "completed" {
			d.Status = "cancelled"
		}
	}
	if action == "delete" {
		err = e.s.Delete(id)
	} else {
		d.Speed = 0
		d.ETA = -1
		err = e.s.Save(&d)
	}
	e.mu.Unlock()
	if err != nil {
		return err
	}
	if action == "cancel" || action == "delete" {
		if err = e.removeParts(id); err != nil {
			return err
		}
		if action == "cancel" {
			_ = e.s.ReplaceSegments(id, nil)
			d.Completed = 0
			_ = e.s.Save(&d)
		}
	}
	if action == "delete" {
		e.publish(model.Event{Type: "deleted", Message: id})
	} else {
		e.changed(id)
	}
	e.notify()
	return nil
}
func (e *Engine) scheduler() {
	defer e.wg.Done()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
		case <-e.wake:
		}
		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			return
		}
		ds, err := e.s.List()
		if err == nil {
			for _, d := range ds {
				if len(e.jobs) >= e.settings.ConcurrentDownloads {
					break
				}
				if d.Status != "queued" || e.jobs[d.ID] != nil {
					continue
				}
				ctx, cancel := context.WithCancel(e.ctx)
				j := &job{ctx: ctx, cancel: cancel, done: make(chan struct{})}
				j.completed.Store(d.Completed)
				j.eta.Store(-1)
				e.jobs[d.ID] = j
				e.wg.Add(1)
				go e.run(d, j)
			}
		}
		e.mu.Unlock()
	}
}
func (e *Engine) removeParts(id string) error {
	decoded, decodeErr := hex.DecodeString(id)
	if decodeErr != nil || len(decoded) != 16 {
		return errors.New("identificador de descarga inválido")
	}
	dir := filepath.Join(e.tempRoot, id)
	if err := checkAncestors(dir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	rel, err := filepath.Rel(e.tempRoot, dir)
	if err != nil || rel != id {
		return errors.New("ruta temporal inválida")
	}
	return os.RemoveAll(dir)
}
func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func (e *Engine) throttle(ctx context.Context, n int) error {
	e.mu.Lock()
	limit := e.settings.SpeedLimit
	e.mu.Unlock()
	if limit == 0 {
		return ctx.Err()
	}
	e.rateMu.Lock()
	now := time.Now()
	if e.rateNext.Before(now) {
		e.rateNext = now
	}
	e.rateNext = e.rateNext.Add(time.Duration(float64(n) / float64(limit) * float64(time.Second)))
	wait := time.Until(e.rateNext)
	e.rateMu.Unlock()
	if wait > 0 {
		return sleepContext(ctx, wait)
	}
	return ctx.Err()
}
