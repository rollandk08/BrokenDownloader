package sabr

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Format struct {
	Itag         int    `json:"itag"`
	LastModified string `json:"lastModified"`
	Xtags        string `json:"xtags,omitempty"`
	MimeType     string `json:"mimeType"`
	QualityLabel string `json:"qualityLabel,omitempty"`
	Bitrate      int    `json:"bitrate,omitempty"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	FPS          int    `json:"fps,omitempty"`
}
type Capture struct {
	UserAgent string   `json:"userAgent"`
	VideoID   string   `json:"videoId"`
	URL       string   `json:"url"`
	Body      []byte   `json:"body"`
	Formats   []Format `json:"formats"`
}

func ValidURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".googlevideo.com") && u.User == nil && u.Port() == "" && u.Path == "/videoplayback" && u.Query().Get("sabr") == "1" && len(raw) <= 16384
}
func (c Capture) Validate() error {
	if !ValidURL(c.URL) || len(c.VideoID) != 11 || strings.Trim(c.VideoID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" || len(c.UserAgent) > 512 || strings.ContainsAny(c.UserAgent, "\r\n") || len(c.Body) == 0 || len(c.Body) > 128<<10 || len(c.Formats) == 0 || len(c.Formats) > 200 {
		return errors.New("contexto de reproducción inválido")
	}
	m, e := decode(c.Body)
	if e != nil {
		return e
	}
	if len(m.bytes(19)) == 0 || len(m.bytes(5)) == 0 {
		return errors.New("contexto SABR incompleto")
	}
	for _, f := range c.Formats {
		if f.Itag <= 0 || f.Itag > 9999 || len(f.MimeType) > 200 || len(f.Xtags) > 512 || len(f.QualityLabel) > 80 {
			return errors.New("formato inválido")
		}
		if _, e := strconv.ParseUint(f.LastModified, 10, 64); e != nil {
			return errors.New("versión de formato inválida")
		}
	}
	return nil
}
func (f Format) id() []byte {
	lmt, _ := strconv.ParseUint(f.LastModified, 10, 64)
	m := message{}.number(1, uint64(f.Itag)).number(2, lmt)
	if f.Xtags != "" {
		m = m.blob(3, []byte(f.Xtags))
	}
	return m.encode()
}

type track struct {
	format      Format
	id          []byte
	file        *os.File
	initialized bool
	first       int
	last        int
	end         uint64
	target      uint64
	endSegment  int
	bytes       int64
}
type segment struct {
	track           *track
	init            bool
	seq             int
	start, duration uint64
	length, written int64
	skip            bool
}
type downloader struct {
	capture             Capture
	base, abr, streamer message
	tracks              map[int]*track
	headers             map[byte]*segment
	contexts            map[uint64][]byte
	active              map[uint64]bool
	backoff             time.Duration
	progress            func(int) error
}

// Download writes only the requested, unencrypted tracks. Partial responses are
// not retried against appended files: callers restart safely with fresh files.
func Download(ctx context.Context, client *http.Client, cap Capture, ids []int, paths []string, progress func(int) error) error {
	if err := cap.Validate(); err != nil {
		return err
	}
	if len(ids) != len(paths) || len(ids) < 1 || len(ids) > 2 {
		return errors.New("selección inválida")
	}
	transport := *client
	transport.CheckRedirect = func(req *http.Request, previous []*http.Request) error {
		if len(previous) >= 5 || req.Method != http.MethodPost || !ValidURL(req.URL.String()) {
			return errors.New("redirección multimedia inválida")
		}
		return nil
	}
	d := downloader{capture: cap, tracks: map[int]*track{}, headers: map[byte]*segment{}, contexts: map[uint64][]byte{}, active: map[uint64]bool{}, progress: progress}
	d.base, _ = decode(cap.Body)
	d.abr, _ = decode(d.base.bytes(1))
	d.streamer, _ = decode(d.base.bytes(19))
	for _, f := range d.streamer {
		if f.key == 5<<3|2 {
			m, e := decode(f.data)
			if e != nil {
				return e
			}
			d.contexts[m.num(1)] = m.bytes(2)
			d.active[m.num(1)] = true
		}
	}
	defer func() {
		for _, t := range d.tracks {
			t.file.Close()
		}
	}()
	for i, id := range ids {
		var selected *Format
		for j := range cap.Formats {
			if cap.Formats[j].Itag == id {
				selected = &cap.Formats[j]
				break
			}
		}
		if selected == nil {
			return errors.New("formato no disponible en el reproductor")
		}
		f, e := os.OpenFile(paths[i], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		d.tracks[id] = &track{format: *selected, id: selected.id(), file: f, last: -1, endSegment: -1}
	}
	started := time.Now()
	stalled := 0
	for rn := 0; rn < 100000; rn++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		before := d.total()
		body := d.request(uint64(time.Since(started).Milliseconds()))
		u, _ := url.Parse(d.capture.URL)
		q := u.Query()
		baseRN, _ := strconv.Atoi(q.Get("rn"))
		q.Set("rn", strconv.Itoa(baseRN+rn+1))
		u.RawQuery = q.Encode()
		reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		req, e := http.NewRequestWithContext(reqCtx, "POST", u.String(), bytes.NewReader(body))
		if e != nil {
			cancel()
			return errors.New("solicitud SABR inválida")
		}
		req.Header.Set("Content-Type", "application/x-protobuf")
		req.Header.Set("Accept", "application/vnd.yt-ump")
		req.Header.Set("Origin", "https://www.youtube.com")
		req.Header.Set("User-Agent", cap.UserAgent)
		res, e := transport.Do(req)
		if e != nil {
			cancel()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("falló la conexión SABR")
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			cancel()
			return fmt.Errorf("YouTube HTTP %d; vuelve a reproducir el video y reenvía la descarga", res.StatusCode)
		}
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/vnd.yt-ump") {
			res.Body.Close()
			cancel()
			return errors.New("respuesta multimedia inesperada")
		}
		e = d.read(res.Body)
		res.Body.Close()
		cancel()
		if e != nil {
			return fmt.Errorf("solicitud %d: %w", rn, e)
		}
		done := true
		for _, t := range d.tracks {
			if !t.initialized || t.target == 0 || t.end+2 < t.target {
				done = false
			}
		}
		if done {
			for _, t := range d.tracks {
				if e := t.file.Sync(); e != nil {
					return e
				}
			}
			return nil
		}
		if d.total() == before {
			stalled++
		} else {
			stalled = 0
		}
		if stalled > 5 {
			return errors.New("YouTube no envió nuevos segmentos; reproduce el video y vuelve a enviarlo")
		}
		delay := max(d.backoff, 150*time.Millisecond)
		if delay > time.Minute {
			return errors.New("YouTube solicita una espera prolongada; inténtalo más tarde")
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return errors.New("demasiadas solicitudes sin finalización")
}
func (d *downloader) total() int64 {
	var n int64
	for _, t := range d.tracks {
		n += t.bytes
	}
	return n
}
func (d *downloader) request(elapsed uint64) []byte {
	m := d.base.without(1, 2, 3, 4, 16, 17, 18, 19, 22, 23)
	player := ^uint64(0)
	tracks := uint64(0)
	for _, t := range d.tracks {
		field := 17
		if strings.HasPrefix(t.format.MimeType, "audio/") {
			field = 16
			tracks |= 1
		} else {
			tracks |= 2
			d.abr = d.abr.number(21, uint64(t.format.Height))
		}
		m = m.blob(field, t.id)
		if t.initialized {
			m = m.blob(2, t.id)
		}
		player = min(player, t.end)
		if t.last >= 0 {
			r := message{}.blob(1, t.id).number(2, 0).number(3, t.end).number(4, uint64(t.first)).number(5, uint64(t.last))
			r = r.blob(6, message{}.number(1, 0).number(2, t.end).number(3, 1000).encode())
			m = m.blob(3, r.encode())
		}
	}
	if tracks == 3 {
		tracks = 0
	}
	abr := d.abr.number(28, player).number(29, elapsed).number(36, elapsed).number(39, elapsed).number(40, tracks).number(22, 0)
	m = m.blob(1, abr.encode())
	streamer := d.streamer.without(5, 6)
	for key, val := range d.contexts {
		if d.active[key] {
			streamer = streamer.blob(5, message{}.number(1, key).blob(2, val).encode())
		} else {
			streamer = append(streamer, field{key: 6 << 3, value: key})
		}
	}
	return m.blob(19, streamer.encode()).encode()
}
func (d *downloader) read(input io.Reader) error {
	r := bufio.NewReaderSize(input, 64<<10)
	for {
		typ, e := umpInt(r)
		if e == io.EOF {
			if len(d.headers) != 0 {
				return errors.New("segmento SABR incompleto")
			}
			return nil
		}
		if e != nil {
			return e
		}
		size, e := umpInt(r)
		if e != nil {
			return e
		}
		if typ == 21 {
			if size < 1 || size > 128<<20 {
				return errors.New("tamaño UMP inválido")
			}
			id, e := r.ReadByte()
			if e != nil {
				return e
			}
			s := d.headers[id]
			if s == nil {
				return errors.New("datos multimedia sin cabecera")
			}
			remaining := int64(size - 1)
			buf := make([]byte, 64<<10)
			for remaining > 0 {
				n := int(min(remaining, int64(len(buf))))
				if _, e = io.ReadFull(r, buf[:n]); e != nil {
					return e
				}
				s.written += int64(n)
				if s.written > s.length && s.length > 0 {
					return errors.New("segmento excede longitud declarada")
				}
				if !s.skip {
					if d.progress != nil {
						if e = d.progress(n); e != nil {
							return e
						}
					}
					if _, e = s.track.file.Write(buf[:n]); e != nil {
						return e
					}
					s.track.bytes += int64(n)
				}
				remaining -= int64(n)
			}
			continue
		}
		if size > 1<<20 {
			return errors.New("metadatos UMP demasiado grandes")
		}
		b := make([]byte, size)
		if _, e = io.ReadFull(r, b); e != nil {
			return e
		}
		if typ == 22 {
			if len(b) != 1 || d.headers[b[0]] == nil {
				return errors.New("fin de segmento inválido")
			}
			s := d.headers[b[0]]
			if s.length > 0 && s.written != s.length {
				return errors.New("segmento truncado")
			}
			if !s.skip {
				if s.init {
					s.track.initialized = true
				} else {
					if s.track.last < 0 {
						s.track.first = s.seq
					}
					s.track.last = s.seq
					s.track.end = s.start + s.duration
				}
			}
			delete(d.headers, b[0])
			continue
		}
		switch typ {
		case 20, 35, 42, 43, 44, 46, 57, 58, 59:
		default:
			continue
		}
		m, e := decode(b)
		if e != nil {
			return e
		}
		switch typ {
		case 42:
			if string(m.bytes(1)) != d.capture.VideoID {
				return errors.New("YouTube devolvió otro video")
			}
			id, e := decode(m.bytes(2))
			if e != nil {
				return e
			}
			t := d.tracks[int(id.num(1))]
			if t == nil {
				return errors.New("YouTube cambió el formato seleccionado")
			}
			t.id = m.bytes(2)
			t.target = m.num(3)
			if m.num(10) > 0 {
				t.target = m.num(9) * 1000 / m.num(10)
			}
			t.endSegment = int(m.num(4))
		case 20:
			if string(m.bytes(2)) != d.capture.VideoID {
				return errors.New("contenido distinto al video seleccionado")
			}
			id, e := decode(m.bytes(13))
			if e != nil {
				return e
			}
			itag := m.num(3)
			if itag == 0 {
				itag = id.num(1)
			}
			t := d.tracks[int(itag)]
			if t == nil {
				return errors.New("pista no solicitada")
			}
			if m.num(1) > 255 || d.headers[byte(m.num(1))] != nil || m.num(7) != 0 || m.num(17) != 0 {
				return errors.New("cabecera SABR no compatible")
			}
			s := &segment{track: t, init: m.num(8) != 0, seq: int(m.num(9)), start: m.num(11), duration: m.num(12), length: int64(m.num(14))}
			if tr, e := decode(m.bytes(15)); e == nil && tr.num(3) > 0 {
				s.start = tr.num(1) * 1000 / tr.num(3)
				s.duration = (tr.num(1)+tr.num(2))*1000/tr.num(3) - s.start
			}
			s.skip = s.init && t.initialized || !s.init && s.seq <= t.last
			if !s.init && !s.skip && (!t.initialized || (t.last >= 0 && s.seq != t.last+1) || (t.last < 0 && s.seq > 1) || s.start > t.end+2) {
				return fmt.Errorf("secuencia SABR discontinua: pista %d segmento %d después de %d, inicio %d fin %d", itag, s.seq, t.last, s.start, t.end)
			}
			d.headers[byte(m.num(1))] = s
		case 35:
			d.backoff = time.Duration(m.num(4)) * time.Millisecond
			if cookie := m.bytes(7); len(cookie) > 0 {
				d.streamer = d.streamer.without(3).blob(3, cookie)
			}
		case 43:
			raw := string(m.bytes(1))
			if !ValidURL(raw) {
				return errors.New("redirección SABR inválida")
			}
			d.capture.URL = raw
		case 44:
			return errors.New("YouTube rechazó la reproducción SABR")
		case 46:
			return errors.New("YouTube pide renovar el reproductor; recarga la página y reenvía la descarga")
		case 57:
			key := m.num(1)
			if m.num(5) != 2 || d.contexts[key] == nil {
				d.contexts[key] = m.bytes(3)
			}
			if m.num(4) != 0 {
				d.active[key] = true
			}
		case 58:
			if m.num(1) == 3 {
				return errors.New("YouTube rechazó el contexto; reproduce el video y reenvía la descarga")
			}
		case 59:
			for _, f := range m {
				if f.key&7 != 0 {
					continue
				}
				switch f.key >> 3 {
				case 1:
					d.active[f.value] = true
				case 2:
					delete(d.active, f.value)
				case 3:
					delete(d.contexts, f.value)
				}
			}
		}
	}
}
