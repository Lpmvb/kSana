package app

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/appearance"
	"kSana/internal/capture"
	"kSana/internal/editor"
	"kSana/internal/session"
)

type captureMode int

const (
	captureScreenshot captureMode = iota
	captureWindow
	captureRecord
)

type Options struct {
	Demo, Capture, Smoke bool
	Window               bool
	EditorDemo           bool
	VerifyEditor         bool
	VerifyOverlay        bool
	VerifyWindow         bool
	VerifyRecord         bool
	VerifyRecordRegion   bool
	Record               bool
	RecordRegionPrompt   bool
	RecordAudio          bool
	RecordSeconds        int
	RecordOutput         string
	SmokeOutput          string
	SmokeCount           int
}
type settings struct {
	Shortcut    string
	Directory   string
	RecordAudio bool
}
type App struct {
	opts                        Options
	tray                        *mygo.Tray
	panel                       *mygo.Window
	overlays                    []*overlay
	gate                        session.Gate
	cancel                      context.CancelFunc
	config                      settings
	shortcut, directory, status string
	dirSig                      *ui.Signal[string]
	audioSig                    *ui.Signal[bool]
	uiRev                       *ui.Signal[int]
	exporting, quitting         bool
	smokeErr                    error
	smokeSamples                int
	editor                      *shotEditor
	shortcutRecorder            shortcutRecorder
	permissionRequestPending    bool
	permissionPanelDeferred     bool
	choosingDirectory           bool
	settingsError               bool
	menuItems                   map[string]*mygo.MenuItem
	recordingMenuItems          map[string]*mygo.MenuItem
	appMenu                     *mygo.Menu
	recording                   *recordingSession
	recordingToken              uint64
	recordAudio                 bool
}

func Run(opts Options) error {
	a := &App{opts: opts}
	mygo.App.SetName("kSana")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true; a.stop(); a.stopRecordingNow() })
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return a.smokeErr
}

func (a *App) ready() {
	appearance.Initialize()
	if a.opts.VerifyOverlay {
		a.verifyOverlay()
		return
	}
	if a.opts.VerifyWindow {
		displays := mygo.Screen.Displays()
		go a.verifyWindow(displays)
		return
	}
	if a.opts.VerifyRecord || a.opts.VerifyRecordRegion {
		go a.verifyRecording(mygo.Screen.Displays())
		return
	}
	a.loadSettings()
	a.recordAudio = a.config.RecordAudio
	if a.opts.RecordAudio {
		a.recordAudio = true
		a.config.RecordAudio = true
	}
	a.installApplicationMenu()
	a.panel = mygo.NewWindow(mygo.WindowOptions{
		Vibrancy: mygo.VibrancyGlass,
		Title:    "kSana 设置", Width: 520, Height: 520, Hidden: true, DisableResize: true,
		DisableFullScreen: true, DisableMinimize: true, DisableMaximize: true, Content: ui.View(a.panelView),
	})
	appearance.SquareWindowMaterial(a.panel.NativeHandle())
	a.panel.OnClose(func(e *mygo.CloseEvent) {
		a.shortcutRecorder.stop()
		if !a.quitting {
			e.PreventDefault()
			a.panel.Hide()
			a.shortcut, a.directory = a.config.Shortcut, a.config.Directory
			a.recordAudio = a.config.RecordAudio
			a.panel.Update(func() {
				if a.dirSig != nil && a.dirSig.Peek() != a.directory {
					a.dirSig.Set(a.directory)
				}
				if a.audioSig != nil && a.audioSig.Peek() != a.recordAudio {
					a.audioSig.Set(a.recordAudio)
				}
				if a.shortcutRecorder.valueSig != nil && a.shortcutRecorder.valueSig.Peek() != a.shortcut {
					a.shortcutRecorder.valueSig.Set(a.shortcut)
				}
				a.refreshSettings()
			})
		}
	})
	a.panel.OnFocus(func() { a.panel.Update(func() { a.refreshSettings() }); a.syncApplicationMenu() })
	a.panel.OnBlur(func() { a.shortcutRecorder.stop() })
	a.shortcutRecorder.onBegin = func() {
		mygo.GlobalShortcut.Unregister(a.config.Shortcut)
	}
	a.shortcutRecorder.onEnd = func() {
		if a.quitting {
			return
		}
		if err := mygo.GlobalShortcut.Register(a.config.Shortcut, a.start); err != nil {
			a.status = "快捷键恢复失败：" + err.Error()
		}
	}
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: true, ToolTip: "kSana · " + a.config.Shortcut})
	if err != nil {
		a.fail(err)
		return
	}
	a.tray.OnClick(func() {
		if a.recording != nil {
			a.stopRecording()
			return
		}
		a.start()
	})
	a.tray.OnRightClick(func() {
		a.tray.SetMenu(a.trayMenu())
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	mygo.Screen.OnDisplaysChanged(func() { a.displaysChanged() })
	if !a.opts.Demo && !a.opts.EditorDemo && !a.opts.VerifyEditor && !a.opts.Smoke {
		a.checkPermissionOnOpen()
	}
	if !a.opts.Smoke && !a.opts.VerifyEditor {
		if err := mygo.GlobalShortcut.Register(a.config.Shortcut, a.start); err != nil {
			a.status = "快捷键注册失败：" + err.Error()
			a.showPanel()
		}
	}
	if a.opts.EditorDemo || a.opts.VerifyEditor {
		img := demoImage(720, 400)
		doc := &editor.Document{Image: img, Width: 720, Height: 400}
		doc.SelectAll()
		if a.opts.VerifyEditor {
			doc.Marks = nativeVerificationMarks()
		}
		a.showEditorDocument(doc)
		if a.opts.VerifyEditor {
			go a.verifyEditor()
		}
	} else if a.opts.Window {
		a.startWindow()
	} else if a.opts.Demo || a.opts.Capture || a.opts.Smoke {
		a.start()
	} else if a.opts.RecordRegionPrompt {
		a.startRegionRecording()
	} else if a.opts.Record {
		a.startFullRecording()
	} else {
		a.showPanel()
	}
}

func (a *App) showPanel() {
	if a.permissionRequestPending {
		a.permissionPanelDeferred = true
		return
	}
	a.panel.Show()
	a.panel.Focus()
}
func (a *App) fail(err error) {
	log.Print(err)
	a.status = err.Error()
	if a.opts.Smoke {
		a.smokeErr = err
		mygo.App.Quit()
		return
	}
	if a.panel != nil {
		a.panel.Update(func() {})
		a.showPanel()
	}
}

func (a *App) start() {
	if a.recording != nil {
		a.status = "正在录屏，请先停止录屏"
		return
	}
	a.beginCapture(captureScreenshot)
}

func (a *App) startWindow() {
	if a.recording != nil {
		a.status = "正在录屏，请先停止录屏"
		return
	}
	if a.opts.Demo || a.opts.VerifyOverlay {
		a.start()
		return
	}
	a.beginCapture(captureWindow)
}

func (a *App) beginCapture(mode captureMode) {
	if a.exporting || a.quitting || a.permissionRequestPending || a.recording != nil {
		return
	}
	token, ok := a.gate.Begin()
	if !ok {
		return
	}
	// CGPreflightScreenCaptureAccess is only advisory: after a grant it can
	// remain false in this process while ScreenCaptureKit already succeeds.
	// Let the actual capture API enforce permission and report its result.
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		a.gate.Cancel()
		a.fail(fmt.Errorf("未发现可用显示器"))
		return
	}
	// Bound peak capture memory rather than spawning unbounded work for
	// arbitrarily many virtual displays. No screen data is cached at idle.
	var estimate float64
	for _, d := range displays {
		estimate += float64(d.Bounds.Width*d.Bounds.Height) * d.ScaleFactor * d.ScaleFactor * 4
	}
	if estimate > 256*1024*1024 {
		a.gate.Cancel()
		a.fail(fmt.Errorf("显示器总分辨率超出当前 256 MiB 截图预算，请减少连接的显示器"))
		return
	}
	a.panel.Hide()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	began := time.Now()
	go func() {
		images := make([]*image.RGBA, len(displays))
		errs := make([]error, len(displays))
		var wg sync.WaitGroup
		for i, d := range displays {
			wg.Go(func() {
				if a.opts.Demo {
					images[i] = demoImage(d.Bounds.Width, d.Bounds.Height)
				} else {
					images[i], errs[i] = capture.Display(ctx, uint32(d.ID))
				}
			})
		}
		wg.Wait()
		mygo.RunOnMain(func() {
			if !a.gate.Accept(token) || a.quitting {
				return
			}
			for _, err := range errs {
				if err != nil {
					a.stop()
					a.fail(err)
					return
				}
			}
			log.Printf("capture ready: displays=%d elapsed=%s", len(displays), time.Since(began))
			if a.opts.Smoke {
				a.finishSmoke(images, began)
				return
			}
			a.showOverlays(displays, images, began, ctx, token, mode)
		})
	}()
}

func (a *App) showOverlays(displays []mygo.Display, images []*image.RGBA, began time.Time, ctx context.Context, token uint64, mode captureMode) {
	nearest := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).ID
	windowMode := mode == captureWindow
	recordMode := mode == captureRecord
	windowsEnabled := !a.opts.Demo && !a.opts.VerifyOverlay && !recordMode
	for i, d := range displays {
		o := &overlay{doc: &editor.Document{Image: images[i], Width: float64(d.Bounds.Width), Height: float64(d.Bounds.Height)},
			bitmap: ui.NewBitmap(images[i]), onCancel: a.stop, sessionCtx: ctx, sessionToken: token, displayID: d.ID,
			screenBounds: ui.Rect{X: float32(d.Bounds.X), Y: float32(d.Bounds.Y), W: float32(d.Bounds.Width), H: float32(d.Bounds.Height)},
			scale:        d.ScaleFactor, recording: recordMode}
		// Demo and overlay verification have no screen-recording promise;
		// window capture needs the live shareable windows and is hidden.
		if windowsEnabled {
			o.onWindowModeChanged = a.setWindowMode
			o.onWindowCapture = func(win capture.Window) { a.captureWindow(o, win) }
			o.cursor = func() (float64, float64) {
				p := mygo.Screen.CursorScreenPoint()
				return float64(p.X), float64(p.Y)
			}
		}
		o.onActivate = func() {
			for _, other := range a.overlays {
				if other != o {
					other.doc.Selection = editor.Rect{}
					other.doc.Marks = nil
					other.win.Update(func() { other.publish() })
				}
			}
		}
		if recordMode {
			o.onRecord = func(selection editor.Rect) { a.recordRegion(o, selection) }
		} else {
			o.onExport = func(save bool) { a.export(o, save) }
			o.onEdit = func() { a.openEditor(o) }
		}
		a.overlays = append(a.overlays, o)
		o.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "kSana 截图", X: d.Bounds.X, Y: d.Bounds.Y, Width: d.Bounds.Width, Height: d.Bounds.Height,
			Hidden: true, Panel: true, Frameless: true, AlwaysOnTop: true, DisableResize: true, DisableMove: true,
			DisableShadow: true, DisableFullScreen: true, Content: ui.View(o.view),
		})
		capture.ConfigureOverlay(o.win.NativeHandle())
		o.win.SetBounds(d.Bounds) // (0,0) must not mean "center".
		o.win.SetVisibleOnAllWorkspaces(true)
		// Do not rely on content protection: capture filters exclude our process.
		o.win.OnClosed(func() {
			if len(a.overlays) > 0 {
				a.stop()
			}
		})
	}
	// Enter window mode before showing, so the first visible frame already
	// carries the window hint instead of flashing the region prompt.
	if windowMode && windowsEnabled {
		a.setWindowMode(true)
	}
	for i, o := range a.overlays {
		o.win.ShowInactive()
		if displays[i].ID == nearest {
			o.win.Focus()
		}
	}
	log.Printf("overlay windows shown: elapsed=%s (not a presentation timestamp)", time.Since(began))
}

func (a *App) stop() {
	a.gate.Cancel()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	old := a.overlays
	a.overlays = nil
	for _, o := range old {
		o.win.Close()
		o.bitmap = nil
		o.doc.Image = nil
		o.doc.Marks = nil
	}
}

func (a *App) export(o *overlay, save bool) {
	if a.exporting || o.doc.CropBounds().Empty() {
		return
	}
	a.exporting = true
	// Export gets an immutable snapshot; stop can safely drop the UI's references.
	doc := o.doc.Snapshot()
	directory := a.config.Directory
	a.stop()
	go func() {
		began := time.Now()
		var data bytes.Buffer
		var path string
		err := writeDocumentPNG(&data, doc)
		if err == nil && save {
			path, err = savePNG(directory, data.Bytes())
		}
		mygo.RunOnMain(func() {
			a.exporting = false
			if a.quitting {
				return
			}
			if err == nil && !save {
				err = mygo.Clipboard.WriteImage(data.Bytes())
			}
			if err != nil {
				a.fail(fmt.Errorf("导出失败：%w", err))
				return
			}
			a.status = "已复制到剪贴板"
			if save {
				a.status = "已保存：" + path
			}
			log.Printf("%s; export=%s", a.status, time.Since(began))
			a.tray.SetToolTip("kSana · " + a.status)
		})
	}()
}

func savePNG(directory string, data []byte) (string, error) {
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", err
	}
	// O_EXCL prevents collisions and avoids overwriting an existing screenshot.
	path := filepath.Join(directory, "kSana-"+time.Now().Format("20060102-150405.000000000")+".png")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(path)
		return "", writeErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return path, nil
}

func (a *App) finishSmoke(images []*image.RGBA, began time.Time) {
	a.smokeSamples++
	if a.smokeSamples < a.opts.SmokeCount {
		a.stop()
		a.start()
		return
	}
	path := a.opts.SmokeOutput
	if path == "" {
		path = "native-capture.png"
	}
	f, err := os.Create(path)
	if err == nil {
		err = png.Encode(f, images[0])
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		a.smokeErr = err
	} else {
		log.Printf("SMOKE PASS: %dx%d, %s, %s", images[0].Rect.Dx(), images[0].Rect.Dy(), time.Since(began), path)
	}
	a.stop()
	mygo.App.Quit()
}

func (a *App) loadSettings() {
	home, _ := os.UserHomeDir()
	for _, parent := range []string{
		filepath.Join(home, "Library", "Application Support"),
		filepath.Join(home, "Library", "Caches"),
		filepath.Join(home, "Library", "Logs"),
		filepath.Join(home, "Pictures"),
	} {
		if err := migrateBrandDirectory(parent); err != nil {
			log.Printf("目录名称更新失败（保留旧目录）：%v", err)
		}
	}
	a.config = settings{Shortcut: "CmdOrCtrl+Shift+2", Directory: filepath.Join(home, "Pictures", "kSana")}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		data, readErr := os.ReadFile(filepath.Join(dir, "settings.json"))
		// Read the old application's settings on first launch after renaming.
		// Keep custom shortcuts and save locations; future writes use kSana.
		for _, legacy := range []string{"ksana", "MyShot"} {
			if !os.IsNotExist(readErr) {
				break
			}
			data, readErr = os.ReadFile(filepath.Join(filepath.Dir(dir), legacy, "settings.json"))
		}
		if readErr == nil {
			_ = json.Unmarshal(data, &a.config)
		}
	}
	if a.config.Shortcut == "" {
		a.config.Shortcut = "CmdOrCtrl+Shift+2"
	}
	if a.config.Directory == "" || a.config.Directory == filepath.Join(home, "Pictures", "ksana") || a.config.Directory == filepath.Join(home, "Pictures", "MyShot") {
		a.config.Directory = filepath.Join(home, "Pictures", "kSana")
	}
	a.shortcut, a.directory = a.config.Shortcut, a.config.Directory
	a.recordAudio = a.config.RecordAudio
}

// Match directory entry spelling, not Stat: macOS volumes commonly treat
// ksana and kSana as the same path. Never replace a separate new directory.
func migrateBrandDirectory(parent string) error {
	entries, err := os.ReadDir(parent)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "kSana" {
			return nil
		}
	}
	for _, legacy := range []string{"ksana", "MyShot"} {
		for _, entry := range entries {
			if entry.IsDir() && entry.Name() == legacy {
				return os.Rename(filepath.Join(parent, legacy), filepath.Join(parent, "kSana"))
			}
		}
	}
	return nil
}

//go:embed assets/brand/tray.png
var trayIconPNG []byte

func trayIcon() []byte { return trayIconPNG }

func demoImage(w, h int) *image.RGBA {
	// Deterministic preview for UI tests without screen-recording access.
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := img.PixOffset(x, y)
			img.Pix[i] = uint8(28 + x*35/max(1, w))
			img.Pix[i+1] = uint8(45 + y*45/max(1, h))
			img.Pix[i+2] = 112
			img.Pix[i+3] = 255
		}
	}
	draw.Draw(img, image.Rect(w/6, h/5, w*5/6, h*4/5), image.NewUniform(color.RGBA{234, 238, 247, 255}), image.Point{}, draw.Src)
	capture.DrawText(img, float64(w/6+32), float64(h/5+32), 32, "kSana · 截图演示")
	capture.DrawText(img, float64(w/6+32), float64(h/5+90), 20, "拖动框选，添加标注，按 Enter 复制")
	return img
}
