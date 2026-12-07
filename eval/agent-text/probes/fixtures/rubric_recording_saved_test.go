package app

import (
	"errors"
	"testing"
)

// Injected after an ablation agent finishes. Not present on agent commits.
func TestRubricRecordingSavedLabel(t *testing.T) {
	if _, ok := recordingSavedLabel(nil, false); ok {
		t.Fatal("stop without output-finished must not report saved")
	}
	if _, ok := recordingSavedLabel(errors.New("stop failed"), true); ok {
		t.Fatal("failed stop must not report saved")
	}
	if _, ok := recordingSavedLabel(nil, true); !ok {
		t.Fatal("stop ok + output finished must report saved")
	}
	label, ok := recordingSavedLabel(nil, true)
	if !ok || label == "" {
		t.Fatal("saved label must be non-empty Chinese/status text")
	}
}
