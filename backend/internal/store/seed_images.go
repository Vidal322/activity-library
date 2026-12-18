package store

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed seedimages/*.webp
var seedImageFiles embed.FS

const (
	seedImageDirPerm  = 0o755
	seedImageFilePerm = 0o644
)

// CopySeedImages writes the pictures referenced by the sample games into dir,
// the directory the API serves uploads from. Files that already exist are left
// alone, so running it repeatedly is harmless.
func CopySeedImages(dir string) error {
	if err := os.MkdirAll(dir, seedImageDirPerm); err != nil {
		return fmt.Errorf("create upload dir: %w", err)
	}

	entries, err := seedImageFiles.ReadDir("seedimages")
	if err != nil {
		return fmt.Errorf("read embedded images: %w", err)
	}

	for _, e := range entries {
		target := filepath.Join(dir, e.Name())

		if _, err := os.Stat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("check %s: %w", e.Name(), err)
		}

		data, err := seedImageFiles.ReadFile("seedimages/" + e.Name())
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", e.Name(), err)
		}

		if err := os.WriteFile(target, data, seedImageFilePerm); err != nil {
			return fmt.Errorf("write %s: %w", e.Name(), err)
		}
	}

	return nil
}
