package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/brokendownloader/flux/internal/model"
)

func TestYouTubeURLValidation(t *testing.T) {
	for _, raw := range []string{"https://youtu.be/rFejpH_tAHM", "https://www.youtube.com/watch?v=rFejpH_tAHM"} {
		got, err := youtubeURL(raw)
		if err != nil || got != "https://www.youtube.com/watch?v=rFejpH_tAHM" {
			t.Fatal(got, err)
		}
	}
	for _, raw := range []string{"https://youtube.com.evil.test/watch?v=rFejpH_tAHM", "file:///local", "https://www.youtube.com/watch?v=bad"} {
		if _, err := youtubeURL(raw); err == nil {
			t.Fatal("invalid URL accepted", raw)
		}
	}
}

func TestYouTubePageIsNotQueuedAsFile(t *testing.T) {
	e, _, _ := fixture(t)
	for _, page := range []string{
		"https://youtu.be/rFejpH_tAHM",
		"https://www.youtube.com/shorts/rFejpH_tAHM",
		"https://www.youtube.com/watch?v=rFejpH_tAHM",
	} {
		jobs, err := e.Add(model.AddRequest{URLs: []string{page}, StartPaused: true})
		if len(jobs) != 0 || err == nil || !strings.Contains(err.Error(), "elige el formato") {
			t.Fatalf("page accepted as a file: %v, %v", jobs, err)
		}
	}
}

func TestYouTubeLiveDownload(t *testing.T) {
	raw := os.Getenv("BD_YOUTUBE_TEST_URL")
	if raw == "" {
		t.Skip("set BD_YOUTUBE_TEST_URL for a real public YouTube transfer")
	}
	e, _, _ := fixture(t)
	cfg, _ := e.Settings()
	cfg.TimeoutSeconds = 30
	cfg.Retries = 1
	if err := e.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	choices, err := e.InspectYouTube(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	var selection HLSChoice
	for _, choice := range choices {
		if strings.HasPrefix(choice.Stream, "youtube:160:") {
			selection = choice
			break
		}
	}
	if selection.Stream == "" {
		t.Fatalf("no AVC 144p variant in %+v", choices)
	}
	t.Logf("YouTube offered %d choices, selected %s", len(choices), selection.Label)
	jobs, err := e.Add(model.AddRequest{URLs: []string{selection.URL}, Stream: selection.Stream})
	if err != nil {
		t.Fatal(err)
	}
	for ctx.Err() == nil {
		d, err := e.Get(jobs[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		if d.Status == "failed" {
			t.Fatal(d.Error)
		}
		if d.Status == "completed" {
			name := filepath.Join(d.Directory, d.Filename)
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			parsed, err := mp4.DecodeFile(f, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
			if err != nil || parsed.Moov == nil || len(parsed.Moov.Traks) != 2 {
				t.Fatalf("invalid combined MP4 %v", err)
			}
			for _, track := range parsed.Moov.Traks {
				t.Logf("Track %d %s duration %d timescale %d", track.Tkhd.TrackID, track.Mdia.Hdlr.HandlerType, track.Mdia.Mdhd.Duration, track.Mdia.Mdhd.Timescale)
			}
			t.Logf("Real YouTube video plus audio completed: %d bytes", d.Total)
			if output := os.Getenv("BD_YOUTUBE_TEST_OUTPUT"); output != "" {
				f.Seek(0, 0)
				out, err := os.Create(output)
				if err != nil {
					t.Fatal(err)
				}
				_, err = out.ReadFrom(f)
				out.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal(ctx.Err())
}
