//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"syscall"
)

func Lock() (func(), error) {
	f, e := os.OpenFile(filepath.Join(DataDir(), "engine.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return func() { f.Close() }, nil
}
