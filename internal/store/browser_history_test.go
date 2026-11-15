package store

import (
	"path/filepath"
	"testing"

	"github.com/brokendownloader/flux/internal/model"
)

func TestBrowserHistoryKeepsCompletedFilesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	group := model.BrowserDownloadsSync{Browser: "brave", Profile: "profile", Items: []model.BrowserDownload{
		{ID: 1, Filename: "accepted.zip", Status: "complete", StartedAt: "2026-11-08T12:00:00Z"},
		{ID: 2, Filename: "waiting.zip", Status: "review", StartedAt: "2026-11-08T12:00:01Z"},
	}}
	for range 2 {
		if err := s.RecordBrowserDownloads(group); err != nil {
			s.Close()
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	history, err := s.BrowserDownloadHistory()
	if err != nil || len(history) != 1 || len(history[0].Items) != 1 || history[0].Items[0].ID != 1 {
		t.Fatalf("unexpected history after reopening: %+v, %v", history, err)
	}
}
