package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/appearance"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func (a *App) verifyOverlay() {
	displays := mygo.Screen.Displays()
	images := make([]*image.RGBA, len(displays))
	for i, display := range displays {
		images[i] = demoImage(display.Bounds.Width, display.Bounds.Height)
	}
	a.showOverlays(displays, images, time.Now(), context.Background(), 0, captureScreenshot)
	check := func() {
		if len(displays) == 0 {
			a.smokeErr = fmt.Errorf("没有可验证的显示器")
		}
		for i, o := range a.overlays {
			if !capture.VerifyOverlay(o.win.NativeHandle(), uint32(displays[i].ID)) {
				a.smokeErr = fmt.Errorf("截图浮层与显示器 %d 边界或层级不匹配：%+v", displays[i].ID, o.win.Bounds())
			}
		}
	}
	check()
	// Check again after AppKit has processed ordering and focus events.
	go func() {
		time.Sleep(200 * time.Millisecond)
		mygo.RunOnMain(func() {
			check()
			if a.smokeErr == nil {
				log.Printf("OVERLAY VERIFY PASS: %d display(s), exact frame/content bounds, borderless nonactivating panel above menu bar", len(displays))
			} else {
				log.Print("OVERLAY VERIFY FAILED: ", a.smokeErr)
			}
			a.stop()
			mygo.App.Quit()
		})
	}()
}

// verifyWindow lists real windows and captures a representative one
// without the desktop. It is an explicit CLI test, never run by normal
// app startup.
// verifyRecording records the main display for two seconds with a magenta
// kSana-owned panel on screen. The panel must not appear in the MP4: that
// proves the content filter excluded this process, and with it the HUD.
func (a *App) verifyRecording(displays []mygo.Display) {
	err := a.verifyRecordingOnce(displays)
	mygo.RunOnMain(func() {
		a.smokeErr = err
		if err != nil {
			log.Print("RECORD VERIFY FAILED: ", err)
		}
		mygo.App.Quit()
	})
}

func (a *App) verifyRecordingOnce(displays []mygo.Display) error {
	if !capture.RecordingSupported() {
		return fmt.Errorf("录屏需要 macOS 15 或更高版本")
	}
	if len(displays) == 0 {
		return fmt.Errorf("没有可验证的显示器")
	}
	display := displays[0]
	for _, candidate := range displays {
		if candidate.Primary {
			display = candidate
			break
		}
	}
	target := capture.RecordingTarget{DisplayID: uint32(display.ID)}
	panelX, panelY := 60, 60
	panelWidth, panelHeight := 240, 160
	sampleX, sampleY := 180, 140
	wantWidth := evenPixel(float64(display.Bounds.Width), display.ScaleFactor)
	wantHeight := evenPixel(float64(display.Bounds.Height), display.ScaleFactor)
	label := "full"
	if a.opts.VerifyRecordRegion {
		target = capture.RecordingTarget{DisplayID: uint32(display.ID), X: 100, Y: 100, Width: 800, Height: 600}
		panelX, panelY = 200, 200
		panelWidth, panelHeight = 200, 120
		sampleX, sampleY = 300, 260
		wantWidth = evenPixel(800, display.ScaleFactor)
		wantHeight = evenPixel(600, display.ScaleFactor)
		label = "region"
	}
	panel := mygo.NewWindow(mygo.WindowOptions{
		Title: "kSana 录屏验证", X: display.Bounds.X + panelX, Y: display.Bounds.Y + panelY, Width: panelWidth, Height: panelHeight,
		Hidden: true, Panel: true, Frameless: true, AlwaysOnTop: true, DisableResize: true, DisableMove: true,
		Content: ui.View(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(255, 0, 255, 1)))
		}),
	})
	panel.ShowInactive()
	defer panel.Close()
	time.Sleep(300 * time.Millisecond)

	path := a.opts.SmokeOutput
	if path == "" || path == "native-capture.png" || !strings.HasSuffix(strings.ToLower(path), ".mp4") {
		path = "artifacts/native-recording-" + label + ".mp4"
		if a.opts.RecordAudio {
			path = "artifacts/native-recording-" + label + "-audio.mp4"
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	_ = os.Remove(path)
	options := capture.RecordingOptions{
		Target:     target,
		Audio:      a.opts.RecordAudio,
		ShowCursor: true,
		ShowClicks: true,
	}
	recorder, info, err := capture.StartRecording(options, path)
	if err != nil {
		return err
	}
	defer recorder.Free()
	if info.SelfApps == 0 && info.SelfWindows == 0 {
		return fmt.Errorf("内容过滤没有识别到 kSana 应用或窗口（apps=0 windows=0），无法证明验证面板被排除")
	}
	if a.opts.RecordAudio {
		_ = exec.Command("afplay", "/System/Library/Sounds/Glass.aiff").Start()
	}
	time.Sleep(2 * time.Second)
	final, err := recorder.Stop()
	if err != nil {
		return err
	}
	probe, err := capture.ProbeVideo(path)
	if err != nil {
		return fmt.Errorf("回读录像：%w", err)
	}
	if probe.Width != wantWidth || probe.Height != wantHeight {
		return fmt.Errorf("录像尺寸 %dx%d，期望 %dx%d", probe.Width, probe.Height, wantWidth, wantHeight)
	}
	if probe.Duration < 1200*time.Millisecond || probe.Duration > 4*time.Second {
		return fmt.Errorf("录像时长异常：%s", probe.Duration)
	}
	if final.HasAudio != a.opts.RecordAudio || probe.HasAudio != a.opts.RecordAudio {
		return fmt.Errorf("音轨状态不一致：stop=%t probe=%t want=%t", final.HasAudio, probe.HasAudio, a.opts.RecordAudio)
	}
	at := probe.Duration / 2
	x := int(math.Round((float64(sampleX) - target.X) * display.ScaleFactor))
	y := int(math.Round((float64(sampleY) - target.Y) * display.ScaleFactor))
	pixel, err := capture.SampleVideoPixel(path, at, x, y)
	if err != nil {
		return fmt.Errorf("读取录像帧：%w", err)
	}
	if pixel.R > 200 && pixel.B > 200 && pixel.G < 160 {
		return fmt.Errorf("kSana 验证窗口出现在录像中（%d,%d = %v），内容过滤失败", x, y, pixel)
	}
	log.Printf("RECORD VERIFY PASS (%s): %dx%d, %s, %.1f MB, audio=%t, filter apps=%d windows=%d, excluded kSana panel at (%d,%d)=%v, %s", label,
		probe.Width, probe.Height, probe.Duration.Round(10*time.Millisecond),
		float64(probe.FileSize)/(1024*1024), probe.HasAudio, info.SelfApps, info.SelfWindows, x, y, pixel, path)
	_ = info
	return nil
}

func (a *App) verifyWindow(displays []mygo.Display) {
	err := a.verifyWindowOnce(displays)
	mygo.RunOnMain(func() {
		a.smokeErr = err
		if err != nil {
			log.Print("WINDOW VERIFY FAILED: ", err)
		}
		mygo.App.Quit()
	})
}

func (a *App) verifyWindowOnce(displays []mygo.Display) error {
	windows, err := capture.ListWindows()
	if err != nil {
		return fmt.Errorf("列出窗口：%w", err)
	}
	if len(windows) == 0 {
		return fmt.Errorf("没有可截取的应用窗口，请先打开一个普通窗口")
	}
	best := verificationWindow(windows, displays)
	img, err := capture.CaptureWindow(context.Background(), best.ID)
	if err != nil {
		return fmt.Errorf("截取窗口 %q：%w", best.App, err)
	}
	// The image must keep the window's aspect ratio at a whole-pixel scale:
	// a display-sized image would mean the independent window filter failed.
	sx := float64(img.Rect.Dx()) / best.Width
	sy := float64(img.Rect.Dy()) / best.Height
	if math.Abs(sx-sy) > 0.02 || sx < 0.99 || sx > 4.01 {
		return fmt.Errorf("窗口图像 %dx%d 与窗口 %.0f×%.0f 的比例不一致（%.3f, %.3f）",
			img.Rect.Dx(), img.Rect.Dy(), best.Width, best.Height, sx, sy)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	path := a.opts.SmokeOutput
	if path == "" || path == "native-capture.png" {
		path = "artifacts/native-window.png"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		return err
	}
	log.Printf("WINDOW VERIFY PASS: %s %q %.0f×%.0f points -> %dx%d px, %s",
		best.App, best.Title, best.Width, best.Height, img.Rect.Dx(), img.Rect.Dy(), path)
	return nil
}

// verificationWindow prefers the largest window that is not a whole
// display, so a display-sized result cannot pass as an independent window
// capture. It falls back to the largest window when only display-sized
// windows are on screen.
func verificationWindow(windows []capture.Window, displays []mygo.Display) capture.Window {
	var best, fallback capture.Window
	var bestArea, fallbackArea float64
	for _, w := range windows {
		area := w.Width * w.Height
		if area > fallbackArea {
			fallback, fallbackArea = w, area
		}
		displaySized := false
		for _, d := range displays {
			if math.Abs(w.Width-float64(d.Bounds.Width)) < 2 && math.Abs(w.Height-float64(d.Bounds.Height)) < 2 {
				displaySized = true
				break
			}
		}
		if !displaySized && area > bestArea {
			best, bestArea = w, area
		}
	}
	if bestArea > 0 {
		return best
	}
	return fallback
}

// verifyEditor exercises real AppKit windows and the system clipboard.
// It is an explicit CLI test, never a task run by normal app startup.
func (a *App) verifyEditor() {
	err := a.verifyEditorOnce()
	mygo.RunOnMain(func() {
		a.smokeErr = err
		if err != nil {
			log.Print("EDITOR VERIFY FAILED: ", err)
		}
		mygo.App.Quit()
	})
}

func nativeVerificationMarks() []editor.Mark {
	return []editor.Mark{
		{Tool: editor.Arrow, A: editor.Point{X: 70, Y: 250}, B: editor.Point{X: 340, Y: 200}},
		{Tool: editor.Redact, A: editor.Point{X: 420, Y: 220}, B: editor.Point{X: 540, Y: 280}},
		{Tool: editor.Text, A: editor.Point{X: 80, Y: 320}, Text: "原生剪贴板与保存验证", Color: color.RGBA{45, 119, 237, 255}},
		{Tool: editor.Pencil, A: editor.Point{X: 90, Y: 70}, B: editor.Point{X: 220, Y: 70}, Points: []editor.Point{{X: 90, Y: 70}, {X: 150, Y: 110}, {X: 220, Y: 70}}, Width: 5, Color: color.RGBA{173, 63, 219, 255}},
	}
}

func (a *App) verifyEditorOnce() error {
	var e *shotEditor
	var doc editor.Document
	var materialErr error
	mygo.RunOnMain(func() {
		e = a.editor
		doc = e.doc.Snapshot()
		expected := 1
		if appearance.NativeGlassAvailable() {
			expected = 2
		}
		if appearance.WindowMaterial(e.win.NativeHandle()) != expected || appearance.WindowMaterial(a.panel.NativeHandle()) != expected {
			materialErr = fmt.Errorf("原生玻璃材质未正确安装到编辑器或设置窗口")
		}
	})
	if materialErr != nil {
		return materialErr
	}
	log.Print("Native window materials verified for editor and settings")
	data, err := e.win.CapturePage()
	if err != nil {
		return fmt.Errorf("原生窗口渲染：%w", err)
	}
	rendered, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("解析原生渲染：%w", err)
	}
	var px, py int
	mygo.RunOnMain(func() {
		dest, z := e.camera(e.viewW, e.viewH)
		scale := float64(rendered.Bounds().Dx()) / e.viewW
		px = int((dest.X + 150*z) * scale)
		py = int((editorToolbarHeight + dest.Y + 110*z) * scale)
	})
	found := false
	for y := py - 3; y <= py+3; y++ {
		for x := px - 3; x <= px+3; x++ {
			pixel := color.RGBAModel.Convert(rendered.At(x, y)).(color.RGBA)
			if pixel.R > 160 && pixel.R < 190 && pixel.G > 45 && pixel.G < 80 && pixel.B > 205 {
				found = true
			}
		}
	}
	if !found {
		return fmt.Errorf("原生窗口中未找到缓存画笔：%d,%d", px, py)
	}
	path := a.opts.SmokeOutput
	if path == "" || path == "native-capture.png" {
		path = "artifacts/native-editor.png"
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	img, err := doc.Render(capture.DrawTextColor)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err = png.Encode(&b, img); err != nil {
		return err
	}
	if err = mygo.Clipboard.WriteImage(b.Bytes()); err != nil {
		return fmt.Errorf("写剪贴板：%w", err)
	}
	pasted, err := png.Decode(bytes.NewReader(mygo.Clipboard.ReadImage()))
	if err != nil {
		return fmt.Errorf("回读剪贴板：%w", err)
	}
	if pasted.Bounds() != img.Bounds() {
		return fmt.Errorf("剪贴板尺寸错误：%v", pasted.Bounds())
	}
	if pixel := color.RGBAModel.Convert(pasted.At(480, 250)); pixel != (color.RGBA{0, 0, 0, 255}) {
		return fmt.Errorf("剪贴板遮挡像素错误：%v", pixel)
	}
	saved, err := savePNG(filepath.Dir(path), b.Bytes())
	if err != nil {
		return err
	}
	f, err := os.Open(saved)
	if err != nil {
		return err
	}
	defer f.Close()
	roundtrip, err := png.Decode(f)
	if err != nil {
		return err
	}
	if roundtrip.Bounds() != img.Bounds() {
		return fmt.Errorf("保存尺寸错误")
	}
	closed := make(chan struct{})
	mygo.RunOnMain(func() {
		e.win.OnClosed(func() { close(closed) })
		a.exportEditor(e, false)
	})
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		return fmt.Errorf("复制成功后编辑窗口未关闭")
	}
	copied, err := png.Decode(bytes.NewReader(mygo.Clipboard.ReadImage()))
	if err != nil || copied.Bounds() != img.Bounds() {
		return fmt.Errorf("关闭窗口后的剪贴板图像验证失败：%v", err)
	}
	log.Printf("EDITOR VERIFY PASS: native window render, PNG save, clipboard roundtrip, redaction pixels, copy closes editor; %s", path)
	return nil
}
