package engine

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/brokendownloader/flux/internal/model"
)

func TestDirectFileUsesCategoryAndHonorsExplicitFolder(t *testing.T) {
	e, _, root := fixture(t)
	for name, category := range map[string]string{"release.ZIP": "Comprimidos", "setup.msi": "Programas", "clip.mp4": "Videos", "manual.pdf": "Documentos"} {
		items, err := e.Add(model.AddRequest{URLs: []string{"https://example.test/" + name}, Stream: DirectFile, StartPaused: true})
		if err != nil || len(items) != 1 || items[0].Directory != filepath.Join(root, "downloads", category) {
			t.Fatalf("%s: %+v %v", name, items, err)
		}
	}
	folder := filepath.Join(root, "custom")
	items, err := e.Add(model.AddRequest{URLs: []string{"https://example.test/release.zip"}, Directory: folder, StartPaused: true})
	if err != nil || len(items) != 1 || items[0].Directory != folder {
		t.Fatalf("explicit folder: %+v %v", items, err)
	}
}

func TestDirectFileRejectsHTMLWithoutRejectingOrdinaryPages(t *testing.T) {
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}}
	if validateDirectResponse(model.Download{Stream: DirectFile}, response) == nil {
		t.Fatal("HTML accepted as a direct file")
	}
	if validateDirectResponse(model.Download{}, response) != nil {
		t.Fatal("ordinary HTTP behavior changed")
	}
}
