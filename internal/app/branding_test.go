package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBrandDirectoryPreservesFilesAndExistingDestination(t *testing.T) {
	for _, old := range []string{"ksana", "MyShot"} {
		t.Run(old, func(t *testing.T) {
			parent := t.TempDir()
			legacy := filepath.Join(parent, old)
			if err := os.Mkdir(legacy, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(legacy, "image.png"), []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := migrateBrandDirectory(parent); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(parent, "kSana", "image.png"))
			if err != nil || string(data) != "original" {
				t.Fatalf("original file lost: %q %v", data, err)
			}
		})
	}
	parent := t.TempDir()
	for _, name := range []string{"MyShot", "kSana"} {
		if err := os.Mkdir(filepath.Join(parent, name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(parent, name, "settings.json"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateBrandDirectory(parent); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"MyShot", "kSana"} {
		data, err := os.ReadFile(filepath.Join(parent, name, "settings.json"))
		if err != nil || string(data) != name {
			t.Fatal("existing directories were overwritten or merged")
		}
	}
}
