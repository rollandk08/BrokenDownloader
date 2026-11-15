package engine

import (
	"context"
	"encoding/json"
	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/sabr"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSABRBrowserDownload(t *testing.T) {
	name := os.Getenv("BD_SABR_CAPTURE")
	if name == "" {
		t.Skip("requires a fresh authorized browser playback capture")
	}
	b, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	var capture sabr.Capture
	if e = json.Unmarshal(b, &capture); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	video, audio := filepath.Join(dir, "video.mp4"), filepath.Join(dir, "audio.m4a")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	c := newClient(model.Settings{TimeoutSeconds: 30, ConnectionsPerDownload: 2})
	defer c.CloseIdleConnections()
	total := 0
	last := time.Now()
	err := sabr.Download(ctx, c, capture, []int{160, 140}, []string{video, audio}, func(n int) error {
		total += n
		if time.Since(last) > 5*time.Second {
			t.Logf("received %d bytes", total)
			last = time.Now()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("after %d bytes: %v", total, err)
	}
	t.Logf("complete tracks received %d bytes", total)
	out := filepath.Join(dir, "combined.mp4")
	if e = muxMP4(ctx, video, audio, out); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(out)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	parsed, e := mp4.DecodeFile(f, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
	if e != nil {
		t.Fatal(e)
	}
	if parsed.Moov == nil || len(parsed.Moov.Traks) != 2 {
		t.Fatal("missing tracks")
	}
	for _, track := range parsed.Moov.Traks {
		t.Logf("track %s duration %.3fs", track.Mdia.Hdlr.HandlerType, float64(track.Mdia.Mdhd.Duration)/float64(track.Mdia.Mdhd.Timescale))
	}
	if output := os.Getenv("BD_YOUTUBE_TEST_OUTPUT"); output != "" {
		f.Seek(0, 0)
		w, e := os.Create(output)
		if e != nil {
			t.Fatal(e)
		}
		_, e = w.ReadFrom(f)
		closeErr := w.Close()
		if e != nil {
			t.Fatal(e)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
}
