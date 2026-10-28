package session

import "testing"

func TestCanceledCaptureCannotReplaceNewSession(t *testing.T) {
	var g Gate
	first, ok := g.Begin()
	if !ok {
		t.Fatal("begin failed")
	}
	if _, ok := g.Begin(); ok {
		t.Fatal("accepted overlapping capture")
	}
	g.Cancel()
	second, ok := g.Begin()
	if !ok {
		t.Fatal("new session rejected")
	}
	if g.Accept(first) {
		t.Fatal("stale async screenshot accepted")
	}
	if !g.Accept(second) {
		t.Fatal("current screenshot rejected")
	}
	g.Cancel()
	if g.Accept(second) {
		t.Fatal("canceled screenshot accepted")
	}
}
