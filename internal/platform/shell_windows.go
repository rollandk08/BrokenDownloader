//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func AutoStart(enabled bool, exe string) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if !enabled {
		e = k.DeleteValue("BrokenDownloader")
		if e == registry.ErrNotExist {
			return nil
		}
		return e
	}
	return k.SetStringValue("BrokenDownloader", `"`+filepath.Clean(exe)+`" --background`)
}
func OpenFolder(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("la carpeta de destino no tiene una ruta absoluta")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("la carpeta de destino ya no existe: %s", path)
	}
	if err != nil {
		return fmt.Errorf("no se puede acceder a la carpeta: %w", err)
	}
	if !info.IsDir() {
		return errors.New("la ruta de destino no es una carpeta")
	}
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Shell extensions can require an STA on the calling thread.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == windows.Errno(1) {
		defer windows.CoUninitialize()
	}
	if err := windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("Windows no pudo abrir la carpeta: %w", err)
	}
	return nil
}
