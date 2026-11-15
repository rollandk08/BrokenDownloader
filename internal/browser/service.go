// Package browser discovers browser installations without reading user profiles.
// Registration is an explicit, per-user action; detection alone never means
// that an extension is installed or that native messaging has been tested.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const HostName = "com.brokendownloader.bridge"
const HeartbeatTTL = 90 * time.Second

type Adapter struct {
	ID, Name, Family, Exe, RegistryRoot string
	Paths                               []string
	Note                                string
}

var adapters = []Adapter{
	{"chrome", "Google Chrome", "chromium", "chrome.exe", `Software\Google\Chrome\NativeMessagingHosts`, []string{`Google\Chrome\Application\chrome.exe`}, "Registro Chrome documentado; conexión aún requiere extensión."},
	{"edge", "Microsoft Edge", "chromium", "msedge.exe", `Software\Microsoft\Edge\NativeMessagingHosts`, []string{`Microsoft\Edge\Application\msedge.exe`}, "Registro Edge documentado; conexión aún requiere extensión."},
	{"firefox", "Mozilla Firefox", "firefox", "firefox.exe", `Software\Mozilla\NativeMessagingHosts`, []string{`Mozilla Firefox\firefox.exe`}, "Requiere build Firefox y su ID de extensión."},
	{"brave", "Brave", "chromium", "brave.exe", `Software\Google\Chrome\NativeMessagingHosts`, []string{`BraveSoftware\Brave-Browser\Application\brave.exe`}, "Usa registro Chromium compartido; compatibilidad pendiente de handshake real."},
	{"opera", "Opera", "chromium", "opera.exe", `Software\Google\Chrome\NativeMessagingHosts`, []string{`Programs\Opera\opera.exe`, `Programs\Opera\launcher.exe`, `Opera\opera.exe`, `Opera\launcher.exe`}, "Registro Chromium compartido; validar en la versión instalada."},
	{"opera-gx", "Opera GX", "chromium", "opera.exe", `Software\Google\Chrome\NativeMessagingHosts`, []string{`Programs\Opera GX\opera.exe`, `Programs\Opera GX\launcher.exe`, `Opera GX\opera.exe`, `Opera GX\launcher.exe`}, "Adaptador separado de Opera; registro Chromium compartido y sin prueba de compatibilidad."},
	{"vivaldi", "Vivaldi", "chromium", "vivaldi.exe", `Software\Google\Chrome\NativeMessagingHosts`, []string{`Vivaldi\Application\vivaldi.exe`}, "Registro Chromium compartido; validar en la versión instalada."},
	{"chromium", "Chromium", "chromium", "chrome.exe", `Software\Chromium\NativeMessagingHosts`, []string{`Chromium\Application\chrome.exe`}, "Builds de Chromium pueden variar; no se detectan perfiles."},
	{"other-chromium", "Otro basado en Chromium", "chromium", "", `Software\Google\Chrome\NativeMessagingHosts`, nil, "Selección manual por familia; disponibilidad del API y registro dependen del fabricante. Sin prueba de compatibilidad."},
	{"other-firefox", "Otro basado en Firefox", "firefox", "", `Software\Mozilla\NativeMessagingHosts`, nil, "Selección manual por familia; ID y API dependen del fabricante. Sin prueba de compatibilidad."},
	{"safari", "Safari", "unsupported", "", "", nil, "Safari no está soportado por este puente para Windows. No se afirma que esté instalado."},
}

type Browser struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Family            string     `json:"family"`
	Executable        string     `json:"executable"`
	Detected          bool       `json:"detected"`
	Manual            bool       `json:"manual"`
	HostRegistered    bool       `json:"hostRegistered"`
	ExtensionState    string     `json:"extensionState"`
	LastHeartbeat     *time.Time `json:"lastHeartbeat,omitempty"`
	ExtensionID       string     `json:"extensionId,omitempty"`
	RegistrationScope string     `json:"registrationScope"`
	Compatibility     string     `json:"compatibility"`
	Note              string     `json:"note"`
}
type RegisterRequest struct {
	BrowserID   string `json:"browserId"`
	ExtensionID string `json:"extensionId"`
}
type ManualRequest struct {
	BrowserID  string `json:"browserId"`
	Executable string `json:"executable"`
}
type HeartbeatRequest struct {
	BrowserID   string `json:"browserId"`
	ExtensionID string `json:"extensionId"`
	Version     string `json:"version"`
}
type Registration struct {
	BrowserID   string `json:"browserId"`
	ExtensionID string `json:"extensionId"`
	Manifest    string `json:"manifest"`
	RegistryKey string `json:"registryKey"`
}
type Config struct {
	Version       int                     `json:"version"`
	Registrations map[string]Registration `json:"registrations"`
	Manual        map[string]string       `json:"manual"`
	Heartbeats    map[string]time.Time    `json:"heartbeats"`
}
type registryBackend interface {
	ReadDefault(string) (string, error)
	WriteDefault(string, string) error
	DeleteDefault(string) error
}
type Service struct {
	mu               sync.Mutex
	dataDir, hostExe string
	reg              registryBackend
	now              func() time.Time
	loadConfig       func() ([]byte, error)
	saveConfig       func([]byte) error
}

func NewService(dataDir, hostExe string) (*Service, error) {
	if !filepath.IsAbs(dataDir) || !filepath.IsAbs(hostExe) {
		return nil, errors.New("browser service needs absolute paths")
	}
	return &Service{dataDir: dataDir, hostExe: hostExe, reg: systemRegistry{}, now: time.Now}, nil
}
func ConfigPath(dataDir string) string { return filepath.Join(dataDir, "browser-connections.json") }

// SetPersistence makes the desktop database authoritative. The JSON file is a
// derived, origin-only configuration for the separate native host process.
// An empty/missing database entry can migrate the previous JSON configuration.
func (s *Service) SetPersistence(load func() ([]byte, error), save func([]byte) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadConfig = load
	s.saveConfig = save
	c, e := s.load()
	if e != nil {
		return e
	}
	return s.save(c)
}
func (s *Service) save(c Config) error {
	if s.saveConfig != nil {
		b, e := json.Marshal(c)
		if e != nil {
			return e
		}
		if e = s.saveConfig(b); e != nil {
			return e
		}
	}
	return atomicJSON(ConfigPath(s.dataDir), c)
}
func (s *Service) load() (Config, error) {
	c := Config{Version: 1, Registrations: map[string]Registration{}, Manual: map[string]string{}, Heartbeats: map[string]time.Time{}}
	var b []byte
	var e error
	if s.loadConfig != nil {
		b, e = s.loadConfig()
	}
	if s.loadConfig == nil || errors.Is(e, os.ErrNotExist) || (e == nil && len(b) == 0) {
		b, e = os.ReadFile(ConfigPath(s.dataDir))
	}
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	if len(b) > 1024*1024 {
		return c, errors.New("browser configuration exceeds limit")
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, e
	}
	if c.Version != 1 {
		return c, errors.New("unsupported browser configuration")
	}
	if c.Registrations == nil {
		c.Registrations = map[string]Registration{}
	}
	if c.Manual == nil {
		c.Manual = map[string]string{}
	}
	if c.Heartbeats == nil {
		c.Heartbeats = map[string]time.Time{}
	}
	for id, r := range c.Registrations {
		a, e := findAdapter(id)
		if e != nil || r.BrowserID != id || !validExtension(a, r.ExtensionID) || r.RegistryKey != `HKCU\`+a.RegistryRoot+`\`+HostName || !strings.EqualFold(filepath.Clean(r.Manifest), filepath.Clean(s.manifestPath(a.RegistryRoot))) {
			return c, errors.New("invalid browser registration configuration")
		}
	}
	return c, nil
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".flux-")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if e = f.Chmod(0600); e != nil {
		f.Close()
		return e
	}
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func findAdapter(id string) (Adapter, error) {
	for _, a := range adapters {
		if a.ID == id {
			return a, nil
		}
	}
	return Adapter{}, fmt.Errorf("unknown browser %q", id)
}
func isFile(p string) bool { i, e := os.Stat(p); return e == nil && !i.IsDir() }
func (s *Service) detect(a Adapter, c Config) (string, bool) {
	if a.Family == "unsupported" {
		return "", false
	}
	if p := c.Manual[a.ID]; p != "" && isFile(p) {
		return p, true
	}
	bases := []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")}
	for _, b := range bases {
		if b == "" {
			continue
		}
		for _, p := range a.Paths {
			candidate := filepath.Join(b, filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
			if isFile(candidate) {
				return candidate, false
			}
		}
	}
	if a.Exe != "" && a.ID != "chromium" {
		for _, hive := range []string{"HKCU", "HKLM"} {
			key := hive + `\Software\Microsoft\Windows\CurrentVersion\App Paths\` + a.Exe
			if p, e := s.reg.ReadDefault(key); e == nil {
				p = strings.Trim(p, `"`)
				if a.ID == "opera" && strings.Contains(strings.ToLower(p), "opera gx") {
					continue
				}
				if a.ID == "opera-gx" && !strings.Contains(strings.ToLower(p), "opera gx") {
					continue
				}
				if filepath.IsAbs(p) && isFile(p) {
					return p, false
				}
			}
		}
	}
	return "", false
}
func (s *Service) list(c Config) ([]Browser, error) {
	out := make([]Browser, 0, len(adapters))
	now := s.now()
	for _, a := range adapters {
		p, m := s.detect(a, c)
		b := Browser{ID: a.ID, Name: a.Name, Family: a.Family, Executable: p, Detected: p != "", Manual: m, ExtensionState: "not_configured", RegistrationScope: "HKCU", Compatibility: "unverified", Note: a.Note}
		if a.Family == "unsupported" {
			b.ExtensionState = "unsupported"
			b.Compatibility = "unsupported"
			b.RegistrationScope = "none"
		}
		if r, ok := c.Registrations[a.ID]; ok {
			b.ExtensionID = r.ExtensionID
			value, e := s.reg.ReadDefault(r.RegistryKey)
			b.HostRegistered = e == nil && strings.EqualFold(filepath.Clean(value), filepath.Clean(r.Manifest)) && isFile(r.Manifest) && isFile(s.hostExe)
			b.ExtensionState = "pending"
			if !b.HostRegistered {
				b.ExtensionState = "host_missing"
			}
			if t, ok := c.Heartbeats[a.ID]; ok {
				tt := t
				b.LastHeartbeat = &tt
				if b.HostRegistered && now.Sub(t) >= 0 && now.Sub(t) <= HeartbeatTTL {
					b.ExtensionState = "connected"
					b.Compatibility = "connected"
				}
			}
		}
		out = append(out, b)
	}
	return out, nil
}
func (s *Service) List() ([]Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.load()
	if e != nil {
		return nil, e
	}
	return s.list(c)
}
func (s *Service) Scan() ([]Browser, error) { return s.List() }

var chromiumID = regexp.MustCompile(`^[a-p]{32}$`)

func validExtension(a Adapter, id string) bool {
	if a.Family == "unsupported" {
		return false
	}
	if a.Family == "chromium" {
		return chromiumID.MatchString(id)
	}
	return len(id) > 2 && len(id) <= 128 && !strings.ContainsAny(id, "/\\\x00\r\n\t ")
}
func (s *Service) manifestPath(root string) string {
	name := "chromium"
	if strings.Contains(root, "Microsoft") {
		name = "edge"
	}
	if strings.Contains(root, "Mozilla") {
		name = "firefox"
	}
	if strings.Contains(root, `Software\Chromium`) {
		name = "chromium-open"
	}
	return filepath.Join(s.dataDir, "native-hosts", name+".json")
}
func (s *Service) writeManifest(a Adapter, c Config) error {
	origins := []string{}
	ids := []string{}
	for _, r := range c.Registrations {
		other, e := findAdapter(r.BrowserID)
		if e == nil && other.RegistryRoot == a.RegistryRoot {
			if a.Family == "firefox" {
				ids = append(ids, r.ExtensionID)
			} else {
				origins = append(origins, "chrome-extension://"+r.ExtensionID+"/")
			}
		}
	}
	sort.Strings(origins)
	sort.Strings(ids)
	v := map[string]any{"name": HostName, "description": "BrokenDownloader browser bridge", "path": s.hostExe, "type": "stdio"}
	if a.Family == "firefox" {
		v["allowed_extensions"] = ids
	} else {
		v["allowed_origins"] = origins
	}
	return atomicJSON(s.manifestPath(a.RegistryRoot), v)
}
func (s *Service) Register(req RegisterRequest) ([]Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, e := findAdapter(req.BrowserID)
	if e != nil {
		return nil, e
	}
	if !validExtension(a, req.ExtensionID) {
		return nil, errors.New("invalid extension ID for browser family")
	}
	if !isFile(s.hostExe) {
		return nil, errors.New("nativehost executable is not built or installed")
	}
	c, e := s.load()
	if e != nil {
		return nil, e
	}
	key := `HKCU\` + a.RegistryRoot + `\` + HostName
	manifest := s.manifestPath(a.RegistryRoot)
	if value, e := s.reg.ReadDefault(key); e == nil && value != "" && !strings.EqualFold(filepath.Clean(value), filepath.Clean(manifest)) {
		return nil, errors.New("native host registry entry belongs to another installation")
	}
	c.Registrations[a.ID] = Registration{a.ID, req.ExtensionID, manifest, key}
	delete(c.Heartbeats, a.ID)
	if e = s.writeManifest(a, c); e != nil {
		return nil, e
	}
	if e = s.reg.WriteDefault(key, manifest); e != nil {
		return nil, e
	}
	if e = s.save(c); e != nil {
		return nil, e
	}
	return s.list(c)
}
func (s *Service) Disconnect(id string) ([]Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, e := findAdapter(id)
	if e != nil {
		return nil, e
	}
	c, e := s.load()
	if e != nil {
		return nil, e
	}
	r, ok := c.Registrations[id]
	if !ok {
		return s.list(c)
	}
	delete(c.Registrations, id)
	delete(c.Heartbeats, id)
	shared := false
	for _, other := range c.Registrations {
		if other.RegistryKey == r.RegistryKey {
			shared = true
		}
	}
	if shared {
		if e = s.writeManifest(a, c); e != nil {
			return nil, e
		}
	} else {
		value, re := s.reg.ReadDefault(r.RegistryKey)
		if re == nil && !strings.EqualFold(filepath.Clean(value), filepath.Clean(r.Manifest)) {
			return nil, errors.New("registry entry changed; refusing to remove another installation")
		}
		if re == nil {
			if e = s.reg.DeleteDefault(r.RegistryKey); e != nil {
				return nil, e
			}
		}
	}
	if e = s.save(c); e != nil {
		return nil, e
	}
	return s.list(c)
}

// RemoveOwnedHosts checks every supported registry location, including ones
// left by an interrupted installation. Foreign registrations are preserved.
func (s *Service) RemoveOwnedHosts() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, a := range adapters {
		if a.RegistryRoot == "" || seen[a.RegistryRoot] {
			continue
		}
		seen[a.RegistryRoot] = true
		key := `HKCU\` + a.RegistryRoot + `\` + HostName
		value, err := s.reg.ReadDefault(key)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if strings.EqualFold(filepath.Clean(value), s.manifestPath(a.RegistryRoot)) {
			if err = s.reg.DeleteDefault(key); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Service) AddManual(req ManualRequest) ([]Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, e := findAdapter(req.BrowserID)
	if e != nil {
		return nil, e
	}
	p, e := filepath.Abs(req.Executable)
	validName := a.Exe == "" && a.Family != "unsupported" && strings.EqualFold(filepath.Ext(p), ".exe") || strings.EqualFold(filepath.Base(p), a.Exe) || ((a.ID == "opera" || a.ID == "opera-gx") && strings.EqualFold(filepath.Base(p), "launcher.exe"))
	if e != nil || a.Family == "unsupported" || !filepath.IsAbs(req.Executable) || !validName || !isFile(p) {
		return nil, errors.New("select an existing absolute browser executable matching its family")
	}
	c, e := s.load()
	if e != nil {
		return nil, e
	}
	c.Manual[a.ID] = p
	if e = s.save(c); e != nil {
		return nil, e
	}
	return s.list(c)
}
func (s *Service) Heartbeat(req HeartbeatRequest) ([]Browser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.load()
	if e != nil {
		return nil, e
	}
	r, ok := c.Registrations[req.BrowserID]
	if !ok || r.ExtensionID != req.ExtensionID {
		return nil, errors.New("extension is not registered for this browser")
	}
	c.Heartbeats[req.BrowserID] = s.now().UTC()
	if e = s.save(c); e != nil {
		return nil, e
	}
	return s.list(c)
}

// Authenticate validates the browser-supplied launch argument against explicit
// registrations. Firefox supplies manifest-path + add-on ID; Chromium supplies
// chrome-extension://ID/. This is a local origin allowlist, not process attestation.
func (s *Service) Authenticate(args []string) (string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.load()
	if e != nil {
		return "", nil, e
	}
	if len(args) == 0 {
		return "", nil, errors.New("browser origin argument missing")
	}
	id := ""
	firefox := false
	if strings.HasPrefix(args[0], "chrome-extension://") {
		id = strings.TrimSuffix(strings.TrimPrefix(args[0], "chrome-extension://"), "/")
		if !chromiumID.MatchString(id) {
			return "", nil, errors.New("invalid Chromium origin")
		}
	} else if len(args) >= 2 {
		manifest, e := filepath.Abs(args[0])
		if e != nil || !strings.EqualFold(manifest, s.manifestPath(`Software\Mozilla\NativeMessagingHosts`)) {
			return "", nil, errors.New("unexpected Firefox manifest")
		}
		id = args[1]
		firefox = true
	} else {
		return "", nil, errors.New("unrecognized caller origin")
	}
	browsers := []string{}
	for _, r := range c.Registrations {
		a, _ := findAdapter(r.BrowserID)
		if r.ExtensionID == id && (a.Family == "firefox") == firefox {
			browsers = append(browsers, r.BrowserID)
		}
	}
	if len(browsers) == 0 {
		return "", nil, errors.New("caller extension is not registered")
	}
	sort.Strings(browsers)
	return id, browsers, nil
}
