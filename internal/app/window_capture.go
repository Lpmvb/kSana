package app

import (
	"context"
	"fmt"
	"image"

	"github.com/egoist/mygo"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

// setWindowMode lists windows once for the whole session and applies the
// same mode and list to every display's overlay. Listing is metadata only;
// no screen pixels are captured until the user clicks a window.
func (a *App) setWindowMode(on bool) {
	if len(a.overlays) == 0 {
		return
	}
	var windows []capture.Window
	var err error
	if on {
		windows, err = capture.ListWindows()
		if err == nil && len(windows) == 0 {
			err = fmt.Errorf("没有可截取的应用窗口，请先打开一个应用窗口")
		}
	}
	for _, o := range a.overlays {
		o.applyWindowMode(on, windows, err)
		o.win.Update(func() { o.syncHover() })
	}
}

func (a *App) captureWindow(o *overlay, win capture.Window) {
	if a.exporting || a.quitting || o.windowBusy {
		return
	}
	a.exporting = true
	o.windowBusy = true
	o.windowError = ""
	o.win.Update(func() { o.syncHover() })
	ctx := o.sessionCtx
	if ctx == nil {
		ctx = context.Background()
	}
	token := o.sessionToken
	go func() {
		// ScreenCaptureKit renders the window independently of the
		// overlay above it; the frozen screen is only the preview.
		img, err := capture.CaptureWindow(ctx, win.ID)
		mygo.RunOnMain(func() {
			a.exporting = false
			if a.quitting || !a.gate.Accept(token) {
				return
			}
			o.windowBusy = false
			if err != nil {
				o.windowError = err.Error()
				o.win.Update(func() { o.syncHover() })
				return
			}
			doc := windowDocument(win, img)
			a.stop()
			a.showEditorDocument(doc)
		})
	}()
}

// windowDocument keeps the window's point size as the logical size, so
// annotations hold their on-screen proportions at any Retina scale.
func windowDocument(win capture.Window, img *image.RGBA) *editor.Document {
	doc := &editor.Document{Image: img, Width: float64(img.Rect.Dx()), Height: float64(img.Rect.Dy())}
	if win.Width > 0 && win.Height > 0 {
		doc.Width, doc.Height = win.Width, win.Height
	}
	doc.SelectAll()
	return doc
}
