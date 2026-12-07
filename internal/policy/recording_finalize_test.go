package policy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCanPromotePartRequiresFinish(t *testing.T) {
	cases := []struct {
		name   string
		events FinalizeEvents
		want   bool
	}{
		{"neither", FinalizeEvents{}, false},
		{"stop only", FinalizeEvents{StopCompleted: true}, false},
		{"finish only", FinalizeEvents{OutputFinished: true}, false},
		{"both", FinalizeEvents{StopCompleted: true, OutputFinished: true}, true},
	}
	for _, tc := range cases {
		if got := CanPromotePart(tc.events); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestPromoteRecordingWaitsForFinish(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, "clip.part.mp4")
	final := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(temp, []byte("mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PromoteRecording(temp, final, FinalizeEvents{StopCompleted: true}); !errors.Is(err, ErrRecordingIncomplete) {
		t.Fatalf("stop-only promote: %v", err)
	}
	if _, err := os.Stat(temp); err != nil {
		t.Fatal("temp removed before finish")
	}
	if err := PromoteRecording(temp, final, FinalizeEvents{StopCompleted: true, OutputFinished: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(final); err != nil {
		t.Fatal(err)
	}
}
