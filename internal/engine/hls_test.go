package engine

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brokendownloader/flux/internal/model"
)

func TestHLSVariantsAndAssembly(t *testing.T) {
	e, _, _ := fixture(t)
	ts := append([]byte{0x47}, bytes.Repeat([]byte{0xaa}, 187)...)
	init := []byte("\x00\x00\x00\x08ftyp")
	fragment := []byte("\x00\x00\x00\x08moof")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/master.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=2400000,RESOLUTION=1280x720\nvideo.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=190000,AUDIO=\"tracks\"\nexternal.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=128000\naudio.m3u8\n")
		case "/video.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXTINF:4,\nfirst.ts\n#EXTINF:4,\nsecond.ts\n#EXT-X-ENDLIST\n")
		case "/audio.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:4,\naudio.m4s\n#EXT-X-ENDLIST\n")
		case "/first.ts", "/second.ts":
			w.Write(ts)
		case "/init.mp4":
			w.Write(init)
		case "/audio.m4s":
			w.Write(fragment)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	choices, err := e.InspectHLS(context.Background(), srv.URL+"/master.m3u8")
	if err != nil || len(choices) != 2 || choices[0].Label != "HLS · 1280 × 720 · 2400 kbps" || choices[1].Label != "HLS · 128 kbps" {
		t.Fatalf("unexpected HLS variants: %+v %v", choices, err)
	}
	for i, want := range [][]byte{bytes.Repeat(ts, 2), bytes.Join([][]byte{init, fragment}, nil)} {
		selected, err := e.InspectHLS(context.Background(), choices[i].URL)
		if err != nil || len(selected) != 1 || selected[0].Stream == "" {
			t.Fatalf("unexpected media list: %+v %v", selected, err)
		}
		jobs, err := e.Add(model.AddRequest{URLs: []string{selected[0].URL}, Stream: selected[0].Stream})
		if err != nil {
			t.Fatal(err)
		}
		done := finished(t, e, jobs[0].ID)
		if done.Status != "completed" || done.Total != int64(len(want)) {
			t.Fatalf("HLS failed: %+v", done)
		}
		got, err := os.ReadFile(filepath.Join(done.Directory, done.Filename))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("incorrect assembled file %s: %v", done.Filename, err)
		}
	}
}

func TestHLSRejectsUnsupportedAndUntrustedReferences(t *testing.T) {
	base, _ := url.Parse("https://example.test/list.m3u8")
	for name, playlist := range map[string]string{
		"encrypted":      "#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n#EXTINF:1,\npart.ts\n#EXT-X-ENDLIST",
		"live":           "#EXTINF:1,\npart.ts",
		"external":       "#EXTINF:1,\nhttp://127.0.0.1/secret\n#EXT-X-ENDLIST",
		"byte range":     "#EXT-X-BYTERANGE:8@0\n#EXTINF:1,\npart.ts\n#EXT-X-ENDLIST",
		"external audio": "#EXT-X-STREAM-INF:BANDWIDTH=200000,AUDIO=\"external\"\nvideo.m3u8",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseHLS(strings.NewReader("#EXTM3U\n"+playlist+"\n"), base); err == nil {
				t.Fatal("unsupported playlist accepted")
			}
		})
	}
}
