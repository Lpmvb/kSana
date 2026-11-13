package app

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"log"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
)

const (
	recordingHUDWidth  = 280
	recordingHUDHeight = 68
	recordingHUDRadius = recordingHUDHeight / 2
)

// recordingHUD is the small floating control shown while a recording is
// counting down, running, saving, or has failed. It is a panel so it stays
// above full-screen apps, and it is excluded from the recording by the
// native content filter.
type recordingHUD struct {
	win          *mygo.Window
	phase        recordingPhase
	started      time.Time
	countdownEnd time.Time
	message      string
	onStop       func()
	onClose      func()

	display  mygo.Display
	x, y     int
	backdrop *ui.Bitmap
}

func newRecordingHUD(display mygo.Display, onStop, onClose func()) *recordingHUD {
	h := &recordingHUD{phase: recorderStarting, onStop: onStop, onClose: onClose}
	area := display.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = display.Bounds
	}
	x := area.X + area.Width - recordingHUDWidth - 16
	y := area.Y + 12
	h.display, h.x, h.y = display, x, y
	if img := captureHUDBackdrop(display, x, y); img != nil {
		h.backdrop = ui.NewBitmap(img)
	}
	h.win = mygo.NewWindow(mygo.WindowOptions{
		Title: "kSana 录屏", X: x, Y: y, Width: recordingHUDWidth, Height: recordingHUDHeight,
		Hidden: true, Panel: true, Frameless: true, Transparent: true, AlwaysOnTop: true, CornerRadius: recordingHUDRadius,
		DisableResize: true, DisableMove: true, DisableMinimize: true, DisableMaximize: true,
		DisableClose: true, DisableFullScreen: true, DisableShadow: true, Content: ui.View(h.view),
	})
	capture.ConfigurePrivateWindow(h.win.NativeHandle())
	return h
}

func (h *recordingHUD) show() {
	if h == nil || h.win == nil {
		return
	}
	h.win.ShowInactive()
	h.win.Update(func() {})
}

func (h *recordingHUD) close() {
	if h == nil || h.win == nil {
		return
	}
	h.win.Close()
	h.win = nil
}

func (h *recordingHUD) update() {
	if h == nil || h.win == nil {
		return
	}
	h.win.Update(func() {})
}

func (h *recordingHUD) view(c *ui.Context) {
	if h == nil {
		return
	}
	c.Root().Background(ui.Transparent)
	now := c.Now()
	if h.phase == recorderCounting || h.phase == recorderRecording {
		c.After(time.Second)
	}
	t := c.Theme()
	root := ui.Box(c).Width(recordingHUDWidth).Height(recordingHUDHeight).Radius(recordingHUDRadius).Clip()
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		if h.backdrop == nil {
			return
		}
		w, hh := h.backdrop.Size()
		p.ImageRegion(h.backdrop, ui.Rect{W: float32(w), H: float32(hh)}, r, ui.ImageOptions{})
	})
	root.Children(func() {
		row := ui.Row(c).Width(recordingHUDWidth).Height(recordingHUDHeight).Padding(11, 14).Gap(12).
			AlignItems(ui.Center).Border(1, glassBorder(c)).Radius(recordingHUDRadius).Label("录屏控制条")
		if h.backdrop != nil {
			row = row.Material(glass.Glass{Style: glass.Regular})
		} else {
			row = row.Background(glassSurface(c))
		}
		row.Children(func() {
			switch h.phase {
			case recorderCounting:
				remaining := int(math.Ceil(h.countdownEnd.Sub(now).Seconds()))
				if remaining < 1 {
					remaining = 1
				}
				ui.Text(c, fmt.Sprintf("%d", remaining)).FontSize(26).Bold().TextColor(t.Text).Width(28)
				ui.Column(c).Width(130).Gap(2).Children(func() {
					ui.Text(c, "秒后开始录屏").FontSize(13).Bold().TextColor(t.Text).MaxLines(1)
					ui.Text(c, "切换到要演示的内容").FontSize(11).TextColor(t.TextMuted).MaxLines(1)
				})
				if ui.Button(c, "取消").Radius(14).Height(30).Clicked() && h.onStop != nil {
					h.onStop()
				}
			case recorderStarting:
				ui.Box(c).Width(10).Height(10).Radius(5).Background(t.TextMuted)
				title, detail := "正在开始录屏…", "准备屏幕采集"
				if h.message != "" {
					title, detail = h.message, "完成后会停止并保存"
				}
				ui.Column(c).Width(150).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(13).Bold().TextColor(t.Text).MaxLines(1)
					ui.Text(c, detail).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
				})
				if h.message == "" {
					if ui.Button(c, "取消").Radius(14).Height(30).Clicked() && h.onStop != nil {
						h.onStop()
					}
				} else {
					ui.Button(c, "停止中…").Disabled(true).Radius(14).Height(30)
				}
			case recorderRecording:
				ui.Box(c).Width(10).Height(10).Radius(5).Background(t.Danger)
				ui.Column(c).Width(160).Gap(2).Children(func() {
					ui.Text(c, formatElapsed(now.Sub(h.started))).FontSize(17).Bold().TextColor(t.Text).MaxLines(1)
					ui.Text(c, "正在录制 · 点击停止并保存").FontSize(11).TextColor(t.TextMuted).MaxLines(1)
				})
				if ui.Button(c, "停止").TextColor(t.Danger).Radius(14).Height(30).Tooltip("停止并保存").
					Clicked() && h.onStop != nil {
					h.onStop()
				}
			case recorderSaving:
				ui.Box(c).Width(10).Height(10).Radius(5).Background(t.TextMuted)
				ui.Column(c).Width(160).Gap(2).Children(func() {
					ui.Text(c, "正在保存…").FontSize(13).Bold().TextColor(t.Text).MaxLines(1)
					ui.Text(c, "正在完成 MP4 写入").FontSize(11).TextColor(t.TextMuted).MaxLines(1)
				})
				ui.Button(c, "停止").Disabled(true).Radius(14).Height(30)
			case recorderFailed:
				ui.Box(c).Width(10).Height(10).Radius(5).Background(t.Danger)
				ui.Column(c).Width(160).Gap(2).Children(func() {
					ui.Text(c, "录屏未保存").FontSize(13).Bold().TextColor(t.Text).MaxLines(1)
					message := h.message
					if message == "" {
						message = "请重试"
					}
					ui.Text(c, message).FontSize(11).TextColor(t.Danger).MaxLines(2).Ellipsis("…").Tooltip(message)
				})
				if ui.Button(c, "关闭").Radius(14).Height(30).Clicked() && h.onClose != nil {
					h.onClose()
				}
			}
		})
	})
}

// captureHUDBackdrop captures the desktop under the HUD before the HUD or a
// recording stream exists, so the glass material has the same backdrop as the
// screenshot hint. It runs synchronously; an 8s native timeout is the worst
// case, and a failure falls back to the theme surface.
func captureHUDBackdrop(display mygo.Display, x, y int) *image.RGBA {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	img, err := capture.Display(ctx, uint32(display.ID))
	if err != nil {
		log.Printf("HUD backdrop capture failed: display=%d bounds=%+v err=%v", display.ID, display.Bounds, err)
		return nil
	}
	backdrop := cropHUDBackdrop(img, display, x, y)
	if backdrop == nil {
		log.Printf("HUD backdrop crop empty: image=%v display=%+v at=%d,%d", img.Bounds(), display.Bounds, x, y)
	}
	return backdrop
}

func cropHUDBackdrop(img *image.RGBA, display mygo.Display, x, y int) *image.RGBA {
	if img == nil || display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
		return nil
	}
	scale := display.ScaleFactor
	if scale <= 0 {
		scale = float64(img.Bounds().Dx()) / float64(display.Bounds.Width)
	}
	left := float64(x-display.Bounds.X) * scale
	top := float64(y-display.Bounds.Y) * scale
	right := left + float64(recordingHUDWidth)*scale
	bottom := top + float64(recordingHUDHeight)*scale
	rect := image.Rect(int(math.Round(left)), int(math.Round(top)), int(math.Round(right)), int(math.Round(bottom))).Intersect(img.Bounds())
	if rect.Empty() {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), img, rect.Min, draw.Src)
	return dst
}

func formatElapsed(d time.Duration) string {
	seconds := int(d / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}
