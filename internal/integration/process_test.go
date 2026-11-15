//go:build windows

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/model"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestEngineProcessCrashRecovery(t *testing.T) {
	bin := os.Getenv("FLUX_ENGINE_TEST_BINARY")
	if bin == "" {
		t.Skip("set FLUX_ENGINE_TEST_BINARY to built Windows engine executable")
	}
	bin, e := filepath.Abs(bin)
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	t.Setenv("FLUX_DATA_DIR", filepath.Join(root, "data"))
	data := bytes.Repeat([]byte("Flux independent transfer fixture\x00"), 262144)
	var resumed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"fixture-v1"`)
		w.Header().Set("Accept-Ranges", "bytes")
		start, end := 0, len(data)-1
		if h := r.Header.Get("Range"); h != "" {
			var a, b int
			if _, e := fmt.Sscanf(h, "bytes=%d-%d", &a, &b); e != nil {
				w.WriteHeader(416)
				return
			}
			start, end = a, b
			if start > 0 && start%(len(data)/4) != 0 && end-start > 0 {
				resumed.Store(true)
			}
			if start < 0 || end >= len(data) || start > end {
				w.WriteHeader(416)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
			w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
			w.WriteHeader(206)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		}
		for p := start; p <= end; p += 8192 {
			if r.Context().Err() != nil {
				return
			}
			n := min(end+1, p+8192)
			if _, e := w.Write(data[p:n]); e != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}))
	defer srv.Close()
	var proc *exec.Cmd
	start := func() {
		proc = exec.Command(bin)
		proc.Env = os.Environ()
		proc.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		if e := proc.Start(); e != nil {
			t.Fatal(e)
		}
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if _, e := ipc.Call(context.Background(), "health", nil); e == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		proc.Process.Kill()
		proc.Wait()
		t.Fatal("engine health startup failed")
	}
	stop := func() {
		if proc != nil && proc.Process != nil {
			proc.Process.Kill()
			proc.Wait()
			proc = nil
		}
	}
	defer stop()
	start()
	sum := sha256.Sum256(data)
	raw, e := ipc.Call(context.Background(), "downloads.add", model.AddRequest{URLs: []string{srv.URL + "/fixture.bin"}, Directory: filepath.Join(root, "downloads"), ExpectedSHA256: hex.EncodeToString(sum[:])})
	if e != nil {
		t.Fatal(e)
	}
	var added []model.Download
	if json.Unmarshal(raw, &added) != nil || len(added) != 1 {
		t.Fatal(string(raw))
	}
	id := added[0].ID
	list := func() model.Download {
		raw, e := ipc.Call(context.Background(), "list", nil)
		if e != nil {
			t.Fatal(e)
		}
		var ds []model.Download
		if e = json.Unmarshal(raw, &ds); e != nil {
			t.Fatal(e)
		}
		for _, d := range ds {
			if d.ID == id {
				return d
			}
		}
		t.Fatal("task missing")
		return model.Download{}
	}
	deadline := time.Now().Add(12 * time.Second)
	for {
		d := list()
		if d.Completed >= 5*1024*1024 && d.Status == "downloading" {
			break
		}
		if d.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("no partial progress %+v", d)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	start()
	d := list()
	if d.Status != "paused" {
		t.Fatalf("crash task not recovered paused: %+v", d)
	}
	resumed.Store(false)
	if _, e = ipc.Call(context.Background(), "downloads.action", map[string]string{"id": id, "action": "resume"}); e != nil {
		t.Fatal(e)
	}
	deadline = time.Now().Add(25 * time.Second)
	for {
		d = list()
		if d.Status == "completed" {
			break
		}
		if d.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("resume failed %+v", d)
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, e := os.ReadFile(filepath.Join(root, "downloads", "fixture.bin"))
	if e != nil || !bytes.Equal(got, data) {
		t.Fatalf("recovered bytes mismatch %v", e)
	}
	if !resumed.Load() {
		t.Fatal("no resumed range observed")
	}
	second := exec.Command(bin)
	second.Env = os.Environ()
	second.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, e := second.CombinedOutput()
	if e == nil || !strings.Contains(string(out), "lock") {
		t.Fatalf("second process admitted: %s %v", out, e)
	}
}
