package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/brokendownloader/flux/internal/model"
)

type HLSChoice struct {
	URL    string `json:"url"`
	Label  string `json:"label"`
	Stream string `json:"stream,omitempty"`
}

type hlsPlaylist struct {
	choices []HLSChoice
	parts   []string
	init    string
}

func streamExtension(kind string) string {
	if m := youtubeSelection.FindStringSubmatch(kind); m != nil {
		return "." + m[3]
	}
	switch kind {
	case "hls-ts":
		return ".ts"
	case "hls-mp4":
		return ".mp4"
	}
	return ""
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

var hlsAttribute = regexp.MustCompile(`(?:^|,)([A-Z0-9-]+)=("[^"]*"|[^,"]+)`)
var hlsResolution = regexp.MustCompile(`^[0-9]{2,5}x[0-9]{2,5}$`)

func attributes(raw string) map[string]string {
	result := make(map[string]string)
	for _, m := range hlsAttribute.FindAllStringSubmatch(raw, -1) {
		result[m[1]] = strings.Trim(m[2], `"`)
	}
	return result
}

func hlsReference(base *url.URL, raw string) (string, error) {
	ref, err := base.Parse(raw)
	if err != nil || raw == "" || !sameOrigin(base, ref) || ref.User != nil || ref.Fragment != "" {
		return "", errors.New("HLS requiere referencias HTTP(S) del mismo origen")
	}
	return ref.String(), nil
}

func parseHLS(body io.Reader, base *url.URL) (hlsPlaylist, error) {
	const maxManifest = 2 << 20
	limited := &io.LimitedReader{R: body, N: maxManifest + 1}
	s := bufio.NewScanner(limited)
	var p hlsPlaylist
	if !s.Scan() || s.Text() != "#EXTM3U" {
		return p, errors.New("la respuesta no es un manifiesto HLS")
	}
	var variant map[string]string
	var media, ended, segment, master bool
	var unsafe = errors.New("lista HLS protegida, discontinua, por rangos o de baja latencia")
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		tag, value, _ := strings.Cut(line, ":")
		switch tag {
		case "#EXT-X-KEY":
			if value != "METHOD=NONE" {
				return p, unsafe
			}
		case "#EXT-X-SESSION-KEY", "#EXT-X-BYTERANGE", "#EXT-X-DISCONTINUITY", "#EXT-X-GAP", "#EXT-X-PART", "#EXT-X-SKIP":
			return p, unsafe
		case "#EXT-X-ENDLIST":
			ended = true
		case "#EXTINF":
			if segment || ended {
				return p, errors.New("orden de segmentos HLS inválido")
			}
			segment, media = true, true
		case "#EXT-X-MAP":
			a := attributes(value)
			if p.init != "" || len(p.parts) > 0 || a["BYTERANGE"] != "" {
				return p, unsafe
			}
			var err error
			p.init, err = hlsReference(base, a["URI"])
			if err != nil {
				return p, err
			}
			media = true
		case "#EXT-X-STREAM-INF":
			if variant != nil {
				return p, errors.New("variante HLS sin URL")
			}
			master = true
			variant = attributes(value)
		default:
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			switch {
			case variant != nil:
				if variant["AUDIO"] == "" && variant["VIDEO"] == "" {
					if uri, err := hlsReference(base, line); err == nil {
						label := "HLS"
						if q := variant["RESOLUTION"]; hlsResolution.MatchString(q) {
							label += " · " + strings.Replace(q, "x", " × ", 1)
						}
						if b, err := strconv.Atoi(variant["BANDWIDTH"]); err == nil && b >= 1000 {
							label += fmt.Sprintf(" · %d kbps", b/1000)
						}
						p.choices = append(p.choices, HLSChoice{URL: uri, Label: label})
					}
				}
				variant = nil
			case segment:
				uri, err := hlsReference(base, line)
				if err != nil {
					return p, err
				}
				p.parts = append(p.parts, uri)
				segment = false
			default:
				return p, errors.New("URL sin entrada de segmento HLS")
			}
		}
	}
	if s.Err() != nil || limited.N == 0 || variant != nil || segment || (master && media) {
		return p, errors.New("manifiesto HLS incompleto, mixto o demasiado grande")
	}
	if master && len(p.choices) != 0 {
		return p, nil
	}
	if !ended || len(p.parts) == 0 {
		return p, errors.New("se requiere un HLS finalizado con pistas en un único flujo y segmentos del mismo origen")
	}
	return p, nil
}

func hlsClient(client *http.Client, base *url.URL) *http.Client {
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !sameOrigin(base, req.URL) {
			return errors.New("redirección HLS fuera del origen autorizado")
		}
		return client.CheckRedirect(req, via)
	}
	return &c
}

func loadHLS(ctx context.Context, c *http.Client, raw string, timeout int) (hlsPlaylist, error) {
	r, err := request(ctx, c, raw, make(http.Header), timeout)
	if err != nil {
		return hlsPlaylist{}, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return hlsPlaylist{}, responseFailure(r)
	}
	return parseHLS(r.Body, r.Request.URL)
}

func (e *Engine) InspectHLS(ctx context.Context, raw string) ([]HLSChoice, error) {
	base, err := validateURL(raw)
	if err != nil {
		return nil, err
	}
	cfg, err := e.Settings()
	if err != nil {
		return nil, err
	}
	c := hlsClient(newClient(cfg), base)
	defer c.CloseIdleConnections()
	p, err := loadHLS(ctx, c, base.String(), cfg.TimeoutSeconds)
	if err != nil {
		return nil, errors.New(safeError(err))
	}
	if len(p.choices) > 0 {
		return p.choices[:min(100, len(p.choices))], nil
	}
	kind, label := "hls-ts", "MPEG-TS"
	if p.init != "" {
		kind, label = "hls-mp4", "MP4 fragmentado"
	}
	return []HLSChoice{{URL: base.String(), Label: label, Stream: kind}}, nil
}

func (e *Engine) transferHLS(d *model.Download, j *job, client *http.Client, cfg model.Settings) error {
	base, err := validateURL(d.URL)
	if err != nil {
		return err
	}
	c := hlsClient(client, base)
	p, err := loadHLS(j.ctx, c, d.URL, cfg.TimeoutSeconds)
	if err != nil {
		return err
	}
	if len(p.choices) > 0 || (p.init != "") != (d.Stream == "hls-mp4") {
		return errors.New("selecciona una variante HLS con el contenedor correcto")
	}
	if err = e.removeParts(d.ID); err != nil {
		return err
	}
	dir := filepath.Join(e.tempRoot, d.ID)
	if _, err = safeDirectory(dir, true); err != nil {
		return err
	}
	d.Total, d.Completed = -1, 0
	j.total.Store(-1)
	j.completed.Store(0)
	if err = e.setStatus(d, "downloading"); err != nil {
		return err
	}
	parts := p.parts
	if p.init != "" {
		parts = append([]string{p.init}, parts...)
	}
	var segments []model.Segment
	var total int64
	for i, source := range parts {
		part := filepath.Join(dir, fmt.Sprintf("part.%04d", i))
		if err = ownedFile(e.tempRoot, part); err != nil {
			return err
		}
		var size int64
		for attempt := 0; ; attempt++ {
			size, err = e.copyHLSPart(j, c, cfg, source, part, d.Stream, p.init != "" && i == 0)
			if err == nil {
				break
			}
			j.completed.Store(total)
			if j.ctx.Err() != nil || attempt >= cfg.Retries || !transient(err) || errors.Is(err, errHLSContainer) {
				return err
			}
			if err = sleepContext(j.ctx, retryDelay(err, attempt)); err != nil {
				return err
			}
		}
		segments = append(segments, model.Segment{Start: total, End: total + size, Path: part})
		total += size
	}
	d.Total = total
	j.total.Store(total)
	if err = e.setStatus(d, "assembling"); err != nil {
		return err
	}
	return e.assemble(j.ctx, d, segments)
}

var errHLSContainer = errors.New("el segmento HLS no corresponde al contenedor MPEG-TS o MP4 esperado")

func (e *Engine) copyHLSPart(j *job, c *http.Client, cfg model.Settings, source, path, kind string, init bool) (int64, error) {
	r, err := request(j.ctx, c, source, make(http.Header), cfg.TimeoutSeconds)
	if err != nil {
		return 0, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return 0, responseFailure(r)
	}
	in := bufio.NewReaderSize(r.Body, 64*1024)
	if kind == "hls-ts" {
		p, _ := in.Peek(188)
		if len(p) != 188 || p[0] != 0x47 {
			return 0, errHLSContainer
		}
	} else {
		p, _ := in.Peek(8)
		if len(p) != 8 {
			return 0, errHLSContainer
		}
		box := string(p[4:8])
		if (init && box != "ftyp") || (!init && box != "styp" && box != "moof" && box != "sidx" && box != "emsg") {
			return 0, errHLSContainer
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total int64
	buf := make([]byte, 64*1024)
	for {
		n, readErr := in.Read(buf)
		if n > 0 {
			if err := e.throttle(j.ctx, n); err != nil {
				return 0, err
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return 0, err
			}
			total += int64(n)
			j.completed.Add(int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return 0, readErr
		}
	}
	if kind == "hls-ts" && total%188 != 0 {
		return 0, errHLSContainer
	}
	return total, f.Close()
}
