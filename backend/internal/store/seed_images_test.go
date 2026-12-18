package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/Vidal322/activity-library/internal/store"
)

var seedImageName = regexp.MustCompile(`^[0-9a-f]{32}\.webp$`)

func TestCopySeedImagesCreatesDirAndFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "uploads")

	if err := store.CopySeedImages(dir); err != nil {
		t.Fatalf("CopySeedImages: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("copied %d files, want 4", len(entries))
	}
	for _, e := range entries {
		if !seedImageName.MatchString(e.Name()) {
			t.Errorf("copied file %q does not match the served name pattern", e.Name())
		}
		info, err := e.Info()
		if err != nil || info.Size() == 0 {
			t.Errorf("copied file %q is empty or unreadable", e.Name())
		}
	}
}

func TestCopySeedImagesSkipsExistingFiles(t *testing.T) {
	dir := t.TempDir()

	if err := store.CopySeedImages(dir); err != nil {
		t.Fatalf("first copy: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, entries[0].Name())
	if err := os.WriteFile(kept, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := store.CopySeedImages(dir); err != nil {
		t.Fatalf("second copy: %v", err)
	}

	got, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "mine" {
		t.Error("an existing file was overwritten")
	}
}

func TestSeededGamesReferenceCopiedImages(t *testing.T) {
	pool, ctx := usersTest(t)

	if err := store.Seed(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}

	dir := t.TempDir()
	if err := store.CopySeedImages(dir); err != nil {
		t.Fatalf("CopySeedImages: %v", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT image FROM games WHERE image IS NOT NULL
		UNION SELECT content FROM blocks WHERE type = 'image'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	n := 0
	for rows.Next() {
		var url string
		if err := rows.Scan(&url); err != nil {
			t.Fatal(err)
		}
		n++
		if _, err := os.Stat(filepath.Join(dir, filepath.Base(url))); err != nil {
			t.Errorf("seeded image %q has no embedded file: %v", url, err)
		}
	}
	if n != 4 {
		t.Errorf("%d distinct seeded image URLs, want 4", n)
	}
}

func TestSeededGameWithImagesCanBeDeleted(t *testing.T) {
	pool, ctx := usersTest(t)

	if err := store.Seed(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}

	const humanKnot = "60000000-0000-7000-8000-000000000001"

	urls, err := store.DeleteGame(ctx, pool, humanKnot, true)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(urls) == 0 {
		t.Fatal("deleting a seeded game released no images")
	}

	var removed []string
	err = store.ReleaseImages(ctx, pool, urls, func(url string) { removed = append(removed, url) })
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	if len(removed) != len(urls) {
		t.Errorf("removed %d of %d unreferenced images", len(removed), len(urls))
	}
}
