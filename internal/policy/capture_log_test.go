package policy

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatCaptureFailureOmitsTitleAndPath(t *testing.T) {
	got := FormatCaptureFailure("Safari", errors.New("window_not_found"))
	if !strings.Contains(got, "Safari") || !strings.Contains(got, "window_not_found") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "Settings") || strings.Contains(got, "/Users/") {
		t.Fatalf("leaked sensitive context: %q", got)
	}
}
