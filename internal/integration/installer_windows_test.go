package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/model"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{93BCE8D7-EDEB-4868-A31B-15F69CE53DAE}_is1`
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

var hostRoots = []string{`Software\Google\Chrome\NativeMessagingHosts`, `Software\Microsoft\Edge\NativeMessagingHosts`, `Software\Mozilla\NativeMessagingHosts`, `Software\Chromium\NativeMessagingHosts`}

func TestInstallerLifecycle(t *testing.T) {
	setup := os.Getenv("BD_SETUP_TEST_BINARY")
	if setup == "" {
		t.Skip("set BD_SETUP_TEST_BINARY to opt into real Windows setup QA")
	}
	setup, err := filepath.Abs(setup)
	if err != nil {
		t.Fatal(err)
	}
	desktop, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err != nil {
		t.Fatal(err)
	}
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		t.Fatal(err)
	}
	links := []string{filepath.Join(desktop, "BrokenDownloader.lnk"), filepath.Join(programs, "BrokenDownloader", "BrokenDownloader.lnk")}
	for _, name := range links {
		assertAbsent(t, name)
	}
	assertRegistryAbsent(t, uninstallKey, "DisplayName")
	assertRegistryAbsent(t, runKey, "BrokenDownloader")
	for _, key := range hostRoots {
		assertRegistryAbsent(t, key+`\`+browser.HostName, "")
	}
	root := t.TempDir()
	app := filepath.Join(root, "app")
	data := filepath.Join(root, "data")
	t.Setenv("FLUX_DATA_DIR", data)
	logs := os.Getenv("BD_SETUP_QA_LOGDIR")
	if logs == "" {
		logs = root
	}
	if err = os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	uninstaller := filepath.Join(app, "unins000.exe")
	t.Cleanup(func() {
		if _, err := os.Stat(uninstaller); err == nil {
			_ = setupCommand(uninstaller, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART")
		}
	})
	install := func(n string, optIn bool) {
		t.Helper()
		tasks := "desktopicon"
		if optIn {
			tasks += ",autostart,browserhosts"
		}
		if err := setupCommand(setup, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/DIR="+app, "/TASKS="+tasks, "/LOG="+filepath.Join(logs, "install-"+n+".log")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"BrokenDownloader.exe", "BrokenDownloader.Engine.exe", "BrokenDownloader.NativeHost.exe", "BrokenDownloader.SetupHelper.exe", "BrokenDownloader.ico", "extensions/chrome-mv3/manifest.json", "extensions/firefox-mv3/manifest.json"} {
			if _, err := os.Stat(filepath.Join(app, name)); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range links {
			if _, err := os.Stat(name); err != nil {
				t.Fatal(err)
			}
		}
		if got := registryValue(t, uninstallKey, "DisplayVersion"); got != "0.3.0" {
			t.Fatalf("unexpected installer version %q", got)
		}
		if optIn {
			if got := registryValue(t, runKey, "BrokenDownloader"); !strings.Contains(got, filepath.Join(app, "BrokenDownloader.exe")) {
				t.Fatalf("startup target %q", got)
			}
		} else {
			assertRegistryAbsent(t, runKey, "BrokenDownloader")
			for _, key := range hostRoots {
				assertRegistryAbsent(t, key+`\`+browser.HostName, "")
			}
			t.Log("Unselected autostart and browser registration left Windows registry unchanged")
		}
	}
	remove := func(n string, purge bool) {
		t.Helper()
		args := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/LOG=" + filepath.Join(logs, "uninstall-"+n+".log")}
		if purge {
			args = append(args, "/PURGEDATA=1")
		}
		if err := setupCommand(uninstaller, args...); err != nil {
			t.Fatal(err)
		}
		waitForRemoval(t, filepath.Join(app, "BrokenDownloader.exe"))
		for _, name := range links {
			assertAbsent(t, name)
		}
		assertRegistryAbsent(t, uninstallKey, "DisplayName")
		assertRegistryAbsent(t, runKey, "BrokenDownloader")
		for _, key := range hostRoots {
			assertRegistryAbsent(t, key+`\`+browser.HostName, "")
		}
	}
	install("keep", true)
	cmd := hiddenCommand(filepath.Join(app, "BrokenDownloader.exe"), "--background")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var raw json.RawMessage
	for ctx.Err() == nil {
		if raw, err = ipc.CallExisting(ctx, "browsers.list", nil); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Installed Wails desktop launched and started the engine")
	var browsers []browser.Browser
	if err = json.Unmarshal(raw, &browsers); err != nil {
		t.Fatal(err)
	}
	var detected []string
	var chromium browser.Browser
	for _, b := range browsers {
		if b.Detected && b.Family != "unsupported" {
			if !b.HostRegistered {
				t.Fatalf("detected browser lacks host: %s", b.Name)
			}
			detected = append(detected, b.Name)
			if b.Family == "chromium" {
				chromium = b
			}
		}
	}
	if len(detected) == 0 {
		t.Fatal("QA host must have at least one supported browser")
	}
	t.Logf("Native Messaging registrations verified: %s", strings.Join(detected, ", "))
	if chromium.ID != "" {
		host := filepath.Join(app, "BrokenDownloader.NativeHost.exe")
		if reply := callNativeHost(t, host, chromium.ExtensionID, []byte(`{"version":1,"id":"setup-qa","operation":"health"}`)); reply.ID != "setup-qa" {
			t.Fatalf("unexpected native reply ID %q", reply.ID)
		}
		t.Log("Installed native host returned framed health response")
	}
	body := []byte("BrokenDownloader installed transfer fixture\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	sha := sha256.Sum256(body)
	downloads := filepath.Join(root, "downloads")
	raw, err = ipc.CallExisting(ctx, "downloads.add", model.AddRequest{URLs: []string{srv.URL + "/retained.bin"}, Directory: downloads, ExpectedSHA256: hex.EncodeToString(sha[:])})
	if err != nil {
		t.Fatal(err)
	}
	var jobs []model.Download
	if json.Unmarshal(raw, &jobs) != nil || len(jobs) != 1 {
		t.Fatalf("unexpected download response %s", raw)
	}
	for {
		raw, err = ipc.CallExisting(ctx, "list", nil)
		if err != nil {
			t.Fatal(err)
		}
		if json.Unmarshal(raw, &jobs) != nil || len(jobs) != 1 {
			t.Fatal("unexpected download list")
		}
		if jobs[0].Status == "completed" {
			break
		}
		if jobs[0].Status == "failed" {
			t.Fatal(jobs[0].Error)
		}
		time.Sleep(50 * time.Millisecond)
	}
	file := filepath.Join(downloads, "retained.bin")
	assertContents(t, file, body)
	if _, err = ipc.CallExisting(ctx, "database.backup", nil); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	cmd.Process = nil
	t.Log("Installed engine downloaded file and verified SHA-256")
	remove("keep", false)
	if _, err = os.Stat(filepath.Join(data, "brokendownloader.sqlite")); err != nil {
		t.Fatal("database not preserved", err)
	}
	assertContents(t, file, body)
	install("purge", false)
	userFile := filepath.Join(data, "user-owned.bin")
	if err = os.WriteFile(userFile, body, 0600); err != nil {
		t.Fatal(err)
	}
	remove("purge", true)
	assertAbsent(t, filepath.Join(data, "brokendownloader.sqlite"))
	backups, err := filepath.Glob(filepath.Join(data, "backups", "*.sqlite"))
	if err != nil || len(backups) != 0 {
		t.Fatal("backup not removed", backups, err)
	}
	assertContents(t, file, body)
	assertContents(t, userFile, body)
	t.Log("Real install/uninstall keep and purge passed; downloaded and unrelated files preserved")
}

func hiddenCommand(exe string, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}
func setupCommand(exe string, args ...string) error {
	if output, err := hiddenCommand(exe, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(exe), err, output)
	}
	return nil
}
func registryValue(t *testing.T, path, name string) string {
	t.Helper()
	key, e := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if e != nil {
		t.Fatal(e)
	}
	defer key.Close()
	v, _, e := key.GetStringValue(name)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func assertRegistryAbsent(t *testing.T, path, name string) {
	t.Helper()
	key, e := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if e == registry.ErrNotExist {
		return
	}
	if e != nil {
		t.Fatal(e)
	}
	defer key.Close()
	if _, _, e = key.GetStringValue(name); e != registry.ErrNotExist {
		t.Fatalf("registry value still present: %s %s (%v)", path, name, e)
	}
}
func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, e := os.Lstat(path); !os.IsNotExist(e) {
		t.Fatalf("path still present: %s (%v)", path, e)
	}
}
func assertContents(t *testing.T, path string, want []byte) {
	t.Helper()
	got, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(got, want) {
		t.Fatalf("contents changed: %s (%v)", path, e)
	}
}
func waitForRemoval(t *testing.T, path string) {
	t.Helper()
	for range 100 {
		if _, e := os.Stat(path); os.IsNotExist(e) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	assertAbsent(t, path)
}
