package app

import (
	"errors"
	"testing"
)

func TestPNGSizeStateDiscardsOutdatedWork(t *testing.T) {
	var s pngSizeState
	if s.label() != "PNG …" {
		t.Fatal("new document must show pending size")
	}
	if s.begin(true) {
		t.Fatal("blocked editor started encoding")
	}
	if !s.begin(false) {
		t.Fatal("initial measurement did not start")
	}
	version := s.revision
	if s.begin(false) {
		t.Fatal("started two encoders at once")
	}
	s.invalidate()
	if s.complete(pngSizeResult{revision: version, bytes: 100}) {
		t.Fatal("outdated result was accepted")
	}
	if s.label() != "PNG …" {
		t.Fatal("outdated result became visible")
	}
	if !s.begin(false) {
		t.Fatal("latest document was not queued")
	}
	version = s.revision
	if !s.complete(pngSizeResult{revision: version, bytes: 2048}) || s.label() != "PNG 2.0 KB" {
		t.Fatal("latest result was not displayed")
	}
	if s.begin(false) {
		t.Fatal("unchanged document was reencoded")
	}
	s.invalidate()
	s.begin(false)
	version = s.revision
	s.complete(pngSizeResult{revision: version, err: errors.New("encoding failed")})
	if s.label() != "PNG —" {
		t.Fatal("encoding error did not replace old size")
	}
}
