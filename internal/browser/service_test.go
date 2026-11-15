package browser

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memoryRegistry map[string]string

func (r memoryRegistry) ReadDefault(k string) (string, error) {
	v, ok := r[k]
	if !ok {
		return "", errors.New("missing")
	}
	return v, nil
}
func (r memoryRegistry) WriteDefault(k, v string) error { r[k] = v; return nil }
func (r memoryRegistry) DeleteDefault(k string) error   { delete(r, k); return nil }
func testService(t *testing.T) *Service {
	t.Helper()
	d := t.TempDir()
	host := filepath.Join(d, "nativehost.exe")
	if e := os.WriteFile(host, []byte("test fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := NewService(d, host)
	if e != nil {
		t.Fatal(e)
	}
	s.reg = memoryRegistry{}
	s.now = func() time.Time { return time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC) }
	return s
}
func find(t *testing.T, rows []Browser, id string) Browser {
	t.Helper()
	for _, b := range rows {
		if b.ID == id {
			return b
		}
	}
	t.Fatal(id)
	return Browser{}
}

const extA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const extB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func TestRegistrationIsNotConnection(t *testing.T) {
	s := testService(t)
	rows, e := s.Register(RegisterRequest{"chrome", extA})
	if e != nil {
		t.Fatal(e)
	}
	b := find(t, rows, "chrome")
	if !b.HostRegistered || b.ExtensionState != "pending" || b.Compatibility != "unverified" {
		t.Fatal(b)
	}
	rows, e = s.Heartbeat(HeartbeatRequest{"chrome", extA, "0.1"})
	if e != nil {
		t.Fatal(e)
	}
	if find(t, rows, "chrome").ExtensionState != "connected" {
		t.Fatal(rows)
	}
	s.now = func() time.Time { return time.Date(2026, 11, 5, 0, 5, 0, 0, time.UTC) }
	rows, _ = s.List()
	if find(t, rows, "chrome").ExtensionState != "pending" {
		t.Fatal("expired heartbeat stayed connected")
	}
}
func TestSharedRegistrationPreservesOtherOrigins(t *testing.T) {
	s := testService(t)
	if _, e := s.Register(RegisterRequest{"chrome", extA}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Register(RegisterRequest{"brave", extB}); e != nil {
		t.Fatal(e)
	}
	a, _ := findAdapter("chrome")
	p := s.manifestPath(a.RegistryRoot)
	b, _ := os.ReadFile(p)
	var manifest struct {
		Origins []string `json:"allowed_origins"`
	}
	if e := json.Unmarshal(b, &manifest); e != nil || len(manifest.Origins) != 2 {
		t.Fatalf("%s %v", b, e)
	}
	if _, e := s.Disconnect("chrome"); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), extA) || !strings.Contains(string(b), extB) {
		t.Fatal(string(b))
	}
	rows, _ := s.List()
	if !find(t, rows, "brave").HostRegistered {
		t.Fatal("removed other browser registration")
	}
}
func TestForeignRegistryEntryNotOverwritten(t *testing.T) {
	s := testService(t)
	a, _ := findAdapter("chrome")
	key := `HKCU\` + a.RegistryRoot + `\` + HostName
	s.reg.(memoryRegistry)[key] = filepath.Join(t.TempDir(), "other.json")
	if _, e := s.Register(RegisterRequest{"chrome", extA}); e == nil {
		t.Fatal("foreign registration overwritten")
	}
}
func TestCallerOriginAndManualPathValidation(t *testing.T) {
	s := testService(t)
	if _, e := s.AddManual(ManualRequest{"chrome", filepath.Join(t.TempDir(), "chrome.exe")}); e == nil {
		t.Fatal("nonexistent executable accepted")
	}
	if _, e := s.Register(RegisterRequest{"chrome", "not-an-id"}); e == nil {
		t.Fatal("invalid extension accepted")
	}
	_, _ = s.Register(RegisterRequest{"chrome", extA})
	if _, _, e := s.Authenticate([]string{"chrome-extension://" + extB + "/"}); e == nil {
		t.Fatal("unregistered origin accepted")
	}
	id, bs, e := s.Authenticate([]string{"chrome-extension://" + extA + "/", "--parent-window=0"})
	if e != nil || id != extA || len(bs) != 1 || bs[0] != "chrome" {
		t.Fatalf("%q %v %v", id, bs, e)
	}
	if _, e = s.Heartbeat(HeartbeatRequest{"edge", extA, "1"}); e == nil {
		t.Fatal("heartbeat impersonated unregistered browser")
	}
}

func TestDatabasePersistenceAndManualDerivative(t *testing.T) {
	s := testService(t)
	var database []byte
	if e := s.SetPersistence(func() ([]byte, error) { return database, nil }, func(b []byte) error { database = append([]byte(nil), b...); return nil }); e != nil {
		t.Fatal(e)
	}
	exe := filepath.Join(t.TempDir(), "librewolf.exe")
	if e := os.WriteFile(exe, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	rows, e := s.AddManual(ManualRequest{"other-firefox", exe})
	if e != nil || !find(t, rows, "other-firefox").Manual {
		t.Fatalf("%v %v", rows, e)
	}
	if len(database) == 0 || !strings.Contains(string(database), "librewolf.exe") {
		t.Fatal("manual integration missing from canonical database")
	}
	if _, e = s.AddManual(ManualRequest{"safari", exe}); e == nil {
		t.Fatal("Safari falsely supported")
	}
	if b := find(t, rows, "safari"); b.Compatibility != "unsupported" || b.Detected {
		t.Fatal(b)
	}
	if e = os.Remove(ConfigPath(s.dataDir)); e != nil {
		t.Fatal(e)
	}
	rows, e = s.List()
	if e != nil || !find(t, rows, "other-firefox").Manual {
		t.Fatal("canonical database was not used")
	}
	if e = s.SetPersistence(func() ([]byte, error) { return database, nil }, func(b []byte) error { database = b; return nil }); e != nil {
		t.Fatal(e)
	}
	if !isFile(ConfigPath(s.dataDir)) {
		t.Fatal("host allowlist was not materialized")
	}
}
