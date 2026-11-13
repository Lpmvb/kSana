package app

import (
	"context"
	"fmt"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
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
}

func (o *overlay) view(c *ui.Context) {
	o.glassHints = allowsGlass(c)
	if o.handleKeys(c) {
		return
	}
	ui.Box(c).Fill().Children(func() {
		if o.windowMode {
			o.windowCanvas(c)
			return
		}
		o.regionCanvas(c)
	})
}

// handleKeys routes the frame's shortcuts by mode. It reports whether the
// key already completed the frame, as canceling or exporting does.
func (o *overlay) handleKeys(c *ui.Context) bool {
	if c.Shortcut(0, ui.KeyEscape) {
		o.onCancel()
		return true
	}
	if o.onWindowModeChanged != nil && !o.windowBusy && c.Shortcut(0, ui.KeyW) {
		o.toggleWindowMode()
	}
	if o.windowMode {
		return o.windowKeys(c)
	}
	return o.regionKeys(c)
}

func (o *overlay) windowKeys(c *ui.Context) bool {
	// Enter or Command-C takes the highlighted window, as a click does.
	if o.hasHover && !o.windowBusy && (c.Shortcut(0, ui.KeyEnter) || c.Shortcut(ui.Cmd, ui.KeyC)) {
		o.requestWindow()
		return true
	}
	return false
}

func (o *overlay) regionKeys(c *ui.Context) bool {
	if o.onRecord != nil {
		if c.Shortcut(ui.Cmd, ui.KeyA) {
			o.doc.SelectAll()
			o.tool = editor.Select
		}
		if c.Shortcut(0, ui.KeyEnter) || c.Shortcut(ui.Cmd, ui.KeyC) {
			if o.doc.CropBounds().Empty() {
				o.doc.SelectAll()
			}
			o.onRecord(o.doc.Selection)
			return true
		}
		if c.Shortcut(0, ui.KeySpace) {
			o.magnify = !o.magnify
		}
		return false
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		o.doc.Undo()
	}
	if c.Shortcut(ui.Cmd, ui.KeyA) {
		o.doc.SelectAll()
		o.tool = editor.Select
	}
	if c.Shortcut(0, ui.KeyEnter) || c.Shortcut(ui.Cmd, ui.KeyC) {
		if o.onEdit != nil {
			o.onEdit()
			return true
		}
		o.onExport(false)
		return true
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		o.onExport(true)
		return true
	}
	if c.Shortcut(0, ui.KeySpace) {
		o.magnify = !o.magnify
	}
	return false
}

func (o *overlay) windowCanvas(c *ui.Context) {
	canvas := ui.Box(c.Key("canvas")).Fill().Cursor(ui.CursorPointer).Label("截图画布")
	x, y, _ := canvas.PointerPosition()
	o.pointer = o.doc.Clamp(editor.Point{X: float64(x), Y: float64(y)})
	o.updateHover(x, y)
	if canvas.Clicked() && !o.windowBusy && o.hasHover {
		o.requestWindow()
	}
	canvas.Draw(func(p *ui.Painter, r ui.Rect) { o.paintWindow(p, r) })
	if o.onEdit != nil && !o.recording {
		o.captureHint(c)
	}
}

func (o *overlay) regionCanvas(c *ui.Context) {
	canvas := ui.Box(c.Key("canvas")).Fill().Cursor(ui.CursorCrosshair).Label("截图画布")
	x, y, over := canvas.PointerPosition()
	o.pointer = o.doc.Clamp(editor.Point{X: float64(x), Y: float64(y)})
	_, _, held := canvas.Dragged()
	if o.updateRegion(held) {
		return
	}
	canvas.Draw(func(p *ui.Painter, r ui.Rect) { o.paint(p, r, over) })
	if !o.dragging && o.onEdit == nil && !o.recording {
		o.toolbar(c)
	}
	if o.onEdit != nil || o.onRecord != nil {
		o.captureHint(c)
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
func dimOutside(p *ui.Painter, r, inner ui.Rect, shade ui.Color) {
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
	shade := ui.RGBA(0, 0, 0, 0.42)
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
	p.Stroke(vis, ui.RGB(255, 255, 255), 10, 2)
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
		p.Stroke(badge, p.Theme().Border, 14, 1)
	}
	p.Text(x+12, y+6, label, 12, p.Theme().Text)
}

var markColor = ui.RGB(255, 64, 77)

func (o *overlay) paint(p *ui.Painter, r ui.Rect, over bool) {
	if o.windowMode {
		o.paintWindow(p, r)
		return
	}
	p.Image(o.bitmap, r, ui.FillBox)
	shade := ui.RGBA(0, 0, 0, 0.48)
	if !o.paintSelection(p, r, shade) {
		p.Fill(r, shade, 0)
	}
	o.paintPointer(p, r, over)
}

// paintSelection draws the selected region and its annotations, reporting
// whether there was a region to draw.
func (o *overlay) paintSelection(p *ui.Painter, r ui.Rect, shade ui.Color) bool {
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
	p.Stroke(sel, ui.RGB(255, 255, 255), 0, 1)
	crop := o.doc.CropBounds()
	o.paintSizeBadge(p, r, sel, fmt.Sprintf("%d × %d px", crop.Dx(), crop.Dy()), 152)
	return true
}

func (o *overlay) paintPointer(p *ui.Painter, r ui.Rect, over bool) {
	if !over || o.tool != editor.Select || o.dragging {
		return
	}
	x, y := float32(o.pointer.X), float32(o.pointer.Y)
	p.Line(x, 0, x, r.H, 0.5, ui.RGBA(255, 255, 255, 0.6))
	p.Line(0, y, r.W, y, 0.5, ui.RGBA(255, 255, 255, 0.6))
	if o.magnify {
		o.paintMagnifier(p, r, x, y)
	}
}

func paintMark(p *ui.Painter, m editor.Mark) {
	paintMarkAt(p, m, 1, "")
}

func paintMarkAt(p *ui.Painter, m editor.Mark, z float64, measurement string) {
	a, b := m.A, m.B
	ink := m.Ink()
	markColor := ui.Color{R: ink.R, G: ink.G, B: ink.B, A: ink.A}
	width := float32(m.Stroke() * z)
	switch m.Tool {
	case editor.Rectangle:
		p.Stroke(uiRect(editor.Between(a, b)), markColor, 0, width)
	case editor.Redact:
		p.Fill(uiRect(editor.Between(a, b)), ui.RGB(0, 0, 0), 0)
	case editor.Arrow:
		strokeLine(p, a, b, width, markColor)
		for _, e := range editor.ArrowHead(a, b, 14*z) {
			strokeLine(p, b, e, width, markColor)
		}
	case editor.Text:
		p.Text(float32(a.X), float32(a.Y), m.Text, float32(20*z), markColor)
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
		p.Text(float32((a.X+b.X)/2), float32((a.Y+b.Y)/2-24*z), measurement, float32(14*z), markColor)
	}
}

func strokeLine(p *ui.Painter, a, b editor.Point, width float32, ink ui.Color) {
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
	p.Stroke(dest, ui.RGB(255, 255, 255), 0, 2)
	p.Line(dx+size/2, dy, dx+size/2, dy+size, 1, markColor)
	p.Line(dx, dy+size/2, dx+size, dy+size/2, 1, markColor)
}

func (o *overlay) toolbar(c *ui.Context) {
	valid := !o.doc.CropBounds().Empty()
	width := float32(min(o.doc.Width-24, 640))
	left := max(12, min(float32(o.doc.Selection.X), float32(o.doc.Width)-width-12))
	top := float32(o.doc.Selection.Y+o.doc.Selection.H) + 12
	height := float32(100)
	if o.tool == editor.Text {
		height = 142
	}
	if !valid || top+height > float32(o.doc.Height)-12 {
		top = max(12, float32(o.doc.Selection.Y)-height-12)
	}
	ui.Column(c.Key("toolbar")).Absolute().Left(left).Top(top).Width(width).Padding(10).Gap(8).
		Background(ui.RGB(27, 31, 41)).Radius(12).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			for _, item := range []struct {
				tool editor.Tool
				name string
			}{
				{editor.Select, "框选"}, {editor.Rectangle, "矩形"}, {editor.Arrow, "箭头"}, {editor.Redact, "遮挡"}, {editor.Text, "文字"},
			} {
				name := item.name
				if o.tool == item.tool {
					name = "• " + name
				}
				if ui.Button(c.Key(item.name), name).Disabled(item.tool != editor.Select && !valid).Clicked() {
					o.tool = item.tool
				}
			}
			if ui.Button(c, "撤销").Disabled(len(o.doc.Marks) == 0).Clicked() {
				o.doc.Undo()
			}
			ui.Spacer(c)
			if ui.Button(c, "取消").Clicked() {
				o.onCancel()
			}
		})
		if o.tool == editor.Text {
			ui.TextInput(c.Key("annotation-text"), &o.text).Placeholder("输入文字，再点击选区放置").WidthPercent(100)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "空格 放大镜 · ⌘A 全屏").FontSize(11).TextColor(ui.RGB(185, 192, 206)).Grow(1)
			if ui.Button(c, "保存 ⌘S").Disabled(!valid).Clicked() {
				o.onExport(true)
			}
			if ui.PrimaryButton(c, "复制 ↵").Disabled(!valid).Clicked() {
				o.onExport(false)
			}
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

func (o *overlay) captureHint(c *ui.Context) {
	w, _ := c.Size()
	width := max(float32(260), min(float32(620), w-32))
	panel := ui.Row(c.Key("capture-hint")).Absolute().Bottom(24).Left(max(8, (w-width)/2)).Width(width).Padding(10, 16).Gap(12).AlignItems(ui.Center).Radius(28)
	if o.dragging {
		panel.PassThrough()
	}
	hintMaterial(c, panel).Children(func() {
		o.hintTextColumn(c)
		o.hintActions(c)
	})
}

func (o *overlay) hintTextColumn(c *ui.Context) {
	title, detail := o.hintText()
	titleInk := c.Theme().Text
	if o.windowMode && o.windowError != "" {
		titleInk = c.Theme().Danger
	}
	ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
		ui.Text(c, title).FontSize(13).Bold().TextColor(titleInk).MaxLines(1).Ellipsis("…")
		ui.Text(c, detail).FontSize(12).TextColor(c.Theme().TextMuted).MaxLines(1).Ellipsis("…").Tooltip(detail)
	})
}

// hintActions leaves the hint non-interactive while dragging, so the
// release still reaches the canvas.
func (o *overlay) hintActions(c *ui.Context) {
	if o.dragging {
		return
	}
	if o.windowMode {
		o.windowHintActions(c)
		return
	}
	o.regionHintActions(c)
}

func (o *overlay) windowHintActions(c *ui.Context) {
	if ui.Button(c, "区域选择").Label("返回框选").Tooltip("返回框选 · W").Radius(16).Height(32).Clicked() {
		o.toggleWindowMode()
	}
	if ui.Button(c, "取消").Tooltip("取消截图 · Esc").Radius(16).Height(32).Clicked() {
		o.onCancel()
	}
}

func (o *overlay) regionHintActions(c *ui.Context) {
	if o.onRecord != nil {
		if ui.Button(c, "录制全屏").Tooltip("录制整个显示器 · ⌘A").Radius(16).Height(32).Clicked() {
			o.doc.SelectAll()
			o.onRecord(o.doc.Selection)
		}
		if ui.Button(c, "取消").Tooltip("取消录屏 · Esc").Radius(16).Height(32).Clicked() {
			o.onCancel()
		}
		return
	}
	if o.onWindowModeChanged != nil {
		if ui.Button(c, "窗口").Label("截取窗口").Tooltip("截取应用窗口 · W").Radius(16).Height(32).Clicked() {
			o.toggleWindowMode()
		}
	}
	if ui.Button(c, "全屏").Label("截取全屏").Tooltip("选择全屏 · ⌘A，Return 确认").Radius(16).Height(32).Clicked() {
		o.doc.SelectAll()
		o.onEdit()
	}
	if ui.Button(c, "取消").Tooltip("取消截图 · Esc").Radius(16).Height(32).Clicked() {
		o.onCancel()
	}
}
