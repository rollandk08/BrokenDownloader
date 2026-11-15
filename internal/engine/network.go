package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/brokendownloader/flux/internal/model"
)

var errChanged = errors.New("el recurso remoto cambió; se descartarán sus partes")
var errRanges = errors.New("el servidor no respeta los rangos solicitados")

var diagnosticURL = regexp.MustCompile(`https?://[^\s"<>]+`)

func safeError(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		return "error de red: " + safeError(u.Err)
	}
	return diagnosticURL.ReplaceAllString(err.Error(), "[URL]")
}

type httpFailure struct {
	status int
	after  time.Duration
}

func (x *httpFailure) Error() string { return fmt.Sprintf("HTTP %d", x.status) }
func transient(err error) bool {
	var h *httpFailure
	if errors.As(err, &h) {
		return h.status == 429 || h.status >= 500
	}
	return !errors.Is(err, errChanged) && !errors.Is(err, errRanges)
}

type remote struct {
	total          int64
	ranges         bool
	etag, modified string
}

func newClient(cfg model.Settings) *http.Client {
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext, ResponseHeaderTimeout: timeout, TLSHandshakeTimeout: timeout, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: cfg.ConnectionsPerDownload, MaxConnsPerHost: cfg.ConnectionsPerDownload, DisableCompression: true}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("demasiadas redirecciones")
		}
		_, err := validateURL(req.URL.String())
		req.Header.Del("Referer")
		return err
	}}
}
func retryDelay(err error, attempt int) time.Duration {
	var h *httpFailure
	if errors.As(err, &h) && h.after > 0 {
		return h.after
	}
	n := time.Duration(1<<min(attempt, 5)) * 500 * time.Millisecond
	return n
}
func responseFailure(resp *http.Response) error {
	wait := time.Duration(0)
	if n, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 32); err == nil && n > 0 {
		wait = time.Duration(n) * time.Second
	} else if t, err := http.ParseTime(resp.Header.Get("Retry-After")); err == nil {
		wait = time.Until(t)
	}
	return &httpFailure{status: resp.StatusCode, after: wait}
}
func rangeInfo(raw string) (start, end, total int64, err error) {
	start, end, total = -1, -1, -1
	if !strings.HasPrefix(raw, "bytes ") {
		err = errors.New("Content-Range inválido")
		return
	}
	parts := strings.Split(strings.TrimPrefix(raw, "bytes "), "/")
	if len(parts) != 2 || parts[1] == "*" {
		err = errors.New("Content-Range sin tamaño válido")
		return
	}
	total, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || total < 0 {
		err = errors.New("tamaño remoto inválido")
		return
	}
	if parts[0] == "*" {
		return
	}
	bounds := strings.Split(parts[0], "-")
	if len(bounds) != 2 {
		err = errors.New("límites Content-Range inválidos")
		return
	}
	start, err = strconv.ParseInt(bounds[0], 10, 64)
	if err != nil {
		return
	}
	end, err = strconv.ParseInt(bounds[1], 10, 64)
	if err != nil {
		return
	}
	if start < 0 || end < start || end >= total {
		err = errors.New("rango remoto fuera del recurso")
	}
	return
}

type timedBody struct {
	io.ReadCloser
	timer   *time.Timer
	cancel  context.CancelFunc
	timeout time.Duration
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timer.Reset(b.timeout)
	}
	return n, err
}
func (b *timedBody) Close() error { b.timer.Stop(); b.cancel(); return b.ReadCloser.Close() }
func request(ctx context.Context, c *http.Client, raw string, headers http.Header, timeout int) (*http.Response, error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header = headers.Clone()
	req.Header.Set("Accept-Encoding", "identity")
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "BrokenDownloader/0.4.0")
	}
	duration := time.Duration(timeout) * time.Second
	timer := time.AfterFunc(duration, cancel)
	resp, err := c.Do(req)
	if err != nil {
		timer.Stop()
		cancel()
		return nil, err
	}
	resp.Body = &timedBody{ReadCloser: resp.Body, timer: timer, cancel: cancel, timeout: duration}
	return resp, nil
}
func probe(ctx context.Context, c *http.Client, d model.Download, cfg model.Settings) (remote, error) {
	resp, err := request(ctx, c, d.URL, http.Header{"Range": []string{"bytes=0-0"}}, cfg.TimeoutSeconds)
	if err != nil {
		return remote{}, err
	}
	defer resp.Body.Close()
	if err := validateDirectResponse(d, resp); err != nil {
		return remote{}, err
	}
	r := remote{total: resp.ContentLength, etag: resp.Header.Get("ETag"), modified: resp.Header.Get("Last-Modified")}
	if resp.Header.Get("Content-Encoding") != "" && resp.Header.Get("Content-Encoding") != "identity" {
		return r, errors.New("servidor ignoró Accept-Encoding: identity")
	}
	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, end, total, err := rangeInfo(resp.Header.Get("Content-Range"))
		if err != nil || start != 0 || end != 0 || total < 1 {
			return r, errors.New("respuesta de sondeo Content-Range inválida")
		}
		if resp.ContentLength >= 0 && resp.ContentLength != 1 {
			return r, errors.New("longitud de sondeo inconsistente")
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 2))
		if err != nil || len(b) != 1 {
			return r, errors.New("cuerpo de sondeo incompleto")
		}
		r.total = total
		r.ranges = true
		return r, nil
	case http.StatusOK:
		if r.total < 0 {
			r.total = -1
		}
		return r, nil
	case http.StatusRequestedRangeNotSatisfiable:
		_, _, total, err := rangeInfo(resp.Header.Get("Content-Range"))
		if err == nil && total == 0 {
			r.total = 0
			return r, nil
		}
		return r, errChanged
	default:
		return r, responseFailure(resp)
	}
}

func validateDirectResponse(d model.Download, resp *http.Response) error {
	if d.Stream == DirectFile && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) {
		kind, _, _ := strings.Cut(strings.ToLower(resp.Header.Get("Content-Type")), ";")
		if strings.TrimSpace(kind) == "text/html" || strings.TrimSpace(kind) == "application/xhtml+xml" {
			return errors.New("el enlace abrió una página en lugar de un archivo; vuelve a usar el navegador")
		}
	}
	return nil
}
func validator(r remote) string {
	if r.etag != "" && !strings.HasPrefix(strings.TrimSpace(r.etag), "W/") {
		return r.etag
	}
	return r.modified
}
func sameRemote(d model.Download, r remote) bool {
	if d.Total >= 0 && r.total >= 0 && d.Total != r.total {
		return false
	}
	if d.ETag != "" && d.ETag != r.etag {
		return false
	}
	if d.LastModified != "" && d.LastModified != r.modified {
		return false
	}
	old := remote{etag: d.ETag, modified: d.LastModified}
	return validator(old) != "" && validator(old) == validator(r)
}
