//go:build !windows

package platform

import "errors"

func AutoStart(enabled bool, exe string) error {
	if enabled {
		return errors.New("Windows only")
	}
	return nil
}
func OpenFolder(path string) error { return errors.New("Windows only") }
