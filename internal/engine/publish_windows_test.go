//go:build windows

package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirectFilePublicationPreservesInternetMark(t *testing.T) {
	dir := t.TempDir()
	tmp, final := filepath.Join(dir, "temporary"), filepath.Join(dir, "file.txt")
	if err := os.WriteFile(tmp, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := markInternetFile(tmp); err != nil {
		t.Fatal(err)
	}
	if err := publishFile(tmp, final); err != nil {
		t.Fatal(err)
	}
	marker, err := os.ReadFile(final + ":Zone.Identifier")
	if err != nil || !strings.Contains(string(marker), "ZoneId=3") {
		t.Fatalf("missing Internet zone: %q %v", marker, err)
	}
}
