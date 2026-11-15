package engine

import (
	"context"
	"errors"
	"fmt"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/sabr"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var youtubeSelection = regexp.MustCompile(`^youtube:([0-9]{1,4}):([0-9]{1,4}):(mp4|m4a|webm)$`)
var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func youtubeURL(raw string) (string, error) {
	u, err := validateURL(raw)
	if err != nil {
		return "", err
	}
	var id string
	switch strings.ToLower(u.Hostname()) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else if strings.HasPrefix(u.Path, "/shorts/") {
			id = strings.TrimPrefix(u.Path, "/shorts/")
		}
	case "youtu.be":
		id = strings.TrimPrefix(u.Path, "/")
	}
	if !youtubeID.MatchString(id) {
		return "", errors.New("URL de video YouTube inválida")
	}
	return "https://www.youtube.com/watch?v=" + id, nil
}

type youtubeContext struct {
	capture sabr.Capture
	expires time.Time
}

// CaptureYouTube accepts only a user-enabled tab's playback context. Contexts
// live in memory, never in SQLite, logs, exports or recovery snapshots.
func (e *Engine) CaptureYouTube(cap sabr.Capture) ([]HLSChoice, error) {
	if err := cap.Validate(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	if e.youtube == nil {
		e.youtube = map[string]youtubeContext{}
	}
	for id, c := range e.youtube {
		if time.Now().After(c.expires) {
			delete(e.youtube, id)
		}
	}
	if len(e.youtube) >= 64 {
		e.mu.Unlock()
		return nil, errors.New("demasiados contextos de reproducción activos; espera antes de abrir otro video")
	}
	e.youtube[cap.VideoID] = youtubeContext{cap, time.Now().Add(10 * time.Minute)}
	e.mu.Unlock()
	return e.InspectYouTube(context.Background(), "https://www.youtube.com/watch?v="+cap.VideoID)
}
func (e *Engine) youtubeContext(raw string) (sabr.Capture, error) {
	canonical, err := youtubeURL(raw)
	if err != nil {
		return sabr.Capture{}, err
	}
	id := strings.TrimPrefix(canonical, "https://www.youtube.com/watch?v=")
	e.mu.Lock()
	defer e.mu.Unlock()
	cap, ok := e.youtube[id]
	if !ok || time.Now().After(cap.expires) {
		delete(e.youtube, id)
		return sabr.Capture{}, errors.New("reproduce este video en el navegador y abre sus formatos desde el panel de BrokenDownloader para renovar la conexión")
	}
	return cap.capture, nil
}
func youtubeChoices(cap sabr.Capture) []HLSChoice {
	audio := 0
	bitrate := 0
	for _, f := range cap.Formats {
		if strings.HasPrefix(f.MimeType, "audio/mp4") && f.Bitrate > bitrate {
			audio = f.Itag
			bitrate = f.Bitrate
		}
	}
	choices := []HLSChoice{}
	seen := map[int]bool{}
	for _, f := range cap.Formats {
		if seen[f.Itag] {
			continue
		}
		seen[f.Itag] = true
		ext, label, partner := "", "", 0
		switch {
		case strings.HasPrefix(f.MimeType, "video/mp4") && audio != 0:
			ext, partner = "mp4", audio
			codec := "H.264"
			if strings.Contains(f.MimeType, "av01") {
				codec = "AV1"
			}
			if strings.Contains(f.MimeType, "vp09") {
				codec = "VP9"
			}
			label = fmt.Sprintf("MP4 · %s · %d fps · %s · con audio", f.QualityLabel, f.FPS, codec)
		case strings.HasPrefix(f.MimeType, "audio/mp4"):
			ext, label = "m4a", fmt.Sprintf("Solo audio · M4A · %d kbps", f.Bitrate/1000)
		case strings.HasPrefix(f.MimeType, "audio/webm"):
			ext, label = "webm", fmt.Sprintf("Solo audio · WebM · %d kbps", f.Bitrate/1000)
		default:
			continue
		}
		choices = append(choices, HLSChoice{URL: "https://www.youtube.com/watch?v=" + cap.VideoID, Label: label, Stream: fmt.Sprintf("youtube:%d:%d:%s", f.Itag, partner, ext)})
	}
	return choices
}
func (e *Engine) InspectYouTube(ctx context.Context, raw string) ([]HLSChoice, error) {
	cap, err := e.youtubeContext(raw)
	if err != nil {
		return nil, err
	}
	return youtubeChoices(cap), nil
}
func (e *Engine) transferYouTube(d *model.Download, j *job, c *http.Client, cfg model.Settings) error {
	cap, err := e.youtubeContext(d.URL)
	if err != nil {
		return err
	}
	allowed := false
	for _, choice := range youtubeChoices(cap) {
		if choice.Stream == d.Stream {
			allowed = true
		}
	}
	if !allowed {
		return errors.New("el reproductor no ofrece la selección solicitada")
	}
	match := youtubeSelection.FindStringSubmatch(d.Stream)
	if match == nil {
		return errors.New("formato YouTube inválido")
	}
	first, _ := strconv.Atoi(match[1])
	second, _ := strconv.Atoi(match[2])
	ids := []int{first}
	if second != 0 {
		ids = append(ids, second)
	}
	if err = e.removeParts(d.ID); err != nil {
		return err
	}
	dir := filepath.Join(e.tempRoot, d.ID)
	if _, err = safeDirectory(dir, true); err != nil {
		return err
	}
	files := []string{}
	for i := range ids {
		files = append(files, filepath.Join(dir, fmt.Sprintf("part.%04d", i)))
	}
	d.Total, d.Completed = -1, 0
	j.total.Store(-1)
	j.completed.Store(0)
	if err = e.setStatus(d, "downloading"); err != nil {
		return err
	}
	err = sabr.Download(j.ctx, c, cap, ids, files, func(n int) error {
		if err := e.throttle(j.ctx, n); err != nil {
			return err
		}
		j.completed.Add(int64(n))
		return nil
	})
	if err != nil {
		return err
	}
	output := files[0]
	if len(files) == 2 {
		if err = e.setStatus(d, "assembling"); err != nil {
			return err
		}
		output = filepath.Join(dir, "part.0002")
		if err = muxMP4(j.ctx, files[0], files[1], output); err != nil {
			return err
		}
	}
	info, err := os.Stat(output)
	if err != nil {
		return err
	}
	d.Total = info.Size()
	j.total.Store(d.Total)
	if err = e.setStatus(d, "assembling"); err != nil {
		return err
	}
	return e.assemble(j.ctx, d, []model.Segment{{Start: 0, End: d.Total, Path: output}})
}
