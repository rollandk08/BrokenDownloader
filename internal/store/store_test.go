package store

import (
	"path/filepath"
	"testing"

	"github.com/brokendownloader/flux/internal/model"
)

func TestMigrationsForeignKeysAndTransactionalSegments(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, table := range []string{"downloads", "download_segments", "queues", "queue_items", "schedules", "app_settings", "download_events", "browser_integrations"} {
		var count int
		if err = s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("missing %s: %v", table, err)
		}
	}
	d := model.Download{ID: "a", URL: "https://example.test/file", Filename: "file", Directory: t.TempDir(), Status: "paused", Total: 10}
	if err = s.Save(&d); err != nil {
		t.Fatal(err)
	}
	original := []model.Segment{{ID: "s", DownloadID: d.ID, Start: 0, End: 10, Path: "part"}}
	if err = s.ReplaceSegments(d.ID, original); err != nil {
		t.Fatal(err)
	}
	if err = s.ReplaceSegments(d.ID, []model.Segment{{ID: "bad", DownloadID: "missing", Start: 0, End: 1, Path: "bad"}}); err == nil {
		t.Fatal("foreign key not enforced")
	}
	got, err := s.Segments(d.ID)
	if err != nil || len(got) != 1 || got[0].ID != "s" {
		t.Fatal("failed replace was not atomic", got, err)
	}
	if err = s.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	got, err = s.Segments(d.ID)
	if err != nil || len(got) != 0 {
		t.Fatal("cascade failed")
	}
}

func TestSettingsAndDestinationReservationPersist(t *testing.T) {
	db := filepath.Join(t.TempDir(), "state.db")
	s, err := Open(db)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := s.Settings()
	cfg.Retries = 7
	if err = s.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	d := model.Download{ID: "1", URL: "https://example.test/file", Filename: "file", Directory: t.TempDir(), Status: "paused"}
	if err = s.Save(&d); err != nil {
		t.Fatal(err)
	}
	other := d
	other.ID = "2"
	if err = s.Save(&other); err == nil {
		t.Fatal("duplicate path accepted")
	}
	s.Close()
	s, err = Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Settings()
	if err != nil || got.Retries != 7 {
		t.Fatal(got, err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
}
