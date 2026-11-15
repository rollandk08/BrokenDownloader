//go:build windows

package store

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func defaultDownloadDirectory() string {
	if dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads")
}
