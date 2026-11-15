// Package native implements the versioned Flux browser bridge. It never reads
// browser profiles, cookies, credential stores or arbitrary local files.
package native

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/sabr"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const HostName = "com.brokendownloader.bridge"
const MaxMessage = 1024 * 1024

type Request struct {
	Version   int             `json:"version"`
	ID        string          `json:"id"`
	Operation string          `json:"operation"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}
type Response struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	OK      bool            `json:"ok"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
}
type Identity struct {
	BrowserID   string
	ExtensionID string
	BrowserIDs  []string
}
type AddPayload struct {
	URLs     []string `json:"urls"`
	Stream   string   `json:"stream,omitempty"`
	Filename string   `json:"filename,omitempty"`
	Source   string   `json:"source,omitempty"`
	Browser  string   `json:"browser,omitempty"`
	PageURL  string   `json:"pageUrl,omitempty"`
}

var youtubeFormat = regexp.MustCompile(`^youtube:[0-9]{1,4}:[0-9]{1,4}:(mp4|m4a|webm)$`)

type StreamProbe struct {
	URL string `json:"url"`
}
type ActionPayload struct {
	ID     string `json:"id"`
	Action string `json:"action"`
}
type HeartbeatPayload struct {
	BrowserID   string `json:"browserId"`
	ExtensionID string `json:"extensionId"`
	Version     string `json:"version"`
}
type Caller func(context.Context, string, any) (json.RawMessage, error)

func (i Identity) allowsBrowser(id string) bool {
	if id == i.BrowserID && id != "" {
		return true
	}
	for _, b := range i.BrowserIDs {
		if id == b {
			return true
		}
	}
	return false
}

func ReadFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(header[:])
	if n == 0 || n > MaxMessage {
		return nil, fmt.Errorf("native message length outside 1..%d", MaxMessage)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	if !utf8.Valid(b) {
		return nil, errors.New("invalid UTF-8")
	}
	return b, nil
}
func WriteFrame(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) == 0 || len(b) > MaxMessage {
		return errors.New("native response too large")
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(b)))
	if err = writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, b)
}
func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func DecodeStrict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("expected exactly one JSON value")
	}
	return nil
}
func webURL(s string) bool {
	if len(s) > 16384 {
		return false
	}
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

// Dispatch validates a small public allowlist before forwarding to local IPC.
// Browser extensions cannot supply a destination directory or arbitrary headers.
func Dispatch(ctx context.Context, raw []byte, identity Identity, call Caller) Response {
	r := Response{Version: 1}
	var req Request
	if err := DecodeStrict(raw, &req); err != nil {
		r.Error = "invalid request: " + err.Error()
		return r
	}
	r.ID = req.ID
	if req.Version != 1 || len(req.ID) == 0 || len(req.ID) > 128 {
		r.Error = "unsupported version or invalid request id"
		return r
	}
	var payload any
	operation := req.Operation
	switch operation {
	case "health", "list", "open", "open.progress":
		if len(req.Payload) > 0 && string(req.Payload) != "null" && string(req.Payload) != "{}" {
			r.Error = "operation has no payload"
			return r
		}
		if operation == "list" {
			operation = "downloads.recent"
		}
	case "add":
		var p AddPayload
		if err := DecodeStrict(req.Payload, &p); err != nil {
			r.Error = "invalid add payload"
			return r
		}
		if len(p.URLs) < 1 || len(p.URLs) > 100 {
			r.Error = "expected 1..100 URLs"
			return r
		}
		if p.Stream != "" && (len(p.URLs) != 1 || (p.Stream != "direct-file" && p.Stream != "hls-ts" && p.Stream != "hls-mp4" && !youtubeFormat.MatchString(p.Stream))) {
			r.Error = "unsupported stream format"
			return r
		}
		for _, s := range p.URLs {
			if !webURL(s) {
				r.Error = "only HTTP(S) URLs without embedded credentials are accepted"
				return r
			}
		}
		if len(p.Filename) > 255 || strings.ContainsAny(p.Filename, "/\\\x00\r\n") {
			r.Error = "invalid filename"
			return r
		}
		if p.PageURL != "" && !webURL(p.PageURL) {
			r.Error = "invalid page URL"
			return r
		}
		if p.Browser == "" {
			p.Browser = identity.BrowserID
		}
		if !identity.allowsBrowser(p.Browser) {
			r.Error = "browser is not registered for this origin"
			return r
		}
		p.Source = "browser"
		payload = p
	case "youtube.capture":
		var p sabr.Capture
		if err := DecodeStrict(req.Payload, &p); err != nil {
			r.Error = "invalid playback context"
			return r
		}
		if err := p.Validate(); err != nil {
			r.Error = "invalid playback context"
			return r
		}
		payload = p
	case "hls.inspect", "youtube.inspect":
		var p StreamProbe
		if err := DecodeStrict(req.Payload, &p); err != nil || !webURL(p.URL) {
			r.Error = "invalid streaming manifest URL"
			return r
		}
		payload = p
	case "action":
		var p ActionPayload
		if err := DecodeStrict(req.Payload, &p); err != nil || len(p.ID) == 0 || len(p.ID) > 128 {
			r.Error = "invalid action payload"
			return r
		}
		switch p.Action {
		case "pause", "resume", "cancel", "retry":
		default:
			r.Error = "unsupported download action"
			return r
		}
		operation = "downloads.action"
		payload = p
	case "browser.downloads.sync":
		var p model.BrowserDownloadsSync
		if err := DecodeStrict(req.Payload, &p); err != nil || !identity.allowsBrowser(p.Browser) {
			r.Error = "invalid browser download sync"
			return r
		}
		payload = p
	case "browser.heartbeat":
		var p HeartbeatPayload
		if err := DecodeStrict(req.Payload, &p); err != nil || len(p.Version) > 64 {
			r.Error = "invalid heartbeat"
			return r
		}
		if !identity.allowsBrowser(p.BrowserID) || p.ExtensionID != identity.ExtensionID {
			r.Error = "heartbeat identity mismatch"
			return r
		}
		payload = p
	default:
		r.Error = "operation is not available to browser extensions"
		return r
	}
	result, err := call(ctx, operation, payload)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	r.OK = true
	r.Result = result
	return r
}

// Serve writes protocol frames exclusively to out. Diagnostics belong on stderr.
func Serve(ctx context.Context, in io.Reader, out io.Writer, identity Identity, call Caller) error {
	for {
		b, err := ReadFrame(in)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err = WriteFrame(out, Dispatch(ctx, b, identity, call)); err != nil {
			return err
		}
	}
}
