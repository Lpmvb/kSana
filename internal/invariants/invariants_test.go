package invariants_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestInfoPlistKeepsScreenshotOnlyPermissions(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "packaging", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "<string>14.0</string>") || !strings.Contains(text, "LSMinimumSystemVersion") {
		t.Fatal("Info.plist must keep LSMinimumSystemVersion 14.0 so screenshots stay available")
	}
	if strings.Contains(text, "NSMicrophoneUsageDescription") {
		t.Fatal("v1 must not declare a microphone usage string")
	}
	if !strings.Contains(text, "NSScreenCaptureUsageDescription") {
		t.Fatal("screen-capture usage string is required")
	}
}

func TestCaptureNativeSourcesStayInCapturePackage(t *testing.T) {
	root := repoRoot(t)
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			base := info.Name()
			if base == ".git" || base == "dist" || base == "artifacts" || base == "eval" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".m", ".h", ".mm":
			rel, _ := filepath.Rel(root, path)
			if !strings.HasPrefix(rel, "internal/capture/") && !strings.HasPrefix(rel, "internal/appearance/") {
				t.Errorf("native capture/UI bridge source outside allowed packages: %s", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRecordingAvailabilityGuarded(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "internal", "capture", "recording_darwin.m"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("@available(macOS 15.0, *)")) {
		t.Fatal("recording entry points must stay behind @available(macOS 15.0, *)")
	}
	if !bytes.Contains(data, []byte("recordingOutputDidFinishRecording:")) {
		t.Fatal("recording stop path must wait on recordingOutputDidFinishRecording:")
	}
}

func TestTestsAvoidWallClockSleep(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	err := filepath.Walk(filepath.Join(root, "internal"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Sleep" {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if ident.Name == "time" {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s: tests must not use time.Sleep; use ui.Tester clock or condition waits", rel)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProductionLogsOmitWindowTitles(t *testing.T) {
	root := repoRoot(t)
	// verify.go is an explicit native probe entry and may print titles for humans.
	allowed := map[string]bool{
		"internal/app/verify.go": true,
	}
	err := filepath.Walk(filepath.Join(root, "internal"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if allowed[filepath.ToSlash(rel)] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, data, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if !isLogCall(call) {
				return true
			}
			for _, arg := range call.Args {
				if referencesWindowTitle(arg) {
					t.Errorf("%s: production logs must not include window titles", rel)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isLogCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok || ident.Name != "log" {
		return false
	}
	switch sel.Sel.Name {
	case "Print", "Printf", "Println":
		return true
	default:
		return false
	}
}

func referencesWindowTitle(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "Title" {
			found = true
			return false
		}
		return true
	})
	return found
}
