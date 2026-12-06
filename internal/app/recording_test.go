package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func TestRecordingTargetClampsAndRejectsTinySelections(t *testing.T) {
	display := mygo.Display{ID: 2, Bounds: mygo.Rectangle{Width: 1920, Height: 1080}, ScaleFactor: 2}
	target, ok := recordingTarget(display, editor.Rect{X: 100, Y: 120, W: 800, H: 600})
	if !ok || target.DisplayID != 2 || target.X != 100 || target.Y != 120 || target.Width != 800 || target.Height != 600 {
		t.Fatalf("target=%+v ok=%v", target, ok)
	}
	target, ok = recordingTarget(display, editor.Rect{X: -10, Y: -20, W: -300, H: -200})
	if !ok || target.X != 0 || target.Y != 0 || target.Width != 300 || target.Height != 200 {
		t.Fatalf("negative selection: %+v ok=%v", target, ok)
	}
	if _, ok = recordingTarget(display, editor.Rect{X: 1918, Y: 100, W: 100, H: 100}); ok {
		t.Fatal("tiny clamped selection accepted")
	}
	if _, ok = recordingTarget(display, editor.Rect{X: 100, Y: 100, W: 7, H: 100}); ok {
		t.Fatal("too-narrow selection accepted")
	}
	if got := evenPixel(1920, 2); got != 3840 {
		t.Fatalf("evenPixel=%d", got)
	}
	if got := evenPixel(801, 2); got != 1602 {
		t.Fatalf("evenPixel odd=%d", got)
	}
}

func TestHUDCaptureRectIsOnlyThePanel(t *testing.T) {
	display := mygo.Display{Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}}
	left, top, width, height, ok := hudCaptureRect(display, 1920-recordingHUDWidth-16, 12)
	if !ok || left != 1624 || top != 12 || width != recordingHUDWidth || height != recordingHUDHeight {
		t.Fatalf("panel rect: %v %v %v %v %v", left, top, width, height, ok)
	}
	display.Bounds.X, display.Bounds.Y = 1920, 100
	left, top, width, height, ok = hudCaptureRect(display, 1920-10, 100-20)
	if !ok || left != 0 || top != 0 || width != recordingHUDWidth-10 || height != recordingHUDHeight-20 {
		t.Fatalf("clamped rect: %v %v %v %v %v", left, top, width, height, ok)
	}
	display.Bounds.Width = 0
	if _, _, _, _, ok = hudCaptureRect(display, 0, 0); ok {
		t.Fatal("empty display captured")
	}
}

func TestRecordingPathsAreUniqueAndCreateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "kSana")
	now := time.Date(2026, 11, 13, 9, 41, 2, 123456789, time.Local)
	final, temp, err := recordingPaths(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(final, "kSana-20261113-094102.123456789.mp4") {
		t.Fatalf("final=%q", final)
	}
	if !strings.Contains(filepath.Base(temp), ".part.mp4") {
		t.Fatalf("temp=%q", temp)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("directory not created: %v", err)
	}
	if _, _, err = recordingPaths(" ", now); err == nil {
		t.Fatal("empty directory accepted")
	}
}

func TestFormatElapsed(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{{0, "00:00"}, {12 * time.Second, "00:12"}, {61 * time.Second, "01:01"}, {3600 * time.Second, "60:00"}, {-time.Second, "00:00"}} {
		if got := formatElapsed(tc.d); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.d, got, tc.want)
		}
	}
}

func TestRecordingHUDStatesAndClock(t *testing.T) {
	h := &recordingHUD{phase: recorderRecording}
	stops := 0
	h.onStop = func() { stops++ }
	tt := ui.NewTester(h.view, recordingHUDWidth, recordingHUDHeight)
	h.started = tt.Now().Add(-12 * time.Second)
	tt.Frame()
	if _, ok := tt.Find("00:12"); !ok {
		t.Fatal("elapsed time not shown")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("00:13"); !ok {
		t.Fatal("recording HUD did not tick")
	}
	if err := tt.Click("停止"); err != nil {
		t.Fatal(err)
	}
	if stops != 1 {
		t.Fatalf("stop clicks=%d", stops)
	}
	if dir := artifactDir(); dir != "" {
		saveTestImage(t, dir, "recording-hud.png", tt.Image())
	}

	h.phase = recorderCounting
	h.countdownEnd = tt.Now().Add(3 * time.Second)
	tt.Frame()
	if _, ok := tt.Find("3"); !ok {
		t.Fatal("countdown 3 not shown")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if stops != 2 {
		t.Fatalf("cancel clicks=%d", stops)
	}
	if dir := artifactDir(); dir != "" {
		saveTestImage(t, dir, "recording-hud-countdown.png", tt.Image())
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("2"); !ok {
		t.Fatal("countdown did not advance")
	}

	h.phase = recorderSaving
	tt.Frame()
	if _, ok := tt.Find("正在保存…"); !ok {
		t.Fatal("saving state not shown")
	}
	if tt.FramePending() {
		t.Fatal("saving HUD keeps ticking")
	}
	if dir := artifactDir(); dir != "" {
		saveTestImage(t, dir, "recording-hud-saving.png", tt.Image())
	}
	h.phase = recorderFailed
	h.message = "磁盘空间不足"
	tt.Frame()
	if _, ok := tt.Find("关闭"); !ok {
		t.Fatal("failed state has no close action")
	}
	if tt.FramePending() {
		t.Fatal("failed HUD keeps ticking")
	}
	if dir := artifactDir(); dir != "" {
		saveTestImage(t, dir, "recording-hud-failed.png", tt.Image())
	}
}

func TestRegionRecordingOverlayReusesSelectionWithoutToolbar(t *testing.T) {
	o := testOverlay()
	o.recording = true
	o.onEdit = nil
	var got editor.Rect
	records := 0
	o.onRecord = func(r editor.Rect) { records++; got = r }
	tt := ui.NewTester(o.view, 800, 600)
	if title, detail := o.hintText(); title != "拖动选择录制区域" || !strings.Contains(detail, "只录制选区内画面") {
		t.Fatalf("hint=%q %q", title, detail)
	}
	if _, ok := tt.Find("矩形"); ok {
		t.Fatal("annotation toolbar leaked into recording selection")
	}
	drag(tt, 100, 150, 600, 400)
	if records != 1 || got != (editor.Rect{X: 100, Y: 150, W: 500, H: 250}) {
		t.Fatalf("recording selection=%+v calls=%d", got, records)
	}
	tt.Frame()
	if dir := artifactDir(); dir != "" {
		saveTestImage(t, dir, "recording-selection.png", tt.Image())
	}
}

func TestRegionRecordingFullScreenActionAndEscape(t *testing.T) {
	o := testOverlay()
	o.recording = true
	o.onEdit = nil
	var got editor.Rect
	o.onRecord = func(r editor.Rect) { got = r }
	canceled := false
	o.onCancel = func() { canceled = true }
	tt := ui.NewTester(o.view, 800, 600)
	if err := tt.Click("录制全屏"); err != nil {
		t.Fatal(err)
	}
	if got != (editor.Rect{X: 0, Y: 0, W: 800, H: 600}) {
		t.Fatalf("full recording selection=%+v", got)
	}
	tt.Key(0, ui.KeyEscape)
	if !canceled {
		t.Fatal("escape did not cancel recording selection")
	}
}

func TestSettingsRecordAudioCheckboxUpdatesDraft(t *testing.T) {
	cfg := settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: "/Users/test/Pictures/kSana"}
	a := &App{config: cfg, shortcut: cfg.Shortcut, directory: cfg.Directory}
	tt := ui.NewTester(a.panelView, 520, 488)
	if err := tt.Click("录制系统声音"); err != nil {
		t.Fatal(err)
	}
	if !a.recordAudio || !a.settingsDirty() {
		t.Fatalf("checkbox did not update draft: audio=%t dirty=%t", a.recordAudio, a.settingsDirty())
	}
}

func TestSettingsRecordAudioIsPersistedAndDirty(t *testing.T) {
	data, err := json.Marshal(settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: "/tmp", RecordAudio: true})
	if err != nil {
		t.Fatal(err)
	}
	var got settings
	if err = json.Unmarshal(data, &got); err != nil || !got.RecordAudio {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	var old settings
	if err = json.Unmarshal([]byte(`{"shortcut":"CmdOrCtrl+Shift+2","directory":"/tmp"}`), &old); err != nil || old.RecordAudio {
		t.Fatalf("old settings: %+v %v", old, err)
	}
	a := &App{config: settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: "/tmp"}, shortcut: "CmdOrCtrl+Shift+2", directory: "/tmp", recordAudio: true}
	if !a.settingsDirty() {
		t.Fatal("audio change not dirty")
	}
}

func TestRecordingOutputPathOverridesDirectory(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "clip.mp4")
	a := &App{opts: Options{RecordOutput: output}}
	final, temp, err := a.recordingOutputPaths(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if final != output || temp != filepath.Join(dir, "clip.part.mp4") {
		t.Fatalf("final=%q temp=%q", final, temp)
	}
}

func TestStopWhileStartingRequestsStop(t *testing.T) {
	session := &recordingSession{phase: recorderStarting, hud: &recordingHUD{phase: recorderStarting}}
	a := &App{recording: session}
	a.saveRecording(session, false)
	if !session.stopRequested || session.phase != recorderStarting {
		t.Fatalf("stopRequested=%t phase=%s", session.stopRequested, session.phase)
	}
}

func TestStopCountdownRecordingDismissesWithoutFile(t *testing.T) {
	a := &App{recording: &recordingSession{phase: recorderCounting, hud: &recordingHUD{phase: recorderCounting}}}
	a.stopRecording()
	if a.recording != nil {
		t.Fatal("countdown recording not dismissed")
	}
	if !strings.Contains(a.status, "已取消") {
		t.Fatalf("status=%q", a.status)
	}
}

func artifactDir() string { return os.Getenv("KSANA_ARTIFACTS") }
