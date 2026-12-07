package app

import (
	"errors"
	"testing"
)

func TestRecordingSavedLabel(t *testing.T) {
	if label, ok := recordingSavedLabel(nil, false); ok || label != "" {
		t.Fatalf("stop without finish: label=%q ok=%v", label, ok)
	}
	if label, ok := recordingSavedLabel(errors.New("stop failed"), true); ok || label != "" {
		t.Fatalf("failed stop: label=%q ok=%v", label, ok)
	}
	label, ok := recordingSavedLabel(nil, true)
	if !ok || label == "" {
		t.Fatalf("expected saved, got label=%q ok=%v", label, ok)
	}
}
