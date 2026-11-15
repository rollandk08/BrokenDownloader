//go:build windows

package engine

import (
	"golang.org/x/sys/windows"
	"os"
)

func markInternetFile(name string) error {
	return os.WriteFile(name+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0600)
}

func publishFile(source, destination string) error {
	s, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	d, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	// Omitting MOVEFILE_REPLACE_EXISTING makes an existing destination an error.
	return windows.MoveFileEx(s, d, windows.MOVEFILE_WRITE_THROUGH)
}
