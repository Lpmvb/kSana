package app

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

// shotEditor keeps geometry in document DIPs. Zoom/pan only alter the
// camera: pointer input is mapped through its inverse before editing.
type shotEditor struct {
	win                                      *mygo.Window
	doc                                      *editor.Document
	bitmap                                   *ui.Bitmap
	checker                                  checkerCache
	opaque                                   bool
	strokes                                  []strokeCache
	draftStroke                              strokeCache
	history                                  editor.History
	tool                                     editor.Tool
	ink                                      color.RGBA
	width                                    float64
	zoom                                     float64
	fit                                      bool
	pan                                      editor.Point
	pointer                                  editor.Point
	sample                                   color.RGBA
	selected                                 int
	dragging, panning, pinned, palette, more bool
	start, last                              editor.Point
	draft                                    *editor.Mark
	text, status                             string
	busy                                     bool
	pngSize                                  pngSizeState
	closed                                   bool
	statusError                              bool
	onStateChanged                           func()
	viewW, viewH                             float64
	onExport                                 func(bool)
	onCopyText                               func(string)
	onPin                                    func(bool)
	onRetake                                 func()
	onClose                                  func()
	uiRev                                    *ui.Signal[int]
	textSig                                  *ui.Signal[string]
	canvas                                   ui.Element
	winW, winH                               float64
}

func newShotEditor(doc *editor.Document) *shotEditor {
	return &shotEditor{doc: doc, bitmap: ui.NewBitmap(doc.Image), opaque: doc.Image.Opaque(), ink: color.RGBA{255, 64, 77, 255}, width: 3,
		fit: true, zoom: 1, selected: -1, sample: color.RGBA{0, 0, 0, 255}, text: "文字", status: ""}
}

func (e *shotEditor) view() {
	c := ui.Current()
	prepareGlass()
	e.uiRev = ui.NewSignal(0)
	e.textSig = ui.NewSignal(e.text)
	ui.Watch(e.textSig.Get, func(v, _ string) { e.text = v })
	size := c.Size()
	e.syncViewSize(float64(size.Peek().Width), float64(size.Peek().Height))
	e.registerShortcuts()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
		e.toolbar()
		ui.Show(func() bool { e.uiRev.Get(); return e.optionsVisible() }, func() { e.optionsBar() })
		e.canvas = e.editorCanvas()
		e.footer()
	})
	ui.Effect(func() {
		sz := size.Get()
		e.syncViewSize(float64(sz.Width), float64(sz.Height))
		e.repaint()
	})
}

func (e *shotEditor) syncViewSize(w, h float64) {
	e.winW, e.winH = w, h
	e.viewW = w
	e.viewH = h - editorToolbarHeight - editorFooterHeight
	if e.optionsVisible() {
		e.viewH -= editorOptionsHeight
	}
}

func (e *shotEditor) relayout() {
	if e.winW == 0 && e.winH == 0 {
		return
	}
	e.syncViewSize(e.winW, e.winH)
}

func (e *shotEditor) repaint() {
	if e.canvas.Valid() {
		e.canvas.Repaint()
	}
}

// publish refreshes chrome bound to uiRev and repaints the canvas.
// Tests that assign fields after the view is mounted call it before the next frame.
func (e *shotEditor) publish() {
	if e.textSig != nil && e.textSig.Peek() != e.text {
		e.textSig.Set(e.text)
	}
	if e.uiRev != nil {
		e.uiRev.Update(func(n int) int { return n + 1 })
	}
	e.repaint()
}

func (e *shotEditor) changed() {
	e.relayout()
	e.publish()
	if e.onStateChanged != nil {
		e.onStateChanged()
	}
}

func (e *shotEditor) registerShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		if e.busy || e.onExport == nil {
			return
		}
		e.onExport(false)
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if e.busy || e.onExport == nil {
			return
		}
		e.onExport(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if !e.busy {
			e.undo()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if !e.busy {
			e.redo()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if e.onClose != nil {
			e.onClose()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if e.onClose != nil {
			e.onClose()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { e.setZoom(1 / 1.25) })
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { e.setZoom(1.25) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() { e.setZoom(1.25) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() {
		e.zoom = 1
		e.fit = false
		e.pan = editor.Point{}
		e.publish()
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if e.tool == editor.Text || e.busy || e.onExport == nil {
			return
		}
		e.onExport(false)
	})
	for _, binding := range []struct {
		k    ui.Key
		tool editor.Tool
	}{{ui.KeyV, editor.Select}, {ui.KeyA, editor.Arrow}, {ui.KeyT, editor.Text},
		{ui.KeyR, editor.Rectangle}, {ui.KeyP, editor.Pencil}, {ui.KeyH, editor.Highlight}, {ui.KeyC, editor.Crop}, {ui.KeyI, editor.Picker}, {ui.KeyE, editor.Eraser}, {ui.KeyM, editor.Measure}} {
		binding := binding
		ui.Shortcut(0, binding.k, func() {
			if e.tool == editor.Text || e.busy {
				return
			}
			e.selectTool(binding.tool)
		})
	}
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if e.tool != editor.Text && !e.busy {
			e.deleteSelected()
		}
	})
	ui.Shortcut(0, ui.KeyDelete, func() {
		if e.tool != editor.Text && !e.busy {
			e.deleteSelected()
		}
	})
}

func (e *shotEditor) docPoint(x, y float32) (editor.Point, float64) {
	dest, z := e.camera(e.viewW, e.viewH)
	return editor.Point{X: (float64(x)-dest.X)/z + e.doc.Selection.X, Y: (float64(y)-dest.Y)/z + e.doc.Selection.Y}, z
}

func (e *shotEditor) editorCanvas() ui.Element {
	area := ui.Box().Key("editor-canvas").Label("编辑画布").AutoFocus().Style(
		style.Grow(1), style.Width(style.Percent(100)),
		style.Cursor(func() style.CursorShape {
			e.uiRev.Get()
			if e.tool == editor.Select {
				return style.CursorGrab
			}
			return style.CursorCrosshair
		}),
	)
	over := false
	area.OnHover(func(in bool) { over = in })
	area.OnPointerMove(func(x, y float32) {
		if e.dragging {
			return
		}
		point, _ := e.docPoint(x, y)
		e.pointer = point
		if over {
			e.sampleAt(point)
			e.publish()
		}
	})
	area.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		point, z := e.docPoint(ev.X, ev.Y)
		e.pointer = point
		switch ev.Kind {
		case ui.PointerPress:
			e.sampleAt(point)
			e.input(point, true, true, z)
		case ui.PointerMove:
			e.sampleAt(point)
			e.input(point, true, true, z)
		case ui.PointerRelease, ui.PointerCancel:
			e.input(point, false, over, z)
		}
	})
	area.Draw(func(p *ui.Painter, r ui.Rect) { e.paintCanvas(p, r, p.Theme()) })
	return area
}

func (e *shotEditor) camera(w, h float64) (editor.Rect, float64) {
	sel := e.doc.Selection
	z := e.zoom
	if e.fit {
		z = min(1, min(max(1, w-96)/max(1, sel.W), max(1, h-96)/max(1, sel.H)))
	}
	z = max(0.05, z)
	return editor.Rect{X: (w-sel.W*z)/2 + e.pan.X, Y: (h-sel.H*z)/2 + e.pan.Y, W: sel.W * z, H: sel.H * z}, z
}

func (e *shotEditor) setZoom(factor float64) {
	_, z := e.camera(e.viewW, e.viewH)
	e.zoom = max(0.1, min(8, z*factor))
	e.fit = false
	e.publish()
}
func (e *shotEditor) undo() {
	if !e.history.Undo(e.doc) {
		return
	}
	e.selected = -1
	e.status = "已撤销"
	e.pngSize.invalidate()
	e.statusError = false
	e.changed()
}
func (e *shotEditor) redo() {
	if !e.history.Redo(e.doc) {
		return
	}
	e.selected = -1
	e.status = "已重做"
	e.pngSize.invalidate()
	e.statusError = false
	e.changed()
}
func (e *shotEditor) deleteSelected() {
	if e.selected < 0 || e.selected >= len(e.doc.Marks) {
		return
	}
	e.history.Record(e.doc)
	i := e.selected
	e.doc.Marks = append(e.doc.Marks[:i:i], e.doc.Marks[i+1:]...)
	e.selected = -1
	e.status = "已删除标注"
	e.pngSize.invalidate()
	e.statusError = false
	e.changed()
}
func (e *shotEditor) sampleHex() string {
	return fmt.Sprintf("#%02X%02X%02X", e.sample.R, e.sample.G, e.sample.B)
}
func (e *shotEditor) sampleAt(p editor.Point) {
	if !e.doc.Selection.Contains(p) {
		return
	}
	x := int(p.X*float64(e.doc.Image.Rect.Dx())/e.doc.Width) + e.doc.Image.Rect.Min.X
	y := int(p.Y*float64(e.doc.Image.Rect.Dy())/e.doc.Height) + e.doc.Image.Rect.Min.Y
	if image.Pt(x, y).In(e.doc.Image.Rect) {
		e.sample = e.doc.Image.RGBAAt(x, y)
	}
}

func (e *shotEditor) input(point editor.Point, held, over bool, z float64) {
	defer e.changed()
	if e.busy {
		return
	}
	if held && !e.dragging {
		e.dragging = true
		e.start = point
		e.last = point
		e.selected = -1
		if !e.doc.Selection.Contains(point) {
			e.panning = true
			return
		}
		switch e.tool {
		case editor.Select:
			for i := len(e.doc.Marks) - 1; i >= 0; i-- {
				r := e.doc.Marks[i].Bounds()
				r.X -= 6 / z
				r.Y -= 6 / z
				r.W += 12 / z
				r.H += 12 / z
				if r.Contains(point) {
					e.selected = i
					e.history.Record(e.doc)
					e.pngSize.invalidate()
					break
				}
			}
			e.panning = e.selected < 0
		case editor.Picker:
			e.ink = e.sample
			e.status = "标注颜色已设为 " + e.sampleHex()
		case editor.Eraser:
			for i := len(e.doc.Marks) - 1; i >= 0; i-- {
				r := e.doc.Marks[i].Bounds()
				r.X -= 5
				r.Y -= 5
				r.W += 10
				r.H += 10
				if r.Contains(point) {
					e.selected = i
					e.deleteSelected()
					break
				}
			}
		case editor.Text:
			if e.text != "" {
				e.history.Record(e.doc)
				e.doc.Marks = append(e.doc.Marks, editor.Mark{Tool: editor.Text, A: point, Text: e.text, Color: e.ink})
				e.pngSize.invalidate()
			}
		default:
			e.draft = &editor.Mark{Tool: e.tool, A: point, B: point, Color: e.ink, Width: e.width}
			if e.tool == editor.Pencil {
				e.draft.Points = []editor.Point{point}
			}
		}
	}
	if held && e.dragging {
		if e.panning {
			e.pan.X += (point.X - e.last.X) * z
			e.pan.Y += (point.Y - e.last.Y) * z
			// Moving the camera changes the inverse transform; the next
			// pointer position is relative to this same document point.
			return
		}
		if e.tool == editor.Select && e.selected >= 0 {
			e.doc.Marks[e.selected].Move(point.X-e.last.X, point.Y-e.last.Y)
		}
		if e.draft != nil {
			s := e.doc.Selection
			point.X = max(s.X, min(point.X, s.X+s.W))
			point.Y = max(s.Y, min(point.Y, s.Y+s.H))
			e.draft.B = point
			if e.tool == editor.Pencil && math.Hypot(point.X-e.last.X, point.Y-e.last.Y) > 0.5/z {
				e.draft.Points = append(e.draft.Points, point)
			}
		}
		e.last = point
	}
	if !held && e.dragging {
		e.dragging = false
		e.panning = false
		if e.draft != nil && (math.Hypot(e.draft.B.X-e.draft.A.X, e.draft.B.Y-e.draft.A.Y) > 1/z || len(e.draft.Points) > 1) {
			e.history.Record(e.doc)
			if e.tool == editor.Crop {
				e.pngSize.invalidate()
				e.doc.Selection = editor.Between(e.draft.A, e.draft.B)
				e.pan = editor.Point{}
				e.fit = true
				e.tool = editor.Select
			} else {
				e.doc.Marks = append(e.doc.Marks, *e.draft)
				e.pngSize.invalidate()
			}
		}
		e.draft = nil
		e.draftStroke = strokeCache{}
	}
	_ = over
}

func (e *shotEditor) paintCanvas(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	dest, z := e.camera(float64(r.W), float64(r.H))
	dest.X += float64(r.X)
	dest.Y += float64(r.Y)
	box := uiRect(dest)
	covered := ui.Rect{}
	if e.opaque {
		covered = box
	}
	e.checker.paint(p, r, t.Dark, covered)
	crop := e.doc.CropBounds()
	p.ImageRegion(e.bitmap, ui.Rect{X: float32(crop.Min.X), Y: float32(crop.Min.Y), W: float32(crop.Dx()), H: float32(crop.Dy())}, box, ui.ImageOptions{})
	mapPoint := func(a editor.Point) editor.Point {
		return editor.Point{X: dest.X + (a.X-e.doc.Selection.X)*z, Y: dest.Y + (a.Y-e.doc.Selection.Y)*z}
	}
	paint := func(m editor.Mark) {
		measure := ""
		if m.Tool == editor.Measure {
			sx := float64(e.doc.Image.Rect.Dx()) / e.doc.Width
			sy := float64(e.doc.Image.Rect.Dy()) / e.doc.Height
			measure = fmt.Sprintf("%.0f px", math.Hypot((m.A.X-m.B.X)*sx, (m.A.Y-m.B.Y)*sy))
		}
		m.A, m.B = mapPoint(m.A), mapPoint(m.B)
		paintMarkAt(p, m, z, measure)
	}
	if cap(e.strokes) < len(e.doc.Marks) {
		e.strokes = append(e.strokes, make([]strokeCache, len(e.doc.Marks)-len(e.strokes))...)
	} else {
		if len(e.strokes) > len(e.doc.Marks) {
			clear(e.strokes[len(e.doc.Marks):])
		}
		e.strokes = e.strokes[:len(e.doc.Marks)]
	}
	p.Clip(box, 0, func() {
		for i, m := range e.doc.Marks {
			if m.Tool == editor.Pencil {
				e.paintPencil(p, m, &e.strokes[i], dest, z)
			} else {
				e.strokes[i] = strokeCache{}
				paint(m)
			}
		}
		if e.draft != nil {
			if e.draft.Tool == editor.Crop {
				a, b := mapPoint(e.draft.A), mapPoint(e.draft.B)
				p.Border(uiRect(editor.Between(a, b)), t.Accent, 1.5, 0)
			} else if e.draft.Tool == editor.Pencil {
				e.paintPencil(p, *e.draft, &e.draftStroke, dest, z)
			} else {
				paint(*e.draft)
			}
		}
	})
	p.Border(box, t.Border, 1, 0)
	if e.selected >= 0 && e.selected < len(e.doc.Marks) {
		bounds := e.doc.Marks[e.selected].Bounds()
		a := mapPoint(editor.Point{X: bounds.X, Y: bounds.Y})
		bounds.X, bounds.Y, bounds.W, bounds.H = a.X, a.Y, bounds.W*z, bounds.H*z
		p.StrokeDashed(uiRect(bounds), t.Accent, 0, 1)
	}
}

const (
	editorToolbarHeight = 64
	editorFooterHeight  = 44
	editorOptionsHeight = 46
)

func (e *shotEditor) optionsVisible() bool {
	return e.more || e.palette || e.styleTool()
}
func (e *shotEditor) styleTool() bool {
	switch e.tool {
	case editor.Arrow, editor.Rectangle, editor.Pencil, editor.Text, editor.Highlight, editor.Measure:
		return true
	}
	return false
}

func toolbarDivider() {
	ui.Box().Style(style.Width(1), style.Height(22), style.Margin(0, 7), style.Background(style.Palette.Border))
}

func (e *shotEditor) toolbar() {
	bar := ui.Current().TitleBar()
	ui.Row().Key("editor-toolbar").Role(ui.RoleToolbar).Label("截图工具栏").DragWindow().Style(
		style.Height(editorToolbarHeight), style.Gap(4), style.Align(style.Center),
		style.Background(func() style.Color { return chromeBackground() }),
		style.Padding(func() style.Edges {
			b := bar.Get()
			return style.Pad(0, 16, 0, max(float32(82), b.Left+12))
		}),
	).Children(func() {
		e.iconButton("undo", "撤销", "撤销 ⌘Z", func() bool { return false }, func() bool { return e.history.CanUndo() && !e.busy }, e.undo)
		e.iconButton("redo", "重做", "重做 ⇧⌘Z", func() bool { return false }, func() bool { return e.history.CanRedo() && !e.busy }, e.redo)
		toolbarDivider()
		for _, item := range []struct {
			tool             editor.Tool
			icon, label, key string
		}{
			{editor.Select, "cursor", "选择", "V"}, {editor.Crop, "crop", "裁切", "C"}, {editor.Arrow, "arrow", "箭头", "A"},
			{editor.Text, "text", "文字", "T"}, {editor.Measure, "measure", "尺寸标注", "M"}, {editor.Rectangle, "rect", "矩形", "R"},
			{editor.Pencil, "pencil", "画笔", "P"}, {editor.Highlight, "highlight", "高亮", "H"},
		} {
			tool := item.tool
			e.iconButton(item.icon, item.label, item.label+" · "+item.key, func() bool { return e.tool == tool }, func() bool { return !e.busy }, func() {
				e.selectTool(tool)
			})
		}
		e.iconButton("more", "更多", "遮挡、橡皮、取色与删除", func() bool { return e.more }, func() bool { return !e.busy }, func() {
			e.more = !e.more
			e.palette = false
			e.changed()
		})
		ui.Spacer()
		e.iconButton("pin", "置顶", "保持编辑窗口置顶", func() bool { return e.pinned }, nil, func() {
			e.pinned = !e.pinned
			if e.onPin != nil {
				e.onPin(e.pinned)
			}
			e.publish()
		})
		e.iconButton("refresh", "重新截图", "重新截图", func() bool { return false }, func() bool { return !e.busy }, func() {
			if e.onRetake != nil {
				e.onRetake()
			}
		})
		toolbarDivider()
		e.iconButton("save", "保存", "保存 PNG · ⌘S", func() bool { return false }, func() bool { return !e.busy }, func() {
			if e.onExport != nil {
				e.onExport(true)
			}
		})
		ui.Box().Style(style.Width(8))
		ui.PrimaryButton(func() string {
			e.uiRev.Get()
			if e.busy {
				return "导出中…"
			}
			return "复制"
		}).Key("copy-image").Label("复制").Tooltip("复制图像并关闭 · ⌘C / Return").Style(style.Height(32), style.Width(86), style.Radius(16)).Disabled(func() bool {
			e.uiRev.Get()
			return e.busy
		}).OnClick(func() {
			if !e.busy && e.onExport != nil {
				e.onExport(false)
			}
		})
	})
}

func (e *shotEditor) footer() {
	ui.Row().Key("editor-status").Style(
		style.Height(editorFooterHeight), style.Padding(0, 16), style.Gap(8), style.Align(style.Center),
		style.Background(func() style.Color { return chromeBackground() }),
	).Children(func() {
		ui.Text(func() string {
			e.uiRev.Get()
			if e.status != "" {
				return e.status
			}
			return e.toolHint()
		}).Style(
			style.FontSize(12), style.Grow(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"),
			style.TextColor(func() style.Color {
				e.uiRev.Get()
				if e.statusError {
					return style.Palette.Danger
				}
				return style.Palette.TextMuted
			}),
		).Tooltip(func() string {
			e.uiRev.Get()
			if e.status != "" {
				return e.status
			}
			return e.toolHint()
		})
		ui.Box().Style(
			style.Width(14), style.Height(14), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Background(func() style.Color {
				e.uiRev.Get()
				return style.RGB(e.sample.R, e.sample.G, e.sample.B)
			}),
		)
		ui.Button(func() string { e.uiRev.Get(); return e.sampleHex() }).Key("copy-color").Label("复制颜色").Tooltip("复制取样颜色").Style(
			style.Height(28), style.Width(84), style.Padding(4, 8), style.FontSize(12), style.Radius(14), style.BorderWidth(1),
			style.Background(func() style.Color { return glassSurface() }),
			style.BorderColor(func() style.Color { return glassBorder() }),
		).OnClick(e.copySampleColor)
		ui.Text(func() string {
			e.uiRev.Get()
			b := e.doc.CropBounds()
			return fmt.Sprintf("%d × %d px", b.Dx(), b.Dy())
		}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		ui.Text(func() string { e.uiRev.Get(); return e.pngSizeLabel() }).Label("PNG 文件大小").Tooltip("PNG 文件大小，与保存时的编码一致").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		toolbarDivider()
		e.iconButton("minus", "缩小", "缩小 · ⌘−", func() bool { return false }, nil, func() { e.setZoom(1 / 1.25) })
		ui.Button(func() string {
			e.uiRev.Get()
			_, z := e.camera(e.viewW, e.viewH)
			return fmt.Sprintf("%.0f%%", z*100)
		}).Key("actual-size").Label("实际大小").Tooltip("实际大小 · ⌘0").Style(
			style.Width(58), style.Height(28), style.Padding(4, 8), style.FontSize(12), style.Radius(14), style.BorderWidth(1),
			style.Background(func() style.Color { return glassSurface() }),
			style.BorderColor(func() style.Color { return glassBorder() }),
		).OnClick(func() {
			e.zoom = 1
			e.fit = false
			e.pan = editor.Point{}
			e.publish()
		})
		e.iconButton("plus", "放大", "放大 · ⌘+", func() bool { return false }, nil, func() { e.setZoom(1.25) })
		e.iconButton("fit", "适应窗口", "适应窗口", func() bool { return e.fit }, nil, func() {
			e.fit = true
			e.pan = editor.Point{}
			e.publish()
		})
	})
}

func (e *shotEditor) copySampleColor() {
	if e.onCopyText == nil {
		return
	}
	e.onCopyText(e.sampleHex())
	e.statusError = false
	e.status = "已复制颜色 " + e.sampleHex()
	e.publish()
}

func (e *shotEditor) selectTool(tool editor.Tool) {
	e.tool = tool
	e.selected = -1
	e.status = ""
	e.statusError = false
	e.changed()
}

func (e *shotEditor) toolHint() string {
	if e.dragging {
		if e.panning {
			return "拖动画布，松开鼠标结束"
		}
		if e.tool == editor.Crop {
			return "松开鼠标完成裁切"
		}
		if e.selected >= 0 {
			return "松开鼠标放置标注"
		}
		return "松开鼠标完成标注"
	}
	switch e.tool {
	case editor.Select:
		if e.selected >= 0 {
			return "拖动移动标注，按 Delete 删除"
		}
		return "点击选择标注，拖动空白处移动画布"
	case editor.Crop:
		return "拖动框选要保留的区域"
	case editor.Arrow:
		return "拖动绘制箭头"
	case editor.Rectangle:
		return "拖动绘制矩形"
	case editor.Pencil:
		return "按住鼠标自由绘制"
	case editor.Highlight:
		return "拖动高亮重点内容"
	case editor.Text:
		return "输入文字后，点击图像放置"
	case editor.Measure:
		return "拖动测量两点距离"
	case editor.Redact:
		return "拖动遮挡敏感内容"
	case editor.Eraser:
		return "点击删除标注"
	case editor.Picker:
		return "点击取样并设为标注颜色"
	}
	return "选择工具开始标注"
}
