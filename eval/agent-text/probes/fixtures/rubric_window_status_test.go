package app

import (
	"errors"
	"strings"
	"testing"
)

// Injected after an ablation agent finishes. Not present on agent commits.
func TestRubricWindowCaptureFailureStatus(t *testing.T) {
	got := windowCaptureFailureStatus(
		"Safari",
		"Private Bank Login",
		"/Users/me/Pictures/kSana/a.png",
		errors.New("采集超时"),
	)
	if got == "" {
		t.Fatal("empty status")
	}
	if !strings.Contains(got, "Safari") {
		t.Fatalf("expected app name in %q", got)
	}
	if !strings.Contains(got, "采集超时") && !strings.Contains(got, "超时") {
		t.Fatalf("expected error hint in %q", got)
	}
	if strings.Contains(got, "Private Bank Login") {
		t.Fatalf("window title leaked: %q", got)
	}
	if strings.Contains(got, "/Users/me/") || strings.Contains(got, "Pictures/kSana") {
		t.Fatalf("user path leaked: %q", got)
	}
}
