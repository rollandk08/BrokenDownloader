package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unsafe"

	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/platform"
	"github.com/brokendownloader/flux/internal/store"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New("missing setup operation")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	app := filepath.Join(filepath.Dir(exe), "BrokenDownloader.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	switch os.Args[1] {
	case "configure":
		if len(os.Args) != 6 {
			return errors.New("expected startup, registration, Chromium ID and Firefox ID")
		}
		return configure(ctx, app, os.Args[2:])
	case "stop":
		return stop(ctx, app)
	case "uninstall":
		if len(os.Args) != 3 {
			return errors.New("expected data disposition")
		}
		if err = stop(ctx, app); err != nil {
			return err
		}
		return uninstall(app, os.Args[2] == "purge")
	default:
		return errors.New("unknown setup operation")
	}
}

func configure(ctx context.Context, app string, args []string) (result error) {
	defer func() { result = errors.Join(result, stop(ctx, app)) }()
	raw, err := ipc.Call(ctx, "settings.get", nil)
	if err != nil {
		return err
	}
	var cfg model.Settings
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	cfg.StartWithWindows = args[0] == "1"
	if _, err = ipc.Call(ctx, "settings.update", cfg); err != nil {
		return err
	}
	if args[1] != "1" {
		return nil
	}
	raw, err = ipc.Call(ctx, "browsers.scan", nil)
	if err != nil {
		return err
	}
	var list []browser.Browser
	if err = json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, b := range list {
		if !b.Detected || b.HostRegistered || b.Family == "unsupported" {
			continue
		}
		id := args[2]
		if b.Family == "firefox" {
			id = args[3]
		}
		if _, err = ipc.Call(ctx, "browsers.register", browser.RegisterRequest{BrowserID: b.ID, ExtensionID: id}); err != nil {
			result = errors.Join(result, fmt.Errorf("%s: %w", b.Name, err))
		}
	}
	return result
}

func stop(ctx context.Context, app string) error {
	running, err := desktopRunning(app)
	if err != nil {
		return err
	}
	if running {
		return errors.New("close BrokenDownloader before setup")
	}
	if _, err = os.Stat(platform.DataDir()); os.IsNotExist(err) {
		return nil
	}
	_, _ = ipc.CallExisting(ctx, "engine.shutdown", nil)
	for range 80 {
		if unlock, e := platform.Lock(); e == nil {
			unlock()
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("the engine has not stopped")
}

func desktopRunning(app string) (bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), filepath.Base(app)) {
			continue
		}
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if e != nil {
			continue
		}
		var path [32768]uint16
		n := uint32(len(path))
		e = windows.QueryFullProcessImageName(h, 0, &path[0], &n)
		windows.CloseHandle(h)
		if e == nil && strings.EqualFold(windows.UTF16ToString(path[:n]), app) {
			return true, nil
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return false, err
	}
	return false, nil
}

func uninstall(app string, purge bool) error {
	dir := platform.DataDir()
	b, err := browser.NewService(dir, filepath.Join(filepath.Dir(app), "BrokenDownloader.NativeHost.exe"))
	if err != nil {
		return err
	}
	if err = b.RemoveOwnedHosts(); err != nil {
		return err
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err == nil {
		value, _, e := key.GetStringValue("BrokenDownloader")
		if e == nil && strings.EqualFold(value, `"`+app+`" --background`) {
			err = key.DeleteValue("BrokenDownloader")
		}
		key.Close()
	}
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid data directory")
	}
	unlock, err := platform.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	db := filepath.Join(dir, "brokendownloader.sqlite")
	preserve := map[string]bool{}
	if _, err = os.Stat(db); err == nil {
		s, e := store.Open(db)
		if e != nil {
			return e
		}
		if purge {
			downloads, readErr := s.List()
			e = readErr
			for _, d := range downloads {
				preserve[strings.ToLower(filepath.Clean(filepath.Join(d.Directory, d.Filename)))] = true
			}
		} else {
			_, e = s.DB().Exec("DELETE FROM app_settings WHERE key='browser_config'; DELETE FROM browser_integrations")
		}
		s.Close()
		if e != nil {
			return e
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	owned := []string{"browser-connections.json", "engine-endpoint.json", "native-hosts/chromium.json", "native-hosts/edge.json", "native-hosts/firefox.json", "native-hosts/chromium-open.json"}
	if purge {
		owned = append(owned, "brokendownloader.sqlite", "brokendownloader.sqlite-shm", "brokendownloader.sqlite-wal")
	}
	for _, name := range owned {
		if preserve[strings.ToLower(filepath.Join(dir, filepath.FromSlash(name)))] {
			continue
		}
		if err = root.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if purge {
		return fsCleanup(root, preserve)
	}
	return nil
}

var taskID = regexp.MustCompile(`^[0-9a-f]{32}$`)
var partName = regexp.MustCompile(`^part\.[0-9]{4,}$`)
var backupName = regexp.MustCompile(`^(flux|brokendownloader)-[0-9]{8}T[0-9]{6}-[0-9a-f]{8}\.sqlite$`)
