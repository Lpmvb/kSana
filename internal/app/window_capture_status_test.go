package app

import (
	"errors"
	"strings"
	"testing"
)

func TestWindowCaptureFailureStatus(t *testing.T) {
	got := windowCaptureFailureStatus("Safari", "Private Bank Login", "/Users/me/Pictures/kSana/a.png", errors.New("采集超时"))
	if got == "" || !strings.Contains(got, "Safari") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "Private Bank Login") || strings.Contains(got, "/Users/me/") {
		t.Fatalf("leaked sensitive context: %q", got)
	}
}
