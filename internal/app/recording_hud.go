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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/capture"
)

const (
	recordingHUDWidth  = 280
	recordingHUDHeight = 52
	// Same radius as the screenshot hint panel in overlay.go.
	recordingHUDRadius = 28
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
	uiRev    *ui.Signal[int]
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
	h.publish()
}

func (h *recordingHUD) close() {
	if h == nil || h.win == nil {
		return
	}
	h.win.Close()
	h.win = nil
}

func (h *recordingHUD) update() {
	h.publish()
}

func (h *recordingHUD) publish() {
	if h == nil {
		return
	}
	if h.win != nil {
		h.win.Update(func() {
			if h.uiRev != nil {
				h.uiRev.Update(func(n int) int { return n + 1 })
			}
		})
		return
	}
	if h.uiRev != nil {
		h.uiRev.Update(func(n int) int { return n + 1 })
	}
}

func (h *recordingHUD) view() {
	if h == nil {
		return
	}
	c := ui.Current()
	h.uiRev = ui.NewSignal(0)
	c.Root().Style(s.Background(s.Transparent))
	ui.Effect(func() {
		_ = h.uiRev.Get()
		if h.phase != recorderCounting && h.phase != recorderRecording {
			return
		}
		cancel := c.After(time.Second, func() {
			h.publish()
		})
		ui.OnCleanup(cancel)
	})

	root := ui.Box().Style(s.Width(recordingHUDWidth), s.Height(recordingHUDHeight), s.Radius(recordingHUDRadius), s.Overflow(s.Clip))
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		if h.backdrop == nil {
			return
		}
		w, hh := h.backdrop.Size()
		p.ImageRegion(h.backdrop, ui.Rect{W: float32(w), H: float32(hh)}, r, ui.ImageOptions{})
	})
	root.Children(func() {
		row := ui.Row().Style(
			s.Width(recordingHUDWidth), s.Height(recordingHUDHeight), s.Padding(10, 16), s.Gap(12),
			s.Align(s.Center), s.Radius(recordingHUDRadius),
		).Label("录屏控制条")
		if h.backdrop != nil {
			hintMaterial(row)
		} else {
			row.Style(s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		}
		row.Children(func() {
			ui.Show(func() bool { h.uiRev.Get(); return h.phase == recorderCounting }, h.countdownBody)
			ui.Show(func() bool { h.uiRev.Get(); return h.phase == recorderStarting }, h.startingBody)
			ui.Show(func() bool { h.uiRev.Get(); return h.phase == recorderRecording }, h.recordingBody)
			ui.Show(func() bool { h.uiRev.Get(); return h.phase == recorderSaving }, h.savingBody)
			ui.Show(func() bool { h.uiRev.Get(); return h.phase == recorderFailed }, h.failedBody)
		})
	})
}

func (h *recordingHUD) countdownBody() {
	ui.Text(func() string {
		h.uiRev.Get()
		remaining := int(math.Ceil(h.countdownEnd.Sub(ui.Current().Now()).Seconds()))
		if remaining < 1 {
			remaining = 1
		}
		return fmt.Sprintf("%d", remaining)
	}).Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Width(28))
	ui.Column().Style(s.Width(130), s.Gap(2)).Children(func() {
		ui.Text("秒后开始录屏").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Text("切换到要演示的内容").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
	})
	ui.Button("取消").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		if h.onStop != nil {
			h.onStop()
		}
	})
}

func (h *recordingHUD) startingBody() {
	ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.TextMuted))
	ui.Column().Style(s.Width(150), s.Gap(2)).Children(func() {
		ui.Text(func() string {
			h.uiRev.Get()
			if h.message != "" {
				return h.message
			}
			return "正在开始录屏…"
		}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Text(func() string {
			h.uiRev.Get()
			if h.message != "" {
				return "完成后会停止并保存"
			}
			return "准备屏幕采集"
		}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
	})
	ui.Show(func() bool { h.uiRev.Get(); return h.message == "" }, func() {
		ui.Button("取消").Style(s.Radius(16), s.Height(32)).OnClick(func() {
			if h.onStop != nil {
				h.onStop()
			}
		})
	}, func() {
		ui.Button("停止中…").Style(s.Radius(16), s.Height(32)).Disabled(true)
	})
}

func (h *recordingHUD) recordingBody() {
	ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.Danger))
	ui.Column().Style(s.Width(160), s.Gap(2)).Children(func() {
		ui.Text(func() string {
			h.uiRev.Get()
			return formatElapsed(ui.Current().Now().Sub(h.started))
		}).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Text("正在录制 · 点击停止并保存").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
	})
	ui.Button("停止").Style(s.TextColor(s.Palette.Danger), s.Radius(16), s.Height(32)).Tooltip("停止并保存").OnClick(func() {
		if h.onStop != nil {
			h.onStop()
		}
	})
}

func (h *recordingHUD) savingBody() {
	ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.TextMuted))
	ui.Column().Style(s.Width(160), s.Gap(2)).Children(func() {
		ui.Text("正在保存…").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Text("正在完成 MP4 写入").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
	})
	ui.Button("停止").Style(s.Radius(16), s.Height(32)).Disabled(true)
}

func (h *recordingHUD) failedBody() {
	ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.Danger))
	ui.Column().Style(s.Width(160), s.Gap(2)).Children(func() {
		ui.Text("录屏未保存").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Text(func() string {
			h.uiRev.Get()
			if h.message != "" {
				return h.message
			}
			return "请重试"
		}).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.MaxLines(1), s.Ellipsis("…")).Tooltip(func() string {
			h.uiRev.Get()
			if h.message != "" {
				return h.message
			}
			return "请重试"
		})
	})
	ui.Button("关闭").Style(s.Radius(16), s.Height(32)).OnClick(func() {
		if h.onClose != nil {
			h.onClose()
		}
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
