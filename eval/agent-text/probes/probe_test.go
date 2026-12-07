package probes_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRubricFixturesExist(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"fixtures/rubric_recording_saved_test.go",
		"fixtures/rubric_window_status_test.go",
		"score.sh",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}
