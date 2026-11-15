package ipc

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brokendownloader/flux/internal/platform"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Version = 1

type Endpoint struct {
	Address string `json:"address"`
	Token   string `json:"token"`
}
type Request struct {
	Version   int             `json:"version"`
	Operation string          `json:"operation"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}
type Response struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}
type Handler func(context.Context, string, json.RawMessage) (any, error)

func endpointPath() string { return filepath.Join(platform.DataDir(), "engine-endpoint.json") }
func Serve(ctx context.Context, handle Handler) (func(), error) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	b := make([]byte, 32)
	if _, e = rand.Read(b); e != nil {
		l.Close()
		return nil, e
	}
	ep := Endpoint{l.Addr().String(), hex.EncodeToString(b)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/command", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+ep.Token)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "JSON required", 415)
			return
		}
		var req Request
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || req.Version != Version {
			http.Error(w, "invalid versioned request", 400)
			return
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			http.Error(w, "trailing content", 400)
			return
		}
		data, err := handle(r.Context(), req.Operation, req.Payload)
		res := Response{OK: err == nil, Data: data}
		if err != nil {
			res.Data = nil
			res.Error = err.Error()
		}
		json.NewEncoder(w).Encode(res)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	raw, _ := json.Marshal(ep)
	tmp := endpointPath() + ".tmp"
	if e = os.WriteFile(tmp, raw, 0600); e == nil {
		e = os.Rename(tmp, endpointPath())
	}
	if e != nil {
		l.Close()
		return nil, e
	}
	go srv.Serve(l)
	return func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
		os.Remove(endpointPath())
	}, nil
}

var launch sync.Mutex

// CallExisting sends a command without launching an engine during removal.
func CallExisting(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	return call(ctx, op, payload)
}

var localClient = &http.Client{
	Timeout:       60 * time.Second,
	Transport:     &http.Transport{Proxy: nil, MaxIdleConns: 8, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func Call(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	if _, e := call(ctx, "health", nil); e != nil {
		if e = ensure(ctx); e != nil {
			return nil, e
		}
	}
	return call(ctx, op, payload)
}
func ensure(ctx context.Context) error {
	launch.Lock()
	defer launch.Unlock()
	if _, e := call(ctx, "health", nil); e == nil {
		return nil
	}
	exe, _ := os.Executable()
	engine := filepath.Join(filepath.Dir(exe), "BrokenDownloader.Engine.exe")
	if _, e := os.Stat(engine); e != nil {
		return errors.New("engine unavailable; start BrokenDownloader.Engine.exe")
	}
	cmd := exec.Command(engine)
	hide(cmd)
	if e := cmd.Start(); e != nil {
		return errors.New("cannot start engine")
	}
	go cmd.Wait()
	for i := 0; i < 50; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		if _, e := call(ctx, "health", nil); e == nil {
			return nil
		}
	}
	return errors.New("engine startup timed out")
}
func call(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	raw, e := os.ReadFile(endpointPath())
	if e != nil {
		return nil, e
	}
	var ep Endpoint
	if json.Unmarshal(raw, &ep) != nil {
		return nil, errors.New("invalid local endpoint")
	}
	host, _, e := net.SplitHostPort(ep.Address)
	if e != nil || host != "127.0.0.1" || len(ep.Token) != 64 {
		return nil, errors.New("invalid local endpoint")
	}
	p, e := json.Marshal(payload)
	if e != nil {
		return nil, e
	}
	raw, _ = json.Marshal(Request{Version: 1, Operation: op, Payload: p})
	req, e := http.NewRequestWithContext(ctx, "POST", "http://"+ep.Address+"/v1/command", bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+ep.Token)
	res, e := localClient.Do(req)
	if e != nil {
		return nil, errors.New("engine disconnected")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("engine HTTP %d", res.StatusCode)
	}
	var reply struct {
		OK    bool            `json:"ok"`
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&reply); e != nil {
		return nil, e
	}
	if !reply.OK {
		return nil, errors.New(strings.TrimSpace(reply.Error))
	}
	return reply.Data, nil
}
