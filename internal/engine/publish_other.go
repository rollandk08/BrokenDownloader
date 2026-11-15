//go:build !windows

package engine

import "os"

func markInternetFile(string) error { return nil }

func publishFile(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		return err
	}
	return os.Remove(source)
}
