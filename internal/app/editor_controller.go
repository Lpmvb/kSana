package app

import (
	"bytes"
	"fmt"
	"image/png"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

func (a *App) openEditor(o *overlay) {
	if a.exporting || o.doc.CropBounds().Empty() {
		return
	}
	a.exporting = true
	source := *o.doc
	a.stop()
	go func() {
		// Copy just the selected pixels, then release every full-screen
		// buffer. This work never blocks the window's event loop.
		img, err := source.Render(capture.DrawTextColor)
		mygo.RunOnMain(func() {
			a.exporting = false
			if a.quitting {
				return
			}
			if err != nil {
				a.fail(err)
				return
			}
			sx := float64(source.Image.Rect.Dx()) / source.Width
			sy := float64(source.Image.Rect.Dy()) / source.Height
			doc := &editor.Document{Image: img, Width: float64(img.Rect.Dx()) / sx, Height: float64(img.Rect.Dy()) / sy}
			doc.SelectAll()
			a.showEditorDocument(doc)
		})
	}()
}

func (a *App) showEditorDocument(doc *editor.Document) {
	if a.editor != nil {
		a.editor.win.Close()
	}
	e := newShotEditor(doc)
	a.editor = e
	e.onStateChanged = func() {
		a.syncApplicationMenu()
		e.refreshPNGSize()
	}
	e.onExport = func(save bool) { a.exportEditor(e, save) }
	e.onCopyText = mygo.Clipboard.WriteText
	e.onPin = func(pin bool) { e.win.SetAlwaysOnTop(pin) }
	e.onClose = func() { e.win.Close() }
	e.onRetake = func() { a.start() }
	e.win = mygo.NewWindow(mygo.WindowOptions{
		Vibrancy: mygo.VibrancyGlass,
		Title:    "截图", Width: 1240, Height: 800, MinWidth: 980, MinHeight: 450,
		Hidden:        a.opts.VerifyEditor,
		TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 18, Y: 24},
		StateKey: "editor", Content: ui.View(e.view),
	})
	e.win.OnFocus(a.syncApplicationMenu)
	e.win.OnBlur(a.syncApplicationMenu)
	e.win.OnClosed(func() {
		e.closed = true
		if a.editor == e {
			a.editor = nil
		}
		e.bitmap = nil
		e.checker = checkerCache{}
		e.strokes = nil
		e.draftStroke = strokeCache{}
		e.doc.Image = nil
		e.doc.Marks = nil
		a.syncApplicationMenu()
	})
	if !a.opts.VerifyEditor {
		e.win.Show()
		e.win.Focus()
	}
	e.refreshPNGSize()
}

func (a *App) exportEditor(e *shotEditor, save bool) {
	if a.exporting || e.doc.CropBounds().Empty() {
		return
	}
	a.exporting = true
	e.busy = true
	e.statusError = false
	snapshot := e.doc.Snapshot()
	directory := a.config.Directory
	e.status = "正在导出…"
	e.win.Update(func() {})
	go func() {
		began := time.Now()
		img, err := snapshot.Render(capture.DrawTextColor)
		var buf bytes.Buffer
		var path string
		if err == nil {
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			err = enc.Encode(&buf, img)
		}
		if err == nil && save {
			path, err = savePNG(directory, buf.Bytes())
		}
		mygo.RunOnMain(func() {
			a.exporting = false
			e.busy = false
			if a.quitting {
				return
			}
			if err == nil && !save {
				err = mygo.Clipboard.WriteImage(buf.Bytes())
			}
			message := "已复制到剪贴板"
			if save {
				message = "已保存：" + path
			}
			if err != nil {
				message = fmt.Sprintf("导出失败：%v", err)
			}
			log.Printf("%s; export=%s", message, time.Since(began))
			if a.editor == e {
				if err == nil && !save {
					e.onClose()
				} else {
					e.status = message
					e.statusError = err != nil
					e.win.Update(func() {})
				}
			}
			if a.tray != nil {
				a.tray.SetToolTip("kSana · " + message)
			}
		})
	}()
}
