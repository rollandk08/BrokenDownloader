package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/store"
)

func fixture(t *testing.T) (*Engine, *store.Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(s, filepath.Join(root, "parts"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := e.Settings()
	cfg.DownloadDirectory = filepath.Join(root, "downloads")
	cfg.Retries = 0
	cfg.ConnectionsPerDownload = 4
	cfg.TimeoutSeconds = 3
	if err = e.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close(); s.Close() })
	return e, s, root
}
func addOne(t *testing.T, e *Engine, raw, name string) model.Download {
	t.Helper()
	ds, err := e.Add(model.AddRequest{URLs: []string{raw}, Filename: name})
	if err != nil {
		t.Fatal(err)
	}
	return ds[0]
}
func waitFor(t *testing.T, e *Engine, id string, condition func(model.Download) bool) model.Download {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		d, err := e.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if condition(d) {
			return d
		}
		time.Sleep(10 * time.Millisecond)
	}
	d, _ := e.Get(id)
	t.Fatalf("timed out: %+v", d)
	return d
}
func finished(t *testing.T, e *Engine, id string) model.Download {
	return waitFor(t, e, id, func(d model.Download) bool { return d.Status == "completed" || d.Status == "failed" })
}

type rangeFixture struct {
	mu     sync.Mutex
	data   []byte
	etag   string
	slow   bool
	ranges [][2]int64
}

func (f *rangeFixture) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	data := append([]byte(nil), f.data...)
	etag := f.etag
	slow := f.slow
	f.mu.Unlock()
	start, end := int64(0), int64(len(data)-1)
	status := 200
	header := r.Header.Get("Range")
	if header != "" {
		if _, err := fmt.Sscanf(header, "bytes=%d-%d", &start, &end); err != nil {
			http.Error(w, "bad", 400)
			return
		}
		if start < 0 || end >= int64(len(data)) || end < start {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(data)))
			w.WriteHeader(416)
			return
		}
		status = 206
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		f.mu.Lock()
		f.ranges = append(f.ranges, [2]int64{start, end})
		f.mu.Unlock()
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Length", fmt.Sprint(end-start+1))
	w.WriteHeader(status)
	for p := start; p <= end; {
		n := min(int64(4096), end-p+1)
		if _, err := w.Write(data[p : p+n]); err != nil {
			return
		}
		if flush, ok := w.(http.Flusher); ok {
			flush.Flush()
		}
		p += n
		if slow && end-start > 1 {
			time.Sleep(4 * time.Millisecond)
		}
	}
}

func TestSegmentedDownloadAndHash(t *testing.T) {
	e, s, _ := fixture(t)
	payload := bytes.Repeat([]byte("ranged-content\x00"), 65536)
	hash := sha256.Sum256(payload)
	f := &rangeFixture{data: payload, etag: `"v1"`}
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	defer server.Close()
	ds, err := e.Add(model.AddRequest{URLs: []string{server.URL + "/file"}, Filename: "verified.bin", ExpectedSHA256: hex.EncodeToString(hash[:])})
	if err != nil {
		t.Fatal(err)
	}
	d := finished(t, e, ds[0].ID)
	if d.Status != "completed" {
		t.Fatal(d.Error)
	}
	got, err := os.ReadFile(filepath.Join(d.Directory, d.Filename))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatal("incorrect output", err)
	}
	segs, err := s.Segments(d.ID)
	if err != nil || len(segs) != 4 {
		t.Fatalf("expected 4 segments: %+v %v", segs, err)
	}
	if !validSegments(e.tempRoot, d.ID, int64(len(payload)), segs) {
		t.Fatal("ranges overlap or leave a gap")
	}
	if d.Completed != int64(len(payload)) {
		t.Fatal(d)
	}
}

func TestPauseResumeUsesDurableOffsets(t *testing.T) {
	e, s, _ := fixture(t)
	f := &rangeFixture{data: bytes.Repeat([]byte("resume"), 200000), etag: `"stable"`, slow: true}
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "resume.bin")
	waitFor(t, e, d.ID, func(d model.Download) bool { return d.Completed > 64*1024 })
	if err := e.Action(d.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	paused, _ := e.Get(d.ID)
	if paused.Status != "paused" || paused.Completed == 0 {
		t.Fatal(paused)
	}
	segs, _ := s.Segments(d.ID)
	sum := int64(0)
	wanted := map[int64]bool{}
	for _, x := range segs {
		sum += x.Completed
		if x.Completed < x.End-x.Start {
			wanted[x.Start+x.Completed] = true
		}
		st, err := os.Stat(x.Path)
		if err != nil || st.Size() != x.Completed {
			t.Fatalf("checkpoint not durable %+v %v", x, err)
		}
	}
	if sum != paused.Completed {
		t.Fatalf("checkpoint mismatch %d / %d", sum, paused.Completed)
	}
	f.mu.Lock()
	f.ranges = nil
	f.mu.Unlock()
	if err := e.Action(d.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	d = finished(t, e, d.ID)
	if d.Status != "completed" {
		t.Fatal(d.Error)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	found := false
	for _, x := range f.ranges {
		if wanted[x[0]] && x[0] > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("resume did not request checkpoint offsets", f.ranges, wanted)
	}
}

func TestChangedValidatorDiscardsOldParts(t *testing.T) {
	e, _, _ := fixture(t)
	old := bytes.Repeat([]byte("old"), 300000)
	newData := bytes.Repeat([]byte("new"), 300000)
	f := &rangeFixture{data: old, etag: `"old"`, slow: true}
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "changed.bin")
	waitFor(t, e, d.ID, func(d model.Download) bool { return d.Completed > 32*1024 })
	if err := e.Action(d.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.data = newData
	f.etag = `"new"`
	f.mu.Unlock()
	if err := e.Action(d.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	d = finished(t, e, d.ID)
	if d.Status != "completed" {
		t.Fatal(d.Error)
	}
	got, _ := os.ReadFile(filepath.Join(d.Directory, d.Filename))
	if !bytes.Equal(got, newData) {
		t.Fatal("mixed representations")
	}
}

func TestRangeIgnoredFallsBackToSingleResponse(t *testing.T) {
	e, _, _ := fixture(t)
	payload := bytes.Repeat([]byte("fallback"), 40000)
	var full atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"stable"`)
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-0/%d", len(payload)))
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(206)
			w.Write(payload[:1])
			return
		}
		full.Add(1)
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write(payload)
	}))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "fallback.bin")
	d = finished(t, e, d.ID)
	if d.Status != "completed" {
		t.Fatal(d.Error)
	}
	got, _ := os.ReadFile(filepath.Join(d.Directory, d.Filename))
	if !bytes.Equal(got, payload) || full.Load() < 2 {
		t.Fatal("fallback failed")
	}
}

func TestUnknownLengthAndEmptyFile(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprint(empty), func(t *testing.T) {
			e, _, _ := fixture(t)
			payload := []byte("unknown length content")
			if empty {
				payload = nil
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if empty {
					w.Header().Set("Content-Range", "bytes */0")
					w.WriteHeader(416)
					return
				}
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				w.Write(payload)
			}))
			defer server.Close()
			d := addOne(t, e, server.URL+"/file", "unknown.bin")
			d = finished(t, e, d.ID)
			if d.Status != "completed" || d.Total != int64(len(payload)) {
				t.Fatalf("%+v", d)
			}
			got, err := os.ReadFile(filepath.Join(d.Directory, d.Filename))
			if err != nil || !bytes.Equal(got, payload) {
				t.Fatal(err)
			}
		})
	}
}

func TestHashMismatchNeverPublishes(t *testing.T) {
	e, _, _ := fixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("actual")) }))
	defer server.Close()
	ds, err := e.Add(model.AddRequest{URLs: []string{server.URL + "/file"}, Filename: "hash.bin", ExpectedSHA256: strings.Repeat("0", 64)})
	if err != nil {
		t.Fatal(err)
	}
	d := finished(t, e, ds[0].ID)
	if d.Status != "failed" || !strings.Contains(d.Error, "SHA-256") {
		t.Fatal(d)
	}
	if _, err = os.Stat(filepath.Join(d.Directory, d.Filename)); !os.IsNotExist(err) {
		t.Fatal("published invalid output")
	}
}

func TestDoesNotOverwriteFileCreatedDuringTransfer(t *testing.T) {
	e, _, _ := fixture(t)
	f := &rangeFixture{data: bytes.Repeat([]byte("x"), 500000), etag: `"a"`, slow: true}
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "existing.bin")
	waitFor(t, e, d.ID, func(d model.Download) bool { return d.Completed > 0 })
	existing := filepath.Join(d.Directory, d.Filename)
	if err := os.WriteFile(existing, []byte("do not replace"), 0600); err != nil {
		t.Fatal(err)
	}
	d = finished(t, e, d.ID)
	got, _ := os.ReadFile(existing)
	if d.Status != "failed" || string(got) != "do not replace" {
		t.Fatal("overwritten", d)
	}
}

func TestTransientStatusRetriesAndSecretsStayOutOfErrors(t *testing.T) {
	e, _, _ := fixture(t)
	cfg, _ := e.Settings()
	cfg.Retries = 1
	e.UpdateSettings(cfg)
	var count atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("ok"))
	}))
	d := addOne(t, e, server.URL+"/file?token=SECRET", "retry.bin")
	d = finished(t, e, d.ID)
	server.Close()
	if d.Status != "completed" || count.Load() < 3 {
		t.Fatal(d)
	}
	d = addOne(t, e, server.URL+"/file?token=SECRET", "unreachable.bin")
	d = finished(t, e, d.ID)
	if strings.Contains(d.Error, "SECRET") || strings.Contains(d.Error, "token=") {
		t.Fatal("URL secret in diagnostic", d.Error)
	}
	u, _ := url.Parse("http://example.test/?token=SECRET")
	if strings.Contains(safeError(&url.Error{Op: "Get", URL: u.String(), Err: fmt.Errorf("dial failed")}), "SECRET") {
		t.Fatal("unsafe URL error")
	}
}

func TestRedirectsAndAccessErrors(t *testing.T) {
	e, _, _ := fixture(t)
	var accessRequests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file" {
			if r.Header.Get("Referer") != "" {
				t.Error("redirect leaked source URL")
			}
			fmt.Fprint(w, "redirect payload")
			return
		}
		var code int
		fmt.Sscanf(r.URL.Path, "/status/%d", &code)
		if code >= 300 && code < 400 {
			http.Redirect(w, r, "/file", code)
			return
		}
		accessRequests.Add(1)
		w.WriteHeader(code)
	}))
	defer server.Close()
	for _, code := range []int{301, 302, 303, 307, 308, 401, 403, 404} {
		d := addOne(t, e, fmt.Sprintf("%s/status/%d?token=secret", server.URL, code), fmt.Sprintf("status-%d.bin", code))
		d = finished(t, e, d.ID)
		if code < 400 && d.Status != "completed" {
			t.Fatalf("redirect %d: %s", code, d.Error)
		}
		if code >= 400 && (d.Status != "failed" || d.Error != fmt.Sprintf("HTTP %d", code)) {
			t.Fatalf("access status %d: %+v", code, d)
		}
	}
	if accessRequests.Load() != 3 {
		t.Fatal("access errors were retried")
	}
}

func TestRateLimitRetry(t *testing.T) {
	e, _, _ := fixture(t)
	cfg, _ := e.Settings()
	cfg.Retries = 1
	if err := e.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, "ok")
	}))
	defer server.Close()
	start := time.Now()
	d := addOne(t, e, server.URL+"/rate", "rate.bin")
	if d = finished(t, e, d.ID); d.Status != "completed" || time.Since(start) < time.Second {
		t.Fatalf("rate limit was not respected: %+v", d)
	}
}

func TestValidationBatchReservationAndRecovery(t *testing.T) {
	e, s, root := fixture(t)
	for _, raw := range []string{"file:///tmp/a", "http://user:pass@example.com/a", "javascript:alert(1)"} {
		if _, err := e.Add(model.AddRequest{URLs: []string{raw}}); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	for _, name := range []string{"../x", "a:b", "NUL.txt", "unsafe.", "a\\b"} {
		if _, err := e.Add(model.AddRequest{URLs: []string{"http://example.test/a"}, Filename: name}); err == nil {
			t.Fatal("accepted name", name)
		}
	}
	ds, err := e.Add(model.AddRequest{URLs: []string{"http://example.test/a"}, Filename: "reserved.bin", StartPaused: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Add(model.AddRequest{URLs: []string{"http://example.test/b"}, Filename: "reserved.bin", StartPaused: true}); err == nil {
		t.Fatal("duplicate reserved")
	}
	d := ds[0]
	d.Status = "downloading"
	d.Completed = 12
	if err = s.Save(&d); err != nil {
		t.Fatal(err)
	}
	if err = e.Close(); err != nil {
		t.Fatal(err)
	}
	e2, err := New(s, filepath.Join(root, "parts"))
	if err != nil {
		t.Fatal(err)
	}
	defer e2.Close()
	d, _ = e2.Get(d.ID)
	if d.Status != "paused" {
		t.Fatal("recovery auto started", d)
	}
}

func TestMalformedRangeNeverPublishes(t *testing.T) {
	e, _, _ := fixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"a"`)
		if r.Header.Get("Range") == "bytes=0-0" {
			w.Header().Set("Content-Range", "bytes 0-0/100000")
			w.Header().Set("Content-Length", "1")
			w.WriteHeader(206)
			w.Write([]byte("x"))
			return
		}
		w.Header().Set("Content-Range", "bytes 9-10/100000")
		w.WriteHeader(206)
		w.Write([]byte("xx"))
	}))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "invalid.bin")
	d = finished(t, e, d.ID)
	if d.Status != "failed" {
		t.Fatal(d)
	}
	if _, err := os.Stat(filepath.Join(d.Directory, d.Filename)); !os.IsNotExist(err) {
		t.Fatal("invalid range published")
	}
}

func TestRecoverAfterPublishedFileBeforeDatabaseCommit(t *testing.T) {
	e, s, root := fixture(t)
	data := []byte("confirmed output after crash")
	d := model.Download{ID: newID(), URL: "http://127.0.0.1:1/not-used", Filename: "recovered.bin", Directory: filepath.Join(root, "downloads"), Status: "assembling", Total: int64(len(data)), Completed: int64(len(data))}
	if _, err := safeDirectory(d.Directory, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(&d); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if err := e.writeFinalManifest(&d, hex.EncodeToString(hash[:])); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.Directory, d.Filename), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Action(d.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	d = finished(t, e, d.ID)
	if d.Status != "completed" || d.Total != int64(len(data)) {
		t.Fatalf("finalization recovery failed: %+v", d)
	}
}

func TestStaleOwnedAssemblyIsRebuilt(t *testing.T) {
	e, s, root := fixture(t)
	data := []byte("complete part")
	d := model.Download{ID: newID(), URL: "http://example.test/file", Filename: "stale.bin", Directory: filepath.Join(root, "downloads"), Status: "paused", Total: int64(len(data))}
	if _, err := safeDirectory(d.Directory, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(&d); err != nil {
		t.Fatal(err)
	}
	segs := e.plan(d.ID, remote{total: int64(len(data))}, 1)
	if _, err := safeDirectory(filepath.Dir(segs[0].Path), true); err != nil {
		t.Fatal(err)
	}
	segs[0].Completed = int64(len(data))
	if err := os.WriteFile(segs[0].Path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d.Directory, ".flux-"+d.ID+".assembling"), []byte("old incomplete assembly"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.assemble(context.Background(), &d, segs); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(d.Directory, d.Filename))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("stale output", err)
	}
}

func TestCancelCleansPartialStateAndDoesNotDeleteCompletedOutput(t *testing.T) {
	e, s, _ := fixture(t)
	f := &rangeFixture{data: bytes.Repeat([]byte("cancel"), 200000), etag: `"stable"`, slow: true}
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	defer server.Close()
	d := addOne(t, e, server.URL+"/file", "cancel.bin")
	waitFor(t, e, d.ID, func(d model.Download) bool { return d.Completed > 0 })
	if err := e.Action(d.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	d, _ = e.Get(d.ID)
	if d.Status != "cancelled" || d.Completed != 0 {
		t.Fatal(d)
	}
	segs, _ := s.Segments(d.ID)
	if len(segs) != 0 {
		t.Fatal("segments retained after cancellation")
	}
	if _, err := os.Stat(filepath.Join(e.tempRoot, d.ID)); !os.IsNotExist(err) {
		t.Fatal("part directory retained")
	}
	if err := e.Action(d.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	d = finished(t, e, d.ID)
	if d.Status != "completed" {
		t.Fatal(d.Error)
	}
	if err := e.Action(d.ID, "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.Directory, d.Filename)); err != nil {
		t.Fatal("completed output deleted", err)
	}
	d, _ = e.Get(d.ID)
	if d.Completed != d.Total || d.Status != "completed" {
		t.Fatal(d)
	}
}

func TestSettingsHaveNoArbitraryConcurrencyQuota(t *testing.T) {
	e, _, _ := fixture(t)
	s, _ := e.Settings()
	s.ConcurrentDownloads = 64
	s.ConnectionsPerDownload = 64
	s.Retries = 25
	s.TimeoutSeconds = 7200
	if err := e.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if c := newClient(s); c.Transport.(*http.Transport).MaxConnsPerHost != 64 {
		t.Fatal("hidden transport cap")
	}
}
