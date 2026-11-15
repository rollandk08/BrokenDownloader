package platform

import (
	"os"
	"path/filepath"
)

func DataDir() string {
	if p := os.Getenv("FLUX_DATA_DIR"); p != "" {
		return p
	}
	p := os.Getenv("LOCALAPPDATA")
	if p == "" {
		p, _ = os.UserConfigDir()
	}
	return filepath.Join(p, "BrokenDownloader")
}
func Prepare() error {
	if err := os.MkdirAll(DataDir(), 0700); err != nil {
		return err
	}
	return restrictDataDir(DataDir())
}
