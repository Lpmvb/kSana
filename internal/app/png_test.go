package app

import (
	"errors"
	"testing"
)

type failingPNGWriter struct{ err error }

func (w failingPNGWriter) Write([]byte) (int, error) { return 0, w.err }

func TestPNGExportPropagatesWriteFailure(t *testing.T) {
	want := errors.New("disk full")
	err := writeDocumentPNG(failingPNGWriter{want}, testShotEditor().doc.Snapshot())
	if !errors.Is(err, want) {
		t.Fatalf("write failure was lost: %v", err)
	}
}
