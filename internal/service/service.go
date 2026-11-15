package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/engine"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/platform"
	"github.com/brokendownloader/flux/internal/sabr"
	"github.com/brokendownloader/flux/internal/store"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

type Service struct {
	Store            *store.Store
	Engine           *engine.Engine
	Browsers         *browser.Service
	mu               sync.Mutex
	queueMu          sync.Mutex
	active           map[string]bool
	held             map[string]bool
	stops            map[string]time.Time
	queueErr         string
	browserTransfers map[string]*browserDownloads
}
type Queue struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Concurrency int      `json:"concurrency"`
	CreatedAt   string   `json:"createdAt"`
	DownloadIDs []string `json:"downloadIds"`
	Running     bool     `json:"running"`
}
type Schedule struct {
	ID        string `json:"id"`
	QueueID   string `json:"queueId"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Kind      string `json:"kind"`
	StartAt   string `json:"startAt"`
	EndAt     string `json:"endAt"`
	Days      string `json:"days"`
	Timezone  string `json:"timezone"`
	LastRunAt string `json:"lastRunAt"`
	CreatedAt string `json:"createdAt"`
}

func New(s *store.Store, e *engine.Engine, b *browser.Service) *Service {
	return &Service{Store: s, Engine: e, Browsers: b, active: map[string]bool{}, held: map[string]bool{}, stops: map[string]time.Time{}, browserTransfers: map[string]*browserDownloads{}}
}
func decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return errors.New("missing payload")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return errors.New("invalid command fields")
	}
	var x any
	if d.Decode(&x) != io.EOF {
		return errors.New("trailing command content")
	}
	return nil
}
func id() string { b := make([]byte, 16); rand.Read(b); return hex.EncodeToString(b) }
func (s *Service) health() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"status": "online", "version": "0.7.3", "protocol": 1, "schedulerError": s.queueErr, "free": true, "unlimited": true}
}
func (s *Service) Handle(ctx context.Context, op string, raw json.RawMessage) (any, error) {
	switch op {
	case "health":
		return s.health(), nil
	case "snapshot":
		d, e := s.Engine.List()
		if e != nil {
			return nil, e
		}
		cfg, e := s.Engine.Settings()
		if e != nil {
			return nil, e
		}
		q, e := s.Queues()
		if e != nil {
			return nil, e
		}
		sc, e := s.Schedules()
		if e != nil {
			return nil, e
		}
		b, e := s.Browsers.List()
		if e != nil {
			return nil, e
		}
		return map[string]any{"downloads": d, "settings": cfg, "queues": q, "schedules": sc, "browsers": b, "health": s.health(), "browserDownloads": s.browserDownloadsSnapshot()}, nil
	case "browser.downloads.sync":
		return s.syncBrowserDownloads(raw)
	case "browser.downloads.history":
		return s.Store.BrowserDownloadHistory()
	case "browser.downloads.action":
		return nil, s.requestBrowserDownloadAction(raw)
	case "list", "downloads.list":
		return s.Engine.List()
	case "downloads.recent":
		items, err := s.Engine.List()
		if err != nil {
			return nil, err
		}
		if len(items) > 24 {
			items = items[:24]
		}
		for i := range items {
			items[i].URL = ""
			items[i].Directory = ""
			items[i].ETag = ""
			items[i].LastModified = ""
			items[i].ExpectedSHA256 = ""
			items[i].Error = ""
		}
		return items, nil
	case "add", "downloads.add":
		var p struct {
			URLs           []string `json:"urls"`
			Stream         string   `json:"stream"`
			Directory      string   `json:"directory"`
			Filename       string   `json:"filename"`
			ExpectedSHA256 string   `json:"expectedSHA256"`
			StartPaused    bool     `json:"startPaused"`
			Source         string   `json:"source"`
			Browser        string   `json:"browser"`
			PageURL        string   `json:"pageUrl"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		return s.Engine.Add(model.AddRequest{URLs: p.URLs, Stream: p.Stream, Directory: p.Directory, Filename: p.Filename, ExpectedSHA256: p.ExpectedSHA256, StartPaused: p.StartPaused})
	case "youtube.capture":
		var p sabr.Capture
		if err := decode(raw, &p); err != nil {
			return nil, err
		}
		return s.Engine.CaptureYouTube(p)
	case "hls.inspect", "youtube.inspect":
		var p struct {
			URL string `json:"url"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if op == "youtube.inspect" {
			return s.Engine.InspectYouTube(probeCtx, p.URL)
		}
		return s.Engine.InspectHLS(probeCtx, p.URL)
	case "downloads.action", "action":
		var p struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		s.queueMu.Lock()
		defer s.queueMu.Unlock()
		if err := s.Engine.Action(p.ID, p.Action); err != nil {
			return nil, err
		}
		if p.Action == "pause" {
			s.held[p.ID] = true
		} else {
			delete(s.held, p.ID)
		}
		return nil, nil
	case "settings.get":
		return s.Engine.Settings()
	case "settings.update":
		var p model.Settings
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		old, e := s.Engine.Settings()
		if e != nil {
			return nil, e
		}
		if e = s.Engine.UpdateSettings(p); e != nil {
			return nil, e
		}
		exe, _ := os.Executable()
		if e = platform.AutoStart(p.StartWithWindows, filepath.Join(filepath.Dir(exe), "BrokenDownloader.exe")); e != nil {
			s.Engine.UpdateSettings(old)
			return nil, e
		}
		return s.Engine.Settings()
	case "queues.list":
		return s.Queues()
	case "queues.save":
		var q Queue
		if e := decode(raw, &q); e != nil {
			return nil, e
		}
		return s.SaveQueue(q)
	case "queues.action":
		var p struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		return nil, s.QueueAction(p.ID, p.Action)
	case "schedules.list":
		return s.Schedules()
	case "schedules.save":
		var p Schedule
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		return s.SaveSchedule(p)
	case "schedules.delete":
		var p struct {
			ID string `json:"id"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		_, e := s.Store.DB().Exec("DELETE FROM schedules WHERE id=?", p.ID)
		return nil, e
	case "browsers.scan":
		b, e := s.Browsers.Scan()
		if e == nil {
			s.persistBrowsers(b)
		}
		return b, e
	case "browsers.list":
		return s.Browsers.List()
	case "browsers.register", "browsers.repair":
		var p browser.RegisterRequest
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		b, e := s.Browsers.Register(p)
		if e == nil {
			s.persistBrowsers(b)
		}
		return b, e
	case "browsers.disconnect":
		var p struct {
			BrowserID string `json:"browserId"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		b, e := s.Browsers.Disconnect(p.BrowserID)
		if e == nil {
			s.persistBrowsers(b)
		}
		return b, e
	case "browsers.manual":
		var p browser.ManualRequest
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		return s.Browsers.AddManual(p)
	case "browser.heartbeat":
		var p browser.HeartbeatRequest
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		b, e := s.Browsers.Heartbeat(p)
		if e == nil {
			s.persistBrowsers(b)
		}
		return b, e
	case "database.backup":
		return s.Backup()
	case "database.check":
		return s.Check()
	case "folders.open":
		var p struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		}
		if e := decode(raw, &p); e != nil {
			return nil, e
		}
		cfg, e := s.Engine.Settings()
		if e != nil {
			return nil, e
		}
		target := cfg.DownloadDirectory
		if p.ID != "" {
			d, e := s.Engine.Get(p.ID)
			if e != nil {
				return nil, e
			}
			target = d.Directory
		} else if p.Path != "" && !strings.EqualFold(filepath.Clean(p.Path), filepath.Clean(target)) {
			return nil, errors.New("folder must match the configured download directory")
		}
		return nil, platform.OpenFolder(target)
	default:
		return nil, errors.New("unknown operation")
	}
}
func (s *Service) persistBrowsers(list []browser.Browser) {
	for _, b := range list {
		s.Store.DB().Exec("INSERT INTO browser_integrations(id,browser,enabled,status,updated_at) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET browser=excluded.browser,enabled=excluded.enabled,status=excluded.status,updated_at=excluded.updated_at", b.ID, b.Name, b.HostRegistered, b.ExtensionState, time.Now().UTC().Format(time.RFC3339))
	}
}
func (s *Service) Check() (any, error) {
	var result string
	if e := s.Store.DB().QueryRow("PRAGMA quick_check").Scan(&result); e != nil {
		return nil, e
	}
	r, e := s.Store.DB().Query("PRAGMA foreign_key_check")
	if e != nil {
		return nil, e
	}
	defer r.Close()
	if r.Next() {
		return nil, errors.New("foreign-key consistency check failed")
	}
	if result != "ok" {
		return nil, errors.New("SQLite consistency check failed")
	}
	return map[string]string{"integrity": "ok", "foreignKeys": "ok"}, r.Err()
}
func (s *Service) Backup() (any, error) {
	dir := filepath.Join(platform.DataDir(), "backups")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	p := filepath.Join(dir, "flux-"+time.Now().UTC().Format("20060102T150405")+"-"+id()[:8]+".sqlite")
	_, e := s.Store.DB().Exec("VACUUM INTO '" + strings.ReplaceAll(p, "'", "''") + "'")
	if e != nil {
		return nil, errors.New("could not create database backup")
	}
	return map[string]string{"path": p}, nil
}
func (s *Service) Queues() ([]Queue, error) {
	r, e := s.Store.DB().Query("SELECT id,name,concurrency,created_at FROM queues ORDER BY created_at")
	if e != nil {
		return nil, e
	}
	out := []Queue{}
	for r.Next() {
		var q Queue
		if e = r.Scan(&q.ID, &q.Name, &q.Concurrency, &q.CreatedAt); e != nil {
			r.Close()
			return nil, e
		}
		q.DownloadIDs = []string{}
		out = append(out, q)
	}
	r.Close()
	for i := range out {
		q := &out[i]
		rows, e := s.Store.DB().Query("SELECT download_id FROM queue_items WHERE queue_id=? ORDER BY position", q.ID)
		if e != nil {
			return nil, e
		}
		for rows.Next() {
			var id string
			rows.Scan(&id)
			q.DownloadIDs = append(q.DownloadIDs, id)
		}
		rows.Close()
		s.mu.Lock()
		q.Running = s.active[q.ID]
		s.mu.Unlock()
	}
	return out, nil
}
func (s *Service) SaveQueue(q Queue) (any, error) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if strings.TrimSpace(q.Name) == "" || q.Concurrency < 1 {
		return nil, errors.New("queue needs a name and positive concurrency")
	}
	if q.ID == "" {
		q.ID = id()
	}
	tx, e := s.Store.DB().Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	_, e = tx.Exec("INSERT INTO queues(id,name,concurrency,created_at) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,concurrency=excluded.concurrency", q.ID, q.Name, q.Concurrency, time.Now().UTC().Format(time.RFC3339))
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec("DELETE FROM queue_items WHERE queue_id=?", q.ID); e != nil {
		return nil, e
	}
	for i, id := range q.DownloadIDs {
		var memberships int
		if e = tx.QueryRow("SELECT count(*) FROM queue_items WHERE download_id=?", id).Scan(&memberships); e != nil {
			return nil, e
		}
		if memberships != 0 {
			return nil, errors.New("a download can belong to only one queue")
		}
		if _, e = tx.Exec("INSERT INTO queue_items(queue_id,download_id,position) VALUES(?,?,?)", q.ID, id, i); e != nil {
			return nil, e
		}
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	for _, id := range q.DownloadIDs {
		s.Engine.Action(id, "pause")
	}
	return s.Queues()
}
func (s *Service) QueueAction(id, action string) error {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	return s.queueAction(id, action)
}
func (s *Service) queueAction(id, action string) error {
	qs, e := s.Queues()
	if e != nil {
		return e
	}
	var found *Queue
	for i := range qs {
		if qs[i].ID == id {
			found = &qs[i]
		}
	}
	if found == nil {
		return errors.New("queue not found")
	}
	switch action {
	case "start":
		for _, id := range found.DownloadIDs {
			delete(s.held, id)
		}
		s.mu.Lock()
		s.active[id] = true
		s.mu.Unlock()
	case "pause", "delete":
		delete(s.stops, id)
		s.mu.Lock()
		delete(s.active, id)
		s.mu.Unlock()
		for _, id := range found.DownloadIDs {
			s.Engine.Action(id, "pause")
		}
		if action == "delete" {
			_, e = s.Store.DB().Exec("DELETE FROM queues WHERE id=?", id)
		}
	default:
		return errors.New("unknown queue action")
	}
	return e
}
func (s *Service) Schedules() ([]Schedule, error) {
	r, e := s.Store.DB().Query("SELECT id,queue_id,name,enabled,kind,start_at,end_at,days,timezone,last_run_at,created_at FROM schedules ORDER BY created_at")
	if e != nil {
		return nil, e
	}
	defer r.Close()
	out := []Schedule{}
	for r.Next() {
		var v Schedule
		if e = r.Scan(&v.ID, &v.QueueID, &v.Name, &v.Enabled, &v.Kind, &v.StartAt, &v.EndAt, &v.Days, &v.Timezone, &v.LastRunAt, &v.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, r.Err()
}
func (s *Service) SaveSchedule(v Schedule) (any, error) {
	if v.Timezone == "" {
		v.Timezone = "America/Lima"
	}
	loc, e := time.LoadLocation(v.Timezone)
	if e != nil {
		return nil, errors.New("invalid IANA timezone")
	}
	if v.Kind != "once" && v.Kind != "daily" {
		return nil, errors.New("kind must be once or daily")
	}
	start, e := parseScheduleTime(v.Kind, v.StartAt, loc)
	if e != nil {
		return nil, errors.New("invalid start date or time")
	}
	if v.EndAt != "" {
		end, e := parseScheduleTime(v.Kind, v.EndAt, loc)
		if e != nil || !end.After(start) {
			return nil, errors.New("endAt must be after startAt (same day for daily schedules)")
		}
	}
	for _, d := range strings.Split(v.Days, ",") {
		if d != "" && (len(d) != 1 || d[0] < '0' || d[0] > '6') {
			return nil, errors.New("days must be weekday numbers 0..6 separated by commas")
		}
	}
	if v.ID == "" {
		v.ID = id()
	}
	_, e = s.Store.DB().Exec("INSERT INTO schedules(id,queue_id,name,enabled,kind,start_at,end_at,days,timezone,last_run_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,'',?) ON CONFLICT(id) DO UPDATE SET queue_id=excluded.queue_id,name=excluded.name,enabled=excluded.enabled,kind=excluded.kind,start_at=excluded.start_at,end_at=excluded.end_at,days=excluded.days,timezone=excluded.timezone,last_run_at=''", v.ID, v.QueueID, v.Name, v.Enabled, v.Kind, v.StartAt, v.EndAt, v.Days, v.Timezone, time.Now().UTC().Format(time.RFC3339))
	if e != nil {
		return nil, e
	}
	return s.Schedules()
}
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if e := s.tick(now); e != nil {
				s.mu.Lock()
				s.queueErr = "scheduler operation failed"
				s.mu.Unlock()
			}
		}
	}
}
func (s *Service) tick(now time.Time) error {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	for queueID, end := range s.stops {
		if !now.Before(end) {
			delete(s.stops, queueID)
			if err := s.queueAction(queueID, "pause"); err != nil {
				return err
			}
		}
	}
	sc, e := s.Schedules()
	if e != nil {
		return e
	}
	for _, v := range sc {
		start, end, due := scheduleWindow(v, now)
		if !due {
			continue
		}
		if !end.IsZero() && !now.Before(end) {
			continue
		}
		last, _ := time.Parse(time.RFC3339Nano, v.LastRunAt)
		if last.Before(start) {
			if e = s.queueAction(v.QueueID, "start"); e != nil {
				return e
			}
			if !end.IsZero() {
				s.stops[v.QueueID] = end
			}
			if _, e = s.Store.DB().Exec("UPDATE schedules SET last_run_at=? WHERE id=?", now.UTC().Format(time.RFC3339Nano), v.ID); e != nil {
				return e
			}
		}
	}
	qs, e := s.Queues()
	if e != nil {
		return e
	}
	ds, e := s.Engine.List()
	if e != nil {
		return e
	}
	states := map[string]string{}
	for _, d := range ds {
		states[d.ID] = d.Status
	}
	for _, q := range qs {
		if !q.Running {
			continue
		}
		slots := q.Concurrency
		for _, id := range q.DownloadIDs {
			switch states[id] {
			case "downloading", "probing", "queued", "assembling":
				slots--
			}
		}
		for _, id := range q.DownloadIDs {
			if slots <= 0 {
				break
			}
			if states[id] == "paused" && !s.held[id] {
				if e = s.Engine.Action(id, "resume"); e == nil {
					slots--
				}
			}
		}
	}
	return nil
}
func scheduleWindow(v Schedule, now time.Time) (time.Time, time.Time, bool) {
	if !v.Enabled {
		return time.Time{}, time.Time{}, false
	}
	loc, e := time.LoadLocation(v.Timezone)
	if e != nil {
		return time.Time{}, time.Time{}, false
	}
	local := now.In(loc)
	var start, end time.Time
	if v.Kind == "once" {
		start, e = parseScheduleTime(v.Kind, v.StartAt, loc)
		if v.EndAt != "" {
			end, _ = parseScheduleTime(v.Kind, v.EndAt, loc)
		}
	} else {
		if v.Days != "" && !strings.Contains(","+v.Days+",", fmt.Sprintf(",%d,", local.Weekday())) {
			return start, end, false
		}
		hm, err := time.Parse("15:04", v.StartAt)
		e = err
		start = time.Date(local.Year(), local.Month(), local.Day(), hm.Hour(), hm.Minute(), 0, 0, loc)
		if v.EndAt != "" {
			hm, _ = time.Parse("15:04", v.EndAt)
			end = time.Date(local.Year(), local.Month(), local.Day(), hm.Hour(), hm.Minute(), 0, 0, loc)
		}
	}
	return start, end, e == nil && !now.Before(start)
}

func parseScheduleTime(kind, value string, loc *time.Location) (time.Time, error) {
	if kind == "daily" {
		return time.Parse("15:04", value)
	}
	if instant, err := time.Parse(time.RFC3339, value); err == nil {
		return instant, nil
	}
	return time.ParseInLocation("2006-01-02T15:04", value, loc)
}
