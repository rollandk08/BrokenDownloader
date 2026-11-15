package service

import (
	"context"
	"encoding/json"
	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/engine"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/store"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FLUX_DATA_DIR", dir)
	s, e := store.Open(filepath.Join(dir, "brokendownloader.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	eng, e := engine.New(s, filepath.Join(dir, "partials"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := browser.NewService(dir, filepath.Join(dir, "host.exe"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { eng.Close(); s.Close() })
	return New(s, eng, b)
}
func TestQueueTransactionAndBackup(t *testing.T) {
	s := fixture(t)
	ds, e := s.Engine.Add(model.AddRequest{URLs: []string{"https://example.invalid/file.bin"}, Directory: t.TempDir(), StartPaused: true})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveQueue(Queue{ID: "queue", Name: "Offline queue", Concurrency: 2, DownloadIDs: []string{ds[0].ID}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveQueue(Queue{ID: "queue", Name: "Broken replacement", Concurrency: 2, DownloadIDs: []string{"missing"}}); e == nil {
		t.Fatal("missing FK accepted")
	}
	qs, e := s.Queues()
	if e != nil || len(qs) != 1 || qs[0].Name != "Offline queue" || len(qs[0].DownloadIDs) != 1 {
		t.Fatalf("transaction not atomic: %+v %v", qs, e)
	}
	if _, e = s.Check(); e != nil {
		t.Fatal(e)
	}
	backup, e := s.Backup()
	if e != nil {
		t.Fatal(e)
	}
	path := backup.(map[string]string)["path"]
	copy, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer copy.Close()
	rows, e := copy.List()
	if e != nil || len(rows) != 1 {
		t.Fatalf("backup incomplete: %v %v", rows, e)
	}
}
func TestStrictCommands(t *testing.T) {
	s := fixture(t)
	for _, r := range []string{`{"id":"x","action":"pause","admin":true}`, `{"id":"x","action":"pause"} {}`} {
		if _, e := s.Handle(context.Background(), "downloads.action", json.RawMessage(r)); e == nil {
			t.Fatal("unexpected fields accepted")
		}
	}
	if _, e := s.Handle(context.Background(), "sql.execute", nil); e == nil {
		t.Fatal("unknown command accepted")
	}
}
func TestDailyScheduleTimezone(t *testing.T) {
	v := Schedule{Enabled: true, Kind: "daily", StartAt: "09:00", EndAt: "10:00", Timezone: "America/Lima", Days: "1,2,3,4,5"}
	for _, test := range []struct {
		now string
		due bool
	}{{"2026-11-04T13:59:00Z", false}, {"2026-11-04T14:00:00Z", true}, {"2026-11-07T14:00:00Z", false}} {
		now, _ := time.Parse(time.RFC3339, test.now)
		start, end, due := scheduleWindow(v, now)
		if due != test.due {
			t.Fatalf("%s due %v", test.now, due)
		}
		if due && end.Sub(start) != time.Hour {
			t.Fatal("wrong window")
		}
	}
}
