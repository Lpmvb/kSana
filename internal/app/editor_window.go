package app

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

// shotEditor keeps geometry in document DIPs. Zoom/pan only alter the
// camera: pointer input is mapped through its inverse before editing.
type shotEditor struct {
	win                                      *mygo.Window
	doc                                      *editor.Document
	bitmap                                   *ui.Bitmap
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
	viewW, viewH                             float64
	onExport                                 func(bool)
	onCopyText                               func(string)
	onPin                                    func(bool)
	onRetake                                 func()
	onClose                                  func()
}

func newShotEditor(doc *editor.Document) *shotEditor {
	return &shotEditor{doc: doc, bitmap: ui.NewBitmap(doc.Image), ink: color.RGBA{255, 64, 77, 255}, width: 3,
		fit: true, zoom: 1, selected: -1, sample: color.RGBA{0, 0, 0, 255}, text: "文字", status: "拖动标注 · V 选择 · A 箭头 · T 文字 · ⌘C 复制"}
}

func (e *shotEditor) view(c *ui.Context) {
	t := c.Theme()
	cw, ch := c.Size()
	e.viewW = float64(cw)
	e.viewH = float64(ch) - 64 - 30
	if e.tool == editor.Text || e.palette || e.more {
		e.viewH -= 46
	}
	if c.Shortcut(ui.Cmd, ui.KeyC) && e.onExport != nil {
		e.onExport(false)
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) && e.onExport != nil {
		e.onExport(true)
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		e.undo()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) {
		e.redo()
	}
	if (c.Shortcut(ui.Cmd, ui.KeyW) || c.Shortcut(0, ui.KeyEscape)) && e.onClose != nil {
		e.onClose()
		return
	}
	if e.tool != editor.Text {
		if c.Shortcut(0, ui.KeyEnter) && e.onExport != nil {
			e.onExport(false)
		}
		for _, s := range []struct {
			k    ui.Key
			tool editor.Tool
		}{{ui.KeyV, editor.Select}, {ui.KeyA, editor.Arrow}, {ui.KeyT, editor.Text},
			{ui.KeyR, editor.Rectangle}, {ui.KeyP, editor.Pencil}, {ui.KeyH, editor.Highlight}, {ui.KeyC, editor.Crop}, {ui.KeyI, editor.Picker}, {ui.KeyE, editor.Eraser}, {ui.KeyM, editor.Measure}} {
			if c.Shortcut(0, s.k) {
				e.tool = s.tool
			}
		}
		if c.Shortcut(0, ui.KeyTab) && e.onCopyText != nil {
			e.onCopyText(e.sampleHex())
			e.status = "已复制颜色 " + e.sampleHex()
		}
		if c.Shortcut(0, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete) {
			e.deleteSelected()
		}
	}
	ui.Column(c).Fill().Gap(0).Children(func() {
		e.toolbar(c)
		if e.tool == editor.Text || e.palette || e.more {
			e.optionsBar(c)
		}
		area := ui.Box(c.Key("editor-canvas")).Grow(1).WidthPercent(100).Label("编辑画布").Cursor(ui.CursorCrosshair)
		if e.tool == editor.Select {
			area.Cursor(ui.CursorGrab)
		}
		x, y, over := area.PointerPosition()
		_, _, held := area.Dragged()
		// Previous layout is stable during input; on resize, use the new
		// view's size rather than retaining a stale transform.
		cw, ch := c.Size()
		e.viewW = float64(cw)
		e.viewH = float64(ch) - 64 - 30
		if e.tool == editor.Text || e.palette || e.more {
			e.viewH -= 46
		}
		dest, z := e.camera(e.viewW, e.viewH)
		point := editor.Point{X: (float64(x)-dest.X)/z + e.doc.Selection.X, Y: (float64(y)-dest.Y)/z + e.doc.Selection.Y}
		e.pointer = point
		if over {
			e.sampleAt(point)
		}
		e.input(point, held, over, z)
		area.Draw(func(p *ui.Painter, r ui.Rect) { e.paintCanvas(p, r, t) })
		ui.Row(c).Height(30).Padding(0, 16).AlignItems(ui.Center).Background(t.Background).Children(func() {
			ui.Text(c, e.status).FontSize(11).TextColor(t.TextMuted).Grow(1)
			ui.Textf(c, "%d × %d px", e.doc.CropBounds().Dx(), e.doc.CropBounds().Dy()).FontSize(11).TextColor(t.TextMuted)
		})
	})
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
}
func (e *shotEditor) undo() { e.history.Undo(e.doc); e.selected = -1; e.status = "已撤销" }
func (e *shotEditor) redo() { e.history.Redo(e.doc); e.selected = -1; e.status = "已重做" }
func (e *shotEditor) deleteSelected() {
	if e.selected < 0 || e.selected >= len(e.doc.Marks) {
		return
	}
	e.history.Record(e.doc)
	i := e.selected
	e.doc.Marks = append(e.doc.Marks[:i:i], e.doc.Marks[i+1:]...)
	e.selected = -1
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
				e.doc.Selection = editor.Between(e.draft.A, e.draft.B)
				e.pan = editor.Point{}
				e.fit = true
				e.tool = editor.Select
			} else {
				e.doc.Marks = append(e.doc.Marks, *e.draft)
			}
		}
		e.draft = nil
	}
	_ = over
}

func (e *shotEditor) paintCanvas(p *ui.Painter, r ui.Rect, t *ui.Theme) {
	first, second := ui.RGB(255, 255, 255), ui.RGB(244, 245, 247)
	if t.Dark {
		first, second = ui.RGB(40, 42, 46), ui.RGB(45, 47, 52)
	}
	p.Fill(r, first, 0)
	const tile float32 = 12
	// One retained view, no bitmap regeneration for the checkerboard.
	for y := float32(0); y < r.H; y += tile {
		for x := float32(0); x < r.W; x += tile {
			if (int(x/tile)+int(y/tile))%2 == 0 {
				p.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: min(tile, r.W-x), H: min(tile, r.H-y)}, second, 0)
			}
		}
	}
	dest, z := e.camera(float64(r.W), float64(r.H))
	dest.X += float64(r.X)
	dest.Y += float64(r.Y)
	box := uiRect(dest)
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
		points := make([]editor.Point, len(m.Points))
		for i, a := range m.Points {
			points[i] = mapPoint(a)
		}
		m.Points = points
		paintMarkAt(p, m, z, measure)
	}
	p.Clip(box, 0, func() {
		for _, m := range e.doc.Marks {
			paint(m)
		}
		if e.draft != nil {
			if e.draft.Tool == editor.Crop {
				a, b := mapPoint(e.draft.A), mapPoint(e.draft.B)
				p.Stroke(uiRect(editor.Between(a, b)), t.Accent, 0, 1.5)
			} else {
				paint(*e.draft)
			}
		}
	})
	p.Stroke(box, t.Border, 0, 1)
	if e.selected >= 0 && e.selected < len(e.doc.Marks) {
		bounds := e.doc.Marks[e.selected].Bounds()
		a := mapPoint(editor.Point{X: bounds.X, Y: bounds.Y})
		bounds.X, bounds.Y, bounds.W, bounds.H = a.X, a.Y, bounds.W*z, bounds.H*z
		p.StrokeDashed(uiRect(bounds), t.Accent, 0, 1)
	}
}

func (e *shotEditor) toolbar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	ui.Row(c.Key("editor-toolbar")).Height(64).Padding(0, 16, 0, max(82, bar.Left+12)).Gap(3).AlignItems(ui.Center).Background(t.Background).DragWindow().Children(func() {
		if iconButton(c, "copy", "复制", "复制图像 ⌘C", false) && e.onExport != nil {
			e.onExport(false)
		}
		if iconButton(c, "save", "保存", "保存 PNG ⌘S", false) && e.onExport != nil {
			e.onExport(true)
		}
		if iconButton(c, "pin", "置顶", "置顶编辑窗口", e.pinned) {
			e.pinned = !e.pinned
			if e.onPin != nil {
				e.onPin(e.pinned)
			}
		}
		ui.Box(c).Size(1, 28).Margin(0, 7).Background(t.Border)
		for _, item := range []struct {
			tool             editor.Tool
			icon, label, key string
		}{
			{editor.Select, "cursor", "选择", "V"}, {editor.Crop, "crop", "裁切", "C"}, {editor.Arrow, "arrow", "箭头", "A"},
			{editor.Text, "text", "文字", "T"}, {editor.Measure, "measure", "尺寸标注", "M"}, {editor.Rectangle, "rect", "矩形", "R"},
			{editor.Pencil, "pencil", "画笔", "P"}, {editor.Highlight, "highlight", "高亮", "H"},
		} {
			if iconButton(c, item.icon, item.label, item.label+" "+item.key, e.tool == item.tool) {
				e.tool = item.tool
				e.selected = -1
			}
		}
		if iconButton(c, "more", "更多", "遮挡、橡皮与取色", e.more) {
			e.more = !e.more
			e.palette = false
		}
		ui.Spacer(c)
		ui.Box(c).Size(1, 28).Margin(0, 5).Background(t.Border)
		if iconButton(c, "refresh", "重新截图", "重新截图", false) && e.onRetake != nil {
			e.onRetake()
		}
		sample := ui.Color{R: e.sample.R, G: e.sample.G, B: e.sample.B, A: 255}
		ui.Box(c).Size(25, 25).Radius(13).Background(sample).Border(1, t.Border).Margin(0, 8)
		ui.Column(c).Width(96).Gap(2).Children(func() {
			ui.Text(c, e.sampleHex()).FontSize(14).Bold()
			ui.Text(c, "Tab 复制颜色").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Box(c).Size(1, 30).Background(t.Border).Margin(0, 8)
		ui.Column(c).Width(96).Gap(2).Children(func() {
			ui.Textf(c, "%.0f×%.0f pt", e.doc.Selection.W, e.doc.Selection.H).FontSize(14).Bold()
			ui.Text(c, "图像尺寸").FontSize(11).TextColor(t.TextMuted)
		})
		ui.Box(c).Size(1, 30).Background(t.Border).Margin(0, 6)
		_, z := e.camera(e.viewW, e.viewH)
		ui.Column(c).Width(58).Gap(2).Children(func() {
			ui.Textf(c, "%.0f%%", z*100).FontSize(14).Bold()
			ui.Text(c, "缩放").FontSize(11).TextColor(t.TextMuted)
		})
		if iconButton(c, "minus", "缩小", "缩小", false) {
			e.setZoom(1 / 1.25)
		}
		if iconButton(c, "plus", "放大", "放大", false) {
			e.setZoom(1.25)
		}
		if iconButton(c, "fit", "适应窗口", "适应窗口", false) {
			e.fit = true
			e.pan = editor.Point{}
		}
	})
}

func (e *shotEditor) optionsBar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c.Key("tool-options")).Height(46).Padding(0, 20).Gap(8).AlignItems(ui.Center).Background(t.Surface).Children(func() {
		if e.more {
			for _, item := range []struct {
				tool        editor.Tool
				icon, label string
			}{{editor.Redact, "redact", "遮挡"}, {editor.Eraser, "eraser", "橡皮"}, {editor.Picker, "picker", "取色"}} {
				if iconButton(c, item.icon, item.label, item.label, e.tool == item.tool) {
					e.tool = item.tool
					e.more = false
				}
			}
			if iconButton(c, "undo", "撤销", "撤销 ⌘Z", false) {
				e.undo()
			}
			if iconButton(c, "redo", "重做", "重做 ⇧⌘Z", false) {
				e.redo()
			}
			if iconButton(c, "trash", "删除标注", "删除选中标注", false) {
				e.deleteSelected()
			}
		}
		if e.tool == editor.Text {
			ui.TextInput(c.Key("editor-text"), &e.text).Label("标注文字").Width(240).Placeholder("文字内容，点击图像放置")
		}
		if ui.Button(c, "标注颜色").Clicked() {
			e.palette = !e.palette
			e.more = false
		}
		if e.palette {
			for i, ink := range []color.RGBA{{255, 64, 77, 255}, {255, 194, 40, 255}, {38, 167, 102, 255}, {45, 119, 237, 255}, {151, 89, 214, 255}, {0, 0, 0, 255}, {255, 255, 255, 255}} {
				swatch := ui.Button(c.Key(fmt.Sprintf("ink-%d", i)), "").Label(fmt.Sprintf("颜色 %d", i)).Size(24, 24).
					Background(ui.Color{R: ink.R, G: ink.G, B: ink.B, A: 255}).Radius(12)
				if swatch.Clicked() {
					e.ink = ink
				}
			}
		}
		if ui.Button(c, fmt.Sprintf("线宽 %.0f", e.width)).Clicked() {
			e.width += 2
			if e.width > 9 {
				e.width = 1
			}
		}
		ui.Spacer(c)
		ui.Text(c, "颜色与线宽仅影响新标注").FontSize(11).TextColor(t.TextMuted)
	})
}
