package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func fsCleanup(root *os.Root, preserve map[string]bool) error {
	for _, folder := range []string{"partials", "backups"} {
		err := fs.WalkDir(root.FS(), folder, func(path string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			parts := strings.Split(path, "/")
			owned := len(parts) == 2 && parts[0] == "backups" && backupName.MatchString(parts[1])
			if len(parts) == 3 && parts[0] == "partials" && taskID.MatchString(parts[1]) {
				owned = partName.MatchString(parts[2]) || parts[2] == "final.json" || parts[2] == "final.json.new"
			}
			if owned && !preserve[strings.ToLower(filepath.Join(root.Name(), filepath.FromSlash(path)))] {
				return root.Remove(filepath.FromSlash(path))
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
