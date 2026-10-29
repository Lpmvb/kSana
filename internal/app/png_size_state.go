package app

import "fmt"

type pngSizeResult struct {
	revision uint64
	bytes    int64
	err      error
}

// UI-thread owned. A nil result means no completed measurement.
// Versions prevent an older snapshot from overwriting a newer edit.
type pngSizeState struct {
	revision uint64
	result   *pngSizeResult
	running  bool
}

func (s *pngSizeState) invalidate() { s.revision++ }

func (s *pngSizeState) current() bool {
	return s.result != nil && s.result.revision == s.revision
}

func (s *pngSizeState) begin(blocked bool) bool {
	if blocked || s.running || s.current() {
		return false
	}
	s.running = true
	return true
}

func (s *pngSizeState) complete(result pngSizeResult) bool {
	s.running = false
	if result.revision != s.revision {
		return false
	}
	s.result = &result
	return true
}

func (s *pngSizeState) label() string {
	if !s.current() {
		return "PNG …"
	}
	if s.result.err != nil {
		return "PNG —"
	}
	return formatPNGSize(s.result.bytes)
}

func formatPNGSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("PNG %d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("PNG %.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("PNG %.1f MB", float64(n)/(1024*1024))
}
