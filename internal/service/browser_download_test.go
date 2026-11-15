package service

import (
	"encoding/json"
	"testing"

	"github.com/brokendownloader/flux/internal/model"
)

func TestBrowserDownloadCommandsKeepReviewInBrowser(t *testing.T) {
	s := New(nil, nil, nil)
	const profile = "52b645bf-c992-4f90-b825-9dbe202f1e02"
	payload := model.BrowserDownloadsSync{Browser: "brave", Profile: profile, Items: []model.BrowserDownload{
		{ID: 1, Filename: "archivo.zip", Status: "active", Total: 1024},
		{ID: 2, Filename: "requiere-revision.zip", Status: "review", Total: 1024},
	}}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.syncBrowserDownloads(raw); err != nil {
		t.Fatal(err)
	}
	if len(s.browserDownloadsSnapshot()) != 1 {
		t.Fatal("missing browser snapshot")
	}
	if err := s.requestBrowserDownloadAction(json.RawMessage(`{"browser":"brave","profile":"` + profile + `","id":2,"action":"resume"}`)); err == nil {
		t.Fatal("review was controllable outside the browser")
	}
	if err := s.requestBrowserDownloadAction(json.RawMessage(`{"browser":"brave","profile":"` + profile + `","id":1,"action":"pause"}`)); err != nil {
		t.Fatal(err)
	}
	result, err := s.syncBrowserDownloads(raw)
	if err != nil {
		t.Fatal(err)
	}
	actions := result.([]model.BrowserDownloadAction)
	if len(actions) != 1 || actions[0].ID != 1 || actions[0].Action != "pause" {
		t.Fatalf("unexpected actions: %+v", actions)
	}
	result, err = s.syncBrowserDownloads(raw)
	if err != nil || len(result.([]model.BrowserDownloadAction)) != 0 {
		t.Fatalf("command replay: %v %v", result, err)
	}
}
