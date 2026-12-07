package app

import (
	"context"
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

type overlay struct {
	win            *mygo.Window
	doc            *editor.Document
	bitmap         *ui.Bitmap
	tool           editor.Tool
	dragging       bool
	start, pointer editor.Point
	draft          *editor.Mark
	text           string
	magnify        bool
	glassHints     bool
	displayID      int64
	recording      bool
	onActivate     func()
	onCancel       func()
	onExport       func(bool)
	onEdit         func()
	onRecord       func(editor.Rect)

	// Window capture: the App lists windows once per toggle and applies
	// the same list to every display's overlay.
	screenBounds        ui.Rect
	scale               float64
	windowMode          bool
	windows             []capture.Window
	windowError         string
	windowBusy          bool
	hovered             capture.Window
	hasHover            bool
	regionSelection     editor.Rect
	onWindowModeChanged func(bool)
	onWindowCapture     func(capture.Window)
	cursor              func() (x, y float64)
	sessionCtx          context.Context
	sessionToken        uint64
	uiRev               *ui.Signal[int]
	textSig             *ui.Signal[string]
	canvas              ui.Element
	lastX, lastY        float32
}

func (o *overlay) view() {
	o.uiRev = ui.NewSignal(0)
	o.textSig = ui.NewSignal(o.text)
	ui.Watch(o.textSig.Get, func(v, _ string) { o.text = v })
	if o.windowMode {
		o.applyHover()
	}
	o.registerShortcuts()
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(func() bool { o.uiRev.Get(); return o.windowMode }, func() { o.windowCanvas() }, func() { o.regionCanvas() })
	})
	ui.Effect(func() {
		_ = ui.Current().Preferences().HighContrast
		_ = ui.Current().Vibrancy().Get()
		o.glassHints = allowsGlass()
		o.repaint()
	})
}

func (o *overlay) repaint() {
	if o.canvas.Valid() {
		o.canvas.Repaint()
	}
}

func (o *overlay) publish() {
	if o.textSig != nil && o.textSig.Peek() != o.text {
		o.textSig.Set(o.text)
	}
	if o.uiRev != nil {
		o.uiRev.Update(func(n int) int { return n + 1 })
	}
	o.repaint()
}

func (o *overlay) applyHover() {
	if !o.windowMode {
		return
	}
	if o.windowBusy {
		o.hasHover = false
		o.hovered = capture.Window{}
		return
	}
	o.updateHover(o.lastX, o.lastY)
}

// syncHover recomputes the window under the pointer after tests or a
// capture change the cursor, the window list, or the busy flag.
func (o *overlay) syncHover() {
	o.applyHover()
	o.publish()
}

func (o *overlay) registerShortcuts() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if o.onCancel != nil {
			o.onCancel()
		}
	})
	ui.Shortcut(0, ui.KeyW, func() {
		if o.onWindowModeChanged != nil && !o.windowBusy {
			o.toggleWindowMode()
		}
	})
	ui.Shortcut(0, ui.KeyEnter, func() { o.confirmKey() })
	ui.Shortcut(ui.Cmd, ui.KeyC, func() { o.confirmKey() })
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if o.windowMode || o.onRecord != nil || o.onExport == nil {
			return
		}
		o.onExport(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if o.windowMode {
			return
		}
		o.doc.Undo()
		o.publish()
	})
	ui.Shortcut(ui.Cmd, ui.KeyA, func() {
		if o.windowMode {
			return
		}
		o.doc.SelectAll()
		o.tool = editor.Select
		o.publish()
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if o.windowMode {
			return
		}
		o.magnify = !o.magnify
		o.repaint()
	})
}

// confirmKey copies the region, starts a recording, or captures the window.
func (o *overlay) confirmKey() {
	if o.windowMode {
		if o.hasHover && !o.windowBusy {
			o.requestWindow()
		}
		return
	}
	if o.onRecord != nil {
		if o.doc.CropBounds().Empty() {
			o.doc.SelectAll()
		}
		o.onRecord(o.doc.Selection)
		return
	}
	if o.onEdit != nil {
		o.onEdit()
		return
	}
	if o.onExport != nil {
		o.onExport(false)
	}
}

func (o *overlay) pointerAt(x, y float32) {
	o.lastX, o.lastY = x, y
	o.pointer = o.doc.Clamp(editor.Point{X: float64(x), Y: float64(y)})
}

func (o *overlay) noteHover() {
	prev, ok := o.hovered.ID, o.hasHover
	o.updateHover(o.lastX, o.lastY)
	if o.hasHover != ok || (o.hasHover && o.hovered.ID != prev) {
		o.publish()
		return
	}
	o.repaint()
}

func (o *overlay) windowCanvas() {
	canvas := ui.Box().Key("canvas").Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorPointer)).Label("截图画布")
	o.canvas = canvas
	canvas.OnPointerMove(func(x, y float32) {
		o.pointerAt(x, y)
		o.noteHover()
	})
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		o.pointerAt(ev.X, ev.Y)
		switch ev.Kind {
		case ui.PointerMove:
			o.noteHover()
		case ui.PointerRelease:
			if !o.windowBusy && o.hasHover {
				o.requestWindow()
			}
		}
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) { o.paintWindow(p, r) })
	if o.onEdit != nil && !o.recording {
		o.captureHint()
	}
}

func (o *overlay) regionCanvas() {
	canvas := ui.Box().Key("canvas").Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorCrosshair)).Label("截图画布")
	o.canvas = canvas
	canvas.OnPointerMove(func(x, y float32) {
		o.pointerAt(x, y)
		if !o.dragging {
			o.repaint()
		}
	})
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		o.pointerAt(ev.X, ev.Y)
		switch ev.Kind {
		case ui.PointerPress:
			o.updateRegion(true)
			o.publish()
		case ui.PointerMove:
			o.updateRegion(true)
			o.repaint()
		case ui.PointerRelease, ui.PointerCancel:
			if !o.updateRegion(false) {
				o.publish()
			}
		}
	})
	over := false
	canvas.OnHover(func(in bool) {
		over = in
		if !o.dragging {
			o.repaint()
		}
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) { o.paint(p, r, over) })
	ui.Show(func() bool { o.uiRev.Get(); return !o.dragging && o.onEdit == nil && !o.recording }, func() { o.toolbar() })
	if o.onEdit != nil || o.onRecord != nil {
		o.captureHint()
	}
}

// updateRegion advances one pointer frame and reports whether it opened the
// editor, which ends the frame before anything is painted.
func (o *overlay) updateRegion(held bool) bool {
	if held && !o.dragging {
		o.startRegionDrag()
	}
	if held {
		o.moveRegionDrag()
	}
	if !held && o.dragging {
		return o.finishRegionDrag()
	}
	return false
}

func (o *overlay) startRegionDrag() {
	o.onActivate()
	o.dragging = true
	o.start = o.pointer
	if o.tool == editor.Select {
		o.doc.Selection = editor.Rect{}
		o.doc.Marks = nil
	} else if o.tool == editor.Text {
		if o.doc.Selection.Contains(o.pointer) && o.text != "" {
			o.doc.Marks = append(o.doc.Marks, editor.Mark{Tool: editor.Text, A: o.pointer, Text: o.text})
		}
	} else if o.doc.Selection.Contains(o.pointer) {
		o.draft = &editor.Mark{Tool: o.tool, A: o.start, B: o.pointer}
	}
}

func (o *overlay) moveRegionDrag() {
	if o.tool == editor.Select {
		o.doc.Selection = editor.Between(o.start, o.pointer)
	}
	if o.draft != nil {
		o.draft.B = o.pointer
	}
}

func (o *overlay) finishRegionDrag() bool {
	o.dragging = false
	if o.draft != nil {
		if math.Hypot(o.draft.B.X-o.draft.A.X, o.draft.B.Y-o.draft.A.Y) > 2 {
			o.doc.Marks = append(o.doc.Marks, *o.draft)
		}
		o.draft = nil
	}
	if o.onRecord != nil {
		if !o.doc.CropBounds().Empty() {
			o.onRecord(o.doc.Selection)
			return true
		}
		return false
	}
	if o.onEdit != nil && !o.doc.CropBounds().Empty() {
		o.onEdit()
		return true
	}
	return false
}

func uiRect(r editor.Rect) ui.Rect {
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

func intersect(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x, Y: y, W: max(0, right-x), H: max(0, bottom-y)}
}

// dimOutside shades the part of r not covered by inner, leaving the
// highlighted content at its original brightness.
func dimOutside(p *ui.Painter, r, inner ui.Rect, shade s.Color) {
	p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: max(0, inner.Y-r.Y)}, shade, 0)
	bottom := inner.Y + inner.H
	p.Fill(ui.Rect{X: r.X, Y: bottom, W: r.W, H: max(0, r.Y+r.H-bottom)}, shade, 0)
	p.Fill(ui.Rect{X: r.X, Y: inner.Y, W: max(0, inner.X-r.X), H: inner.H}, shade, 0)
	right := inner.X + inner.W
	p.Fill(ui.Rect{X: right, Y: inner.Y, W: max(0, r.X+r.W-right), H: inner.H}, shade, 0)
}

func (o *overlay) toggleWindowMode() {
	if o.onWindowModeChanged == nil || o.windowBusy {
		return
	}
	o.onWindowModeChanged(!o.windowMode)
	o.syncHover()
}

// applyWindowMode runs on every display's overlay, so all of them offer
// the same mode and the same shared window list. The selection survives
// the round trip to window mode and back.
func (o *overlay) applyWindowMode(on bool, windows []capture.Window, err error) {
	if on {
		if !o.windowMode {
			o.regionSelection = o.doc.Selection
			o.windowMode = true
			o.dragging = false
			o.draft = nil
			o.doc.Selection = editor.Rect{}
		}
		o.windowBusy = false
		o.windowError = ""
		o.windows = windows
		if err != nil {
			o.windows = nil
			o.windowError = err.Error()
		} else if len(windows) == 0 {
			o.windowError = "未发现可截取的应用窗口"
		}
		o.hovered, o.hasHover = capture.Window{}, false
		return
	}
	if !o.windowMode {
		return
	}
	o.windowMode = false
	o.windows = nil
	o.windowError = ""
	o.windowBusy = false
	o.hovered, o.hasHover = capture.Window{}, false
	o.doc.Selection = o.regionSelection
}

func (o *overlay) requestWindow() {
	if o.onWindowCapture == nil || o.windowBusy {
		return
	}
	o.onWindowCapture(o.hovered)
}

// updateHover finds the window under the pointer. The live app reads the
// system cursor, so the first frame is correct even before MyGo has seen a
// mouse event; tests map the headless pointer into screen space instead.
func (o *overlay) updateHover(x, y float32) {
	// windowCanvas is the only caller, so the mode is already true.
	if o.windowBusy {
		o.hasHover = false
		return
	}
	sx, sy := float64(o.screenBounds.X)+float64(x), float64(o.screenBounds.Y)+float64(y)
	if o.cursor != nil {
		sx, sy = o.cursor()
	}
	win, ok := capture.WindowAt(o.windows, sx, sy)
	if !ok {
		o.hasHover = false
		return
	}
	// A window on another display must not light up this overlay's hint.
	rect := o.windowRect(win)
	if rect.X >= o.screenBounds.W || rect.Y >= o.screenBounds.H || rect.X+rect.W <= 0 || rect.Y+rect.H <= 0 {
		o.hasHover = false
		return
	}
	o.hovered, o.hasHover = win, true
}

func (o *overlay) windowRect(win capture.Window) ui.Rect {
	return ui.Rect{
		X: float32(win.X - float64(o.screenBounds.X)),
		Y: float32(win.Y - float64(o.screenBounds.Y)),
		W: float32(win.Width),
		H: float32(win.Height),
	}
}

func (o *overlay) paintWindow(p *ui.Painter, r ui.Rect) {
	p.Image(o.bitmap, r, ui.FillBox)
	shade := s.RGBA(0, 0, 0, 0.42)
	if !o.hasHover {
		p.Fill(r, shade, 0)
		return
	}
	vis := intersect(o.windowRect(o.hovered), r)
	if vis.W <= 1 || vis.H <= 1 {
		p.Fill(r, shade, 0)
		return
	}
	dimOutside(p, r, vis, shade)
	// Show the frozen screen inside the window at full brightness, then
	// outline it. The live window is captured only after the click.
	p.Clip(vis, 0, func() { p.Image(o.bitmap, r, ui.FillBox) })
	p.Border(vis, s.RGB(255, 255, 255), 2, 10)
	scale := o.scale
	if scale <= 0 {
		scale = 1
	}
	label := fmt.Sprintf("%d × %d px", int(math.Round(o.hovered.Width*scale)), int(math.Round(o.hovered.Height*scale)))
	o.paintSizeBadge(p, r, vis, label, 168)
}

// paintSizeBadge places the pill above the anchored rect, or below it
// near the top edge, and keeps it inside the overlay.
func (o *overlay) paintSizeBadge(p *ui.Painter, r, anchor ui.Rect, label string, width float32) {
	width = min(width, r.W-16)
	x := max(8, min(anchor.X, r.W-width-8))
	y := anchor.Y - 34
	if y < 8 {
		y = min(r.H-36, anchor.Y+anchor.H+8)
	}
	y = max(8, y)
	badge := ui.Rect{X: x, Y: y, W: width, H: 28}
	if o.glassHints {
		glass.Paint(p, badge, 14, glass.Glass{Style: glass.Regular})
	} else {
		p.Fill(badge, p.Theme().Surface, 14)
		p.Border(badge, p.Theme().Border, 1, 14)
	}
	paintText(p, x+12, y+6, 12, label, p.Theme().Text)
}

func paintText(p *ui.Painter, x, y, size float32, label string, ink s.Color) {
	if label == "" {
		return
	}
	p.Text(p.ShapeText(label, s.FontSize(size), 0), x, y, ink)
}

var markColor = s.RGB(255, 64, 77)

func (o *overlay) paint(p *ui.Painter, r ui.Rect, over bool) {
	if o.windowMode {
		o.paintWindow(p, r)
		return
	}
	p.Image(o.bitmap, r, ui.FillBox)
	shade := s.RGBA(0, 0, 0, 0.48)
	if !o.paintSelection(p, r, shade) {
		p.Fill(r, shade, 0)
	}
	o.paintPointer(p, r, over)
}

// paintSelection draws the selected region and its annotations, reporting
// whether there was a region to draw.
func (o *overlay) paintSelection(p *ui.Painter, r ui.Rect, shade s.Color) bool {
	sel := uiRect(o.doc.Selection)
	if sel.W <= 0 || sel.H <= 0 {
		return false
	}
	dimOutside(p, r, sel, shade)
	p.Clip(sel, 0, func() {
		for _, m := range o.doc.Marks {
			paintMark(p, m)
		}
		if o.draft != nil {
			paintMark(p, *o.draft)
		}
	})
	p.Border(sel, s.RGB(255, 255, 255), 1, 0)
	crop := o.doc.CropBounds()
	o.paintSizeBadge(p, r, sel, fmt.Sprintf("%d × %d px", crop.Dx(), crop.Dy()), 152)
	return true
}

func (o *overlay) paintPointer(p *ui.Painter, r ui.Rect, over bool) {
	if !over || o.tool != editor.Select || o.dragging {
		return
	}
	x, y := float32(o.pointer.X), float32(o.pointer.Y)
	p.Line(x, 0, x, r.H, 0.5, s.RGBA(255, 255, 255, 0.6))
	p.Line(0, y, r.W, y, 0.5, s.RGBA(255, 255, 255, 0.6))
	if o.magnify {
		o.paintMagnifier(p, r, x, y)
	}
}

func paintMark(p *ui.Painter, m editor.Mark) {
	paintMarkAt(p, m, 1, "")
}

func paintMarkAt(p *ui.Painter, m editor.Mark, z float64, measurement string) {
	a, b := m.A, m.B
	markColor := styleColor(m.Ink())
	width := float32(m.Stroke() * z)
	switch m.Tool {
	case editor.Rectangle:
		p.Border(uiRect(editor.Between(a, b)), markColor, width, 0)
	case editor.Redact:
		p.Fill(uiRect(editor.Between(a, b)), s.RGB(0, 0, 0), 0)
	case editor.Arrow:
		strokeLine(p, a, b, width, markColor)
		for _, e := range editor.ArrowHead(a, b, 14*z) {
			strokeLine(p, b, e, width, markColor)
		}
	case editor.Text:
		paintText(p, float32(a.X), float32(a.Y), float32(20*z), m.Text, markColor)
	case editor.Pencil:
		var path ui.Path
		for i, point := range m.Points {
			if i == 0 {
				path.MoveTo(float32(point.X), float32(point.Y))
			} else {
				path.LineTo(float32(point.X), float32(point.Y))
			}
		}
		p.StrokePath(&path, width, markColor)
	case editor.Highlight:
		p.Fill(uiRect(editor.Between(a, b)), markColor.Alpha(80.0/255), 0)
	case editor.Measure:
		strokeLine(p, a, b, width, markColor)
		for _, point := range []editor.Point{a, b} {
			strokeLine(p, editor.Point{X: point.X, Y: point.Y - 6*z}, editor.Point{X: point.X, Y: point.Y + 6*z}, width, markColor)
		}
		paintText(p, float32((a.X+b.X)/2), float32((a.Y+b.Y)/2-24*z), float32(14*z), measurement, markColor)
	}
}

func strokeLine(p *ui.Painter, a, b editor.Point, width float32, ink s.Color) {
	path := (&ui.Path{}).MoveTo(float32(a.X), float32(a.Y)).LineTo(float32(b.X), float32(b.Y))
	p.StrokePath(path, width, ink)
}

func (o *overlay) paintMagnifier(p *ui.Painter, r ui.Rect, x, y float32) {
	const size float32 = 120
	dx, dy := x+24, y+24
	if dx+size > r.W {
		dx = x - size - 24
	}
	if dy+size > r.H {
		dy = y - size - 24
	}
	dx = max(0, dx)
	dy = max(0, dy)
	w, h := o.bitmap.Size()
	sx, sy := float32(w)/r.W, float32(h)/r.H
	src := ui.Rect{X: max(0, min(x*sx-12, float32(w)-24)), Y: max(0, min(y*sy-12, float32(h)-24)), W: 24, H: 24}
	dest := ui.Rect{X: dx, Y: dy, W: size, H: size}
	p.ImageRegion(o.bitmap, src, dest, ui.ImageOptions{})
	p.Border(dest, s.RGB(255, 255, 255), 2, 0)
	p.Line(dx+size/2, dy, dx+size/2, dy+size, 1, markColor)
	p.Line(dx, dy+size/2, dx+size, dy+size/2, 1, markColor)
}

func (o *overlay) toolbarBox() (left, top, width, height float32) {
	width = float32(min(o.doc.Width-24, 640))
	left = max(float32(12), min(float32(o.doc.Selection.X), float32(o.doc.Width)-width-12))
	height = 100
	if o.tool == editor.Text {
		height = 142
	}
	top = float32(o.doc.Selection.Y+o.doc.Selection.H) + 12
	if o.doc.CropBounds().Empty() || top+height > float32(o.doc.Height)-12 {
		top = max(float32(12), float32(o.doc.Selection.Y)-height-12)
	}
	return
}

func (o *overlay) toolbar() {
	ui.Column().Key("toolbar").Style(
		s.Position(s.Absolute), s.Padding(10), s.Gap(8), s.Background(s.RGB(27, 31, 41)), s.Radius(12),
		s.Left(func() float32 { o.uiRev.Get(); left, _, _, _ := o.toolbarBox(); return left }),
		s.Top(func() float32 { o.uiRev.Get(); _, top, _, _ := o.toolbarBox(); return top }),
		s.Width(func() float32 { o.uiRev.Get(); _, _, width, _ := o.toolbarBox(); return width }),
	).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, item := range []struct {
				tool editor.Tool
				name string
			}{
				{editor.Select, "框选"}, {editor.Rectangle, "矩形"}, {editor.Arrow, "箭头"}, {editor.Redact, "遮挡"}, {editor.Text, "文字"},
			} {
				tool, name := item.tool, item.name
				ui.Button(func() string {
					o.uiRev.Get()
					if o.tool == tool {
						return "• " + name
					}
					return name
				}).Label(name).Key(name).Disabled(func() bool {
					o.uiRev.Get()
					return tool != editor.Select && o.doc.CropBounds().Empty()
				}).OnClick(func() {
					o.tool = tool
					o.publish()
				})
			}
			ui.Button("撤销").Disabled(func() bool { o.uiRev.Get(); return len(o.doc.Marks) == 0 }).OnClick(func() {
				o.doc.Undo()
				o.publish()
			})
			ui.Spacer()
			ui.Button("取消").OnClick(func() {
				if o.onCancel != nil {
					o.onCancel()
				}
			})
		})
		ui.Show(func() bool { o.uiRev.Get(); return o.tool == editor.Text }, func() {
			ui.TextInput(o.textSig).Placeholder("输入文字，再点击选区放置").Key("annotation-text").Style(s.Width(s.Percent(100)))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text("空格 放大镜 · ⌘A 全屏").Style(s.FontSize(11), s.TextColor(s.RGB(185, 192, 206)), s.Grow(1))
			ui.Button("保存 ⌘S").Disabled(func() bool { o.uiRev.Get(); return o.doc.CropBounds().Empty() }).OnClick(func() {
				if o.onExport != nil {
					o.onExport(true)
				}
			})
			ui.PrimaryButton("复制 ↵").Disabled(func() bool { o.uiRev.Get(); return o.doc.CropBounds().Empty() }).OnClick(func() {
				if o.onExport != nil {
					o.onExport(false)
				}
			})
		})
	})
}

func (o *overlay) hintText() (string, string) {
	if o.recording {
		if o.dragging {
			return "松开鼠标开始录制", "Esc 取消本次录屏"
		}
		return "拖动选择录制区域", "松开鼠标开始录制 · Esc 取消 · 只录制选区内画面"
	}
	if o.windowMode {
		switch {
		case o.windowBusy:
			return "正在截取窗口…", "完成后会在编辑器中打开"
		case o.windowError != "":
			return "无法截取窗口", o.windowError
		case o.hasHover:
			title := "点击截取「" + o.hovered.App + "」窗口"
			detail := "点击或按 Enter 截取 · W 返回区域选择"
			if o.hovered.Title != "" {
				detail = o.hovered.Title + " · " + detail
			}
			return title, detail
		}
		return "移动鼠标到要截取的应用窗口", "点亮的窗口会被完整截取 · W 返回区域选择 · Esc 取消"
	}
	if o.dragging {
		return "松开鼠标完成框选", "Esc 取消本次截图"
	}
	detail := "松开鼠标后开始标注"
	if o.onWindowModeChanged != nil {
		detail += " · 按 W 截取应用窗口"
	}
	return "拖动选择截图区域", detail
}

func (o *overlay) captureHint() {
	size := ui.Current().Size()
	widthOf := func() float32 {
		w := size.Get().Width
		return max(float32(260), min(float32(620), w-32))
	}
	panel := ui.Row().Key("capture-hint").Style(
		s.Position(s.Absolute), s.Bottom(24), s.Padding(10, 16), s.Gap(12), s.Align(s.Center), s.Radius(28),
		s.Width(widthOf),
		s.Left(func() float32 {
			w := size.Get().Width
			width := widthOf()
			return max(float32(8), (w-width)/2)
		}),
	).PassThrough(func() bool { o.uiRev.Get(); return o.dragging })
	hintMaterial(panel).Children(func() {
		o.hintTextColumn()
		o.hintActions()
	})
}

func (o *overlay) hintTextColumn() {
	ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
		ui.Text(func() string {
			o.uiRev.Get()
			title, _ := o.hintText()
			return title
		}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxLines(1), s.Ellipsis("…"), s.TextColor(func() s.Color {
			o.uiRev.Get()
			if o.windowMode && o.windowError != "" {
				return s.Palette.Danger
			}
			return s.Palette.Text
		}))
		ui.Text(func() string {
			o.uiRev.Get()
			_, detail := o.hintText()
			return detail
		}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Ellipsis("…")).Tooltip(func() string {
			o.uiRev.Get()
			_, detail := o.hintText()
			return detail
		})
	})
}

// hintActions leaves the hint non-interactive while dragging, so the
// release still reaches the canvas.
func (o *overlay) hintActions() {
	ui.Show(func() bool { o.uiRev.Get(); return !o.dragging }, func() {
		ui.Show(func() bool { o.uiRev.Get(); return o.windowMode }, func() { o.windowHintActions() }, func() { o.regionHintActions() })
	})
}

func (o *overlay) windowHintActions() {
	ui.Button("区域选择").Label("返回框选").Tooltip("返回框选 · W").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		o.toggleWindowMode()
	})
	ui.Button("取消").Tooltip("取消截图 · Esc").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		o.onCancel()
	})
}

func (o *overlay) regionHintActions() {
	// The callback is installed before the overlay view is made.
	if o.onRecord != nil {
		ui.Button("录制全屏").Tooltip("录制整个显示器 · ⌘A").Style(s.Radius(16), s.Height(32)).OnClick(func() {
			o.doc.SelectAll()
			o.onRecord(o.doc.Selection)
		})
		ui.Button("取消").Tooltip("取消录屏 · Esc").Style(s.Radius(16), s.Height(32)).OnClick(func() {
			o.onCancel()
		})
		return
	}
	if o.onWindowModeChanged != nil {
		ui.Button("窗口").Label("截取窗口").Tooltip("截取应用窗口 · W").Style(s.Radius(16), s.Height(32)).OnClick(func() {
			o.toggleWindowMode()
		})
	}
	ui.Button("全屏").Label("截取全屏").Tooltip("选择全屏 · ⌘A，Return 确认").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		o.doc.SelectAll()
		o.onEdit()
	})
	ui.Button("取消").Tooltip("取消截图 · Esc").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		o.onCancel()
	})
}
