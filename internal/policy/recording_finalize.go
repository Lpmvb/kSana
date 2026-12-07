// Package policy holds small, testable rules that used to live only in
// agent-facing prose. Callers still own session state; these helpers decide
// when a side effect is allowed.
package policy

import (
	"errors"
	"fmt"
	"os"
)

// FinalizeEvents tracks the two native milestones for one recording stop.
// StopCompleted means capture stopped. OutputFinished means
// recordingOutputDidFinishRecording: (or the failure counterpart) fired.
type FinalizeEvents struct {
	StopCompleted  bool
	OutputFinished bool
}

// ErrRecordingIncomplete is returned when a .part.mp4 must not be promoted yet.
var ErrRecordingIncomplete = errors.New("recording output has not finished")

// CanPromotePart reports whether a temporary recording file may be renamed and
// whether the UI may show a saved state.
func CanPromotePart(events FinalizeEvents) bool {
	return events.StopCompleted && events.OutputFinished
}

// PromoteRecording renames tempPath to finalPath only after both stop and
// output-finished have been observed. It never treats stop alone as saved.
func PromoteRecording(tempPath, finalPath string, events FinalizeEvents) error {
	if !CanPromotePart(events) {
		return ErrRecordingIncomplete
	}
	if tempPath == "" || finalPath == "" {
		return fmt.Errorf("recording paths required")
	}
	return os.Rename(tempPath, finalPath)
}
