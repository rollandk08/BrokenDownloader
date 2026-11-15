package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/brokendownloader/flux/internal/model"
)

func (e *Engine) run(d model.Download, j *job) {
	defer e.wg.Done()
	cfg, _ := e.Settings()
	client := newClient(cfg)
	defer client.CloseIdleConnections()
	statsDone := make(chan struct{})
	statsExited := make(chan struct{})
	id := d.ID
	j.total.Store(d.Total)
	go func() {
		defer close(statsExited)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		last := j.completed.Load()
		at := time.Now()
		for {
			select {
			case <-statsDone:
				return
			case <-ticker.C:
				now := time.Now()
				current := j.completed.Load()
				speed := float64(current-last) / now.Sub(at).Seconds()
				if speed < 0 {
					speed = 0
				}
				j.speed.Store(math.Float64bits(speed))
				if speed > 0 && j.total.Load() > 0 {
					j.eta.Store(int64(float64(j.total.Load()-current) / speed))
				}
				last = current
				at = now
				e.changed(id)
			}
		}
	}()
	err := e.transfer(&d, j, client, cfg)
	close(statsDone)
	<-statsExited
	e.mu.Lock()
	reason := j.reason
	if err != nil {
		if j.ctx.Err() != nil {
			d.Status = reason
			if d.Status == "" {
				d.Status = "paused"
			}
			d.Error = ""
		} else {
			d.Status = "failed"
			d.Error = safeError(err)
		}
	} else {
		d.Status = "completed"
		d.Error = ""
	}
	d.Speed = 0
	d.ETA = -1
	if segs, readErr := e.s.Segments(d.ID); readErr == nil {
		d.Completed = 0
		for _, x := range segs {
			d.Completed += x.Completed
		}
	}
	if d.Status == "completed" {
		d.Completed = d.Total
	}
	saveErr := e.s.Save(&d)
	delete(e.jobs, d.ID)
	e.mu.Unlock()
	j.cancel()
	if saveErr != nil {
		e.publish(model.Event{Type: "error", Message: saveErr.Error()})
	}
	_ = e.s.Event(d.ID, d.Status, d.Error)
	if d.Status == "completed" && saveErr == nil {
		if cleanupErr := e.removeParts(d.ID); cleanupErr != nil {
			_ = e.s.Event(d.ID, "cleanup", safeError(cleanupErr))
		}
	}
	e.publish(model.Event{Type: "download", Download: &d})
	close(j.done)
	e.notify()
}

func (e *Engine) setStatus(d *model.Download, status string) error {
	d.Status = status
	d.Error = ""
	if err := e.s.Save(d); err != nil {
		return err
	}
	e.changed(d.ID)
	return nil
}

func (e *Engine) transfer(d *model.Download, j *job, c *http.Client, cfg model.Settings) error {
	if recovered, err := e.recoverPublished(j.ctx, d); err != nil {
		return err
	} else if recovered {
		j.total.Store(d.Total)
		j.completed.Store(d.Completed)
		return nil
	}
	if err := e.setStatus(d, "probing"); err != nil {
		return err
	}
	if d.Stream != "" && d.Stream != DirectFile {
		if strings.HasPrefix(d.Stream, "youtube:") {
			return e.transferYouTube(d, j, c, cfg)
		}
		return e.transferHLS(d, j, c, cfg)
	}
	var r remote
	var err error
	for attempt := 0; attempt <= cfg.Retries; attempt++ {
		r, err = probe(j.ctx, c, *d, cfg)
		if err == nil {
			break
		}
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		if !transient(err) || attempt == cfg.Retries {
			return err
		}
		if err = sleepContext(j.ctx, retryDelay(err, attempt)); err != nil {
			return err
		}
	}
	// Without a durable validator, restarting one full response is the only safe resume policy.
	if validator(r) == "" {
		r.ranges = false
	}
	segs, err := e.s.Segments(d.ID)
	if err != nil {
		return err
	}
	reuse := sameRemote(*d, r) && r.ranges && validSegments(e.tempRoot, d.ID, r.total, segs)
	if !reuse {
		if err = e.removeParts(d.ID); err != nil {
			return err
		}
		segs = e.plan(d.ID, r, cfg.ConnectionsPerDownload)
		if err = e.s.ReplaceSegments(d.ID, segs); err != nil {
			return err
		}
	}
	d.Total = r.total
	j.total.Store(r.total)
	d.ETag = r.etag
	d.LastModified = r.modified
	d.Completed = 0
	for i := range segs {
		if err = ownedFile(e.tempRoot, segs[i].Path); err != nil {
			return err
		}
		st, statErr := os.Stat(segs[i].Path)
		if statErr != nil && (!os.IsNotExist(statErr) || segs[i].Completed > 0) {
			segs[i].Completed = 0
			if err = e.s.SaveSegment(segs[i]); err != nil {
				return err
			}
		} else if statErr == nil && st.Size() < segs[i].Completed {
			segs[i].Completed = 0
			if err = e.s.SaveSegment(segs[i]); err != nil {
				return err
			}
		} else if statErr == nil && st.Size() > segs[i].Completed {
			f, openErr := os.OpenFile(segs[i].Path, os.O_RDWR, 0600)
			if openErr != nil {
				return openErr
			}
			trimErr := f.Truncate(segs[i].Completed)
			if trimErr == nil {
				trimErr = f.Sync()
			}
			_ = f.Close()
			if trimErr != nil {
				return trimErr
			}
		}
		d.Completed += segs[i].Completed
	}
	j.completed.Store(d.Completed)
	if err = e.setStatus(d, "downloading"); err != nil {
		return err
	}
	// One bounded restart handles servers that stop honoring ranges or change validators mid-flight.
	for generation := 0; generation < 2; generation++ {
		err = e.fetchAll(j, c, *d, r, segs, cfg)
		if err == nil {
			break
		}
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		if (!errors.Is(err, errChanged) && !errors.Is(err, errRanges)) || generation == 1 {
			return err
		}
		cause := err
		if err = e.removeParts(d.ID); err != nil {
			return err
		}
		if errors.Is(cause, errRanges) {
			r.ranges = false
		} else {
			r, err = probe(j.ctx, c, *d, cfg)
			if err != nil {
				return err
			}
			if validator(r) == "" {
				r.ranges = false
			}
		}
		segs = e.plan(d.ID, r, cfg.ConnectionsPerDownload)
		if err = e.s.ReplaceSegments(d.ID, segs); err != nil {
			return err
		}
		d.Total = r.total
		j.total.Store(r.total)
		d.ETag = r.etag
		d.LastModified = r.modified
		d.Completed = 0
		j.completed.Store(0)
		if err = e.s.Save(d); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	if err = j.ctx.Err(); err != nil {
		return err
	}
	if d.Total < 0 {
		d.Total = j.completed.Load()
	}
	if err = e.setStatus(d, "assembling"); err != nil {
		return err
	}
	if err = e.assemble(j.ctx, d, segs); err != nil {
		return err
	}
	return nil
}

func validSegments(root, id string, total int64, segs []model.Segment) bool {
	if total < 0 || len(segs) == 0 {
		return false
	}
	pos := int64(0)
	for i, x := range segs {
		expected := filepath.Join(root, id, fmt.Sprintf("part.%04d", i))
		if x.DownloadID != id || filepath.Clean(x.Path) != expected || x.Start != pos || x.End < x.Start || x.End > total || x.Completed < 0 || x.Completed > x.End-x.Start {
			return false
		}
		pos = x.End
	}
	return pos == total
}
func (e *Engine) plan(id string, r remote, connections int) []model.Segment {
	n := 1
	if r.ranges && r.total > 0 {
		n = min(connections, int((r.total-1)/65536+1))
		if n < 1 {
			n = 1
		}
	}
	out := make([]model.Segment, n)
	for i := 0; i < n; i++ {
		start, end := int64(0), r.total
		if r.total >= 0 {
			start = (r.total/int64(n))*int64(i) + min(int64(i), r.total%int64(n))
			end = (r.total/int64(n))*int64(i+1) + min(int64(i+1), r.total%int64(n))
		}
		out[i] = model.Segment{ID: newID(), DownloadID: id, Start: start, End: end, Path: filepath.Join(e.tempRoot, id, fmt.Sprintf("part.%04d", i))}
	}
	return out
}
func (e *Engine) fetchAll(j *job, c *http.Client, d model.Download, r remote, segs []model.Segment, cfg model.Settings) error {
	ctx, cancel := context.WithCancel(j.ctx)
	defer cancel()
	var wg sync.WaitGroup
	var first error
	var once sync.Once
	for i := range segs {
		wg.Add(1)
		go func(x *model.Segment) {
			defer wg.Done()
			if err := e.fetchSegment(ctx, j, c, d, r, x, cfg); err != nil {
				once.Do(func() { first = err; cancel() })
			}
		}(&segs[i])
	}
	wg.Wait()
	return first
}

func (e *Engine) fetchSegment(ctx context.Context, j *job, c *http.Client, d model.Download, r remote, x *model.Segment, cfg model.Settings) error {
	for attempt := 0; attempt <= cfg.Retries; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if x.End >= 0 && x.Completed == x.End-x.Start {
			return nil
		}
		err := e.copySegment(ctx, j, c, d, r, x, cfg)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !transient(err) || attempt == cfg.Retries {
			return err
		}
		if validator(r) == "" {
			j.completed.Add(-x.Completed)
			x.Completed = 0
			if err = e.s.SaveSegment(*x); err != nil {
				return err
			}
		}
		if err = sleepContext(ctx, retryDelay(err, attempt)); err != nil {
			return err
		}
	}
	return errors.New("reintentos agotados")
}

func (e *Engine) copySegment(ctx context.Context, j *job, c *http.Client, d model.Download, r remote, x *model.Segment, cfg model.Settings) (retErr error) {
	if err := ownedFile(e.tempRoot, x.Path); err != nil {
		return err
	}
	if _, err := safeDirectory(filepath.Dir(x.Path), true); err != nil {
		return err
	}
	f, err := os.OpenFile(x.Path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = f.Truncate(x.Completed); err != nil {
		return err
	}
	if _, err = f.Seek(x.Completed, io.SeekStart); err != nil {
		return err
	}
	checkpoint := func() error {
		if err := f.Sync(); err != nil {
			return err
		}
		return e.s.SaveSegment(*x)
	}
	defer func() {
		if err := checkpoint(); err != nil && retErr == nil {
			retErr = err
		}
	}()
	headers := http.Header{}
	start := x.Start + x.Completed
	if r.ranges {
		headers.Set("Range", fmt.Sprintf("bytes=%d-%d", start, x.End-1))
		headers.Set("If-Range", validator(r))
	}
	resp, err := request(ctx, c, d.URL, headers, cfg.TimeoutSeconds)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := validateDirectResponse(d, resp); err != nil {
		return err
	}
	if resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" {
		return errors.New("la respuesta está comprimida y no admite posiciones fiables")
	}
	if (r.etag != "" && resp.Header.Get("ETag") != "" && r.etag != resp.Header.Get("ETag")) || (r.modified != "" && resp.Header.Get("Last-Modified") != "" && r.modified != resp.Header.Get("Last-Modified")) {
		return errChanged
	}
	if r.ranges {
		if resp.StatusCode == http.StatusOK {
			return errRanges
		}
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return errChanged
		}
		if resp.StatusCode != http.StatusPartialContent {
			return responseFailure(resp)
		}
		a, b, total, err := rangeInfo(resp.Header.Get("Content-Range"))
		if err != nil || a != start || b != x.End-1 || total != r.total {
			return errChanged
		}
		expected := x.End - start
		if resp.ContentLength >= 0 && resp.ContentLength != expected {
			return errChanged
		}
	} else {
		if resp.StatusCode != http.StatusOK {
			return responseFailure(resp)
		}
		if x.Completed != 0 {
			return errChanged
		}
		if r.total >= 0 && resp.ContentLength >= 0 && resp.ContentLength != r.total {
			return errChanged
		}
	}
	bufSize := 64 * 1024
	if cfg.SpeedLimit > 0 {
		bufSize = int(min(int64(bufSize), max(int64(1), cfg.SpeedLimit/10)))
	}
	buf := make([]byte, bufSize)
	lastCheckpoint := time.Now()
	lastSaved := x.Completed
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if x.End >= 0 && x.Completed+int64(n) > x.End-x.Start {
				return errChanged
			}
			if err = e.throttle(ctx, n); err != nil {
				return err
			}
			written, writeErr := f.Write(buf[:n])
			x.Completed += int64(written)
			j.completed.Add(int64(written))
			if writeErr != nil {
				return writeErr
			}
			if written != n {
				return io.ErrShortWrite
			}
			if time.Since(lastCheckpoint) >= time.Second || x.Completed-lastSaved >= 1024*1024 {
				if err = checkpoint(); err != nil {
					return err
				}
				lastCheckpoint = time.Now()
				lastSaved = x.Completed
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return readErr
			}
			if x.End >= 0 && x.Completed != x.End-x.Start {
				return io.ErrUnexpectedEOF
			}
			break
		}
		if n == 0 {
			if err = sleepContext(ctx, time.Millisecond); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) assemble(ctx context.Context, d *model.Download, segs []model.Segment) (retErr error) {
	if _, err := safeDirectory(d.Directory, false); err != nil {
		return err
	}
	if err := validFilename(d.Filename); err != nil {
		return err
	}
	destination := filepath.Join(d.Directory, d.Filename)
	if _, err := os.Lstat(destination); err == nil {
		return errors.New("el destino ya existe; no se sobrescribió")
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp := filepath.Join(d.Directory, ".flux-"+d.ID+".assembling")
	if err := ownedFile(d.Directory, tmp); err != nil {
		return err
	}
	if _, err := os.Lstat(tmp); err == nil {
		if err = os.Remove(tmp); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		if retErr != nil {
			_ = os.Remove(tmp)
		}
	}()
	h := sha256.New()
	total := int64(0)
	buf := make([]byte, 128*1024)
	for _, x := range segs {
		if err = ctx.Err(); err != nil {
			return err
		}
		if x.End == x.Start {
			continue
		}
		if err = ownedFile(e.tempRoot, x.Path); err != nil {
			return err
		}
		in, err := os.Open(x.Path)
		if err != nil {
			return err
		}
		for {
			if err = ctx.Err(); err != nil {
				in.Close()
				return err
			}
			n, rerr := in.Read(buf)
			if n > 0 {
				if _, err = f.Write(buf[:n]); err != nil {
					in.Close()
					return err
				}
				h.Write(buf[:n])
				total += int64(n)
			}
			if rerr != nil {
				in.Close()
				if rerr != io.EOF {
					return rerr
				}
				break
			}
		}
	}
	if total != d.Total {
		return fmt.Errorf("tamaño ensamblado inconsistente: %d / %d", total, d.Total)
	}
	if d.ExpectedSHA256 != "" && hex.EncodeToString(h.Sum(nil)) != d.ExpectedSHA256 {
		return errors.New("SHA-256 no coincide; se conservaron las partes para revisar o reintentar")
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = e.writeFinalManifest(d, hex.EncodeToString(h.Sum(nil))); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if _, err = safeDirectory(d.Directory, false); err != nil {
		return err
	}
	if d.Stream == DirectFile {
		if err := markInternetFile(tmp); err != nil {
			return fmt.Errorf("no se pudo aplicar la marca de archivo de Internet: %w", err)
		}
	}
	if err = publishFile(tmp, destination); err != nil {
		return fmt.Errorf("publicar archivo sin sobrescribir: %w", err)
	}
	if dir, err := os.Open(d.Directory); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}
