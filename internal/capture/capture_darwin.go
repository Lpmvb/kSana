//go:build darwin && cgo

// Package capture provides one-shot, sRGB ScreenCaptureKit images. It does
// not start a recording stream and owns no persistent capture buffers.
package capture

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fblocks -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework AppKit -framework ScreenCaptureKit -framework CoreText -framework CoreGraphics
#include <stdlib.h>
#include "capture_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"image"
	"image/color"
	"log"
	"os"
	"unsafe"
)

func HasPermission() bool     { return C.ms_has_permission() != 0 }
func RequestPermission() bool { return C.ms_request_permission() != 0 }

// ConfigureOverlay must run on the UI thread before positioning or showing.
func ConfigureOverlay(handle uintptr) { C.ms_configure_overlay(C.uintptr_t(handle)) }

// VerifyOverlay checks the actual AppKit frame and input surface on the UI thread.
func VerifyOverlay(handle uintptr, displayID uint32) bool {
	return C.ms_verify_overlay(C.uintptr_t(handle), C.uint32_t(displayID)) != 0
}

// Display runs on a worker goroutine. Native callbacks retain their own
// resources; a canceled result is released before it can reach the UI.
func Display(ctx context.Context, id uint32) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame := C.ms_capture(C.uint32_t(id))
	defer C.ms_free_frame(frame)
	return frameImage(ctx, frame, "capture")
}

// Window is an on-screen application window in screen coordinates, the
// same top-left point space as mygo.Screen.Displays.
type Window struct {
	ID                  uint32
	X, Y, Width, Height float64
	App, Title          string
}

// ListWindows returns shareable windows front to back. It reads window
// metadata only; no screen pixels are captured and no permission prompt
// appears. Window titles are empty when screen recording is not allowed.
func ListWindows() ([]Window, error) {
	var count C.size_t
	list := C.ms_list_windows(&count)
	if list == nil {
		return nil, nil
	}
	defer C.ms_free_windows(list, count)
	native := unsafe.Slice(list, int(count))
	windows := make([]Window, 0, len(native))
	for _, w := range native {
		app, title := "", ""
		if w.application != nil {
			app = C.GoString(w.application)
		}
		if w.title != nil {
			title = C.GoString(w.title)
		}
		windows = append(windows, Window{
			ID: uint32(w.window_id), X: float64(w.x), Y: float64(w.y),
			Width: float64(w.width), Height: float64(w.height),
			App: app, Title: title,
		})
	}
	return windows, nil
}

// WindowAt returns the topmost window containing the screen point. The
// list keeps the system's front-to-back order, so the first match is the
// window the pointer visibly covers.
func WindowAt(windows []Window, x, y float64) (Window, bool) {
	for _, w := range windows {
		if x >= w.X && x < w.X+w.Width && y >= w.Y && y < w.Y+w.Height {
			return w, true
		}
	}
	return Window{}, false
}

// CaptureWindow renders one window without the desktop or the overlay
// above it. It runs on a worker goroutine like Display.
func CaptureWindow(ctx context.Context, id uint32) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame := C.ms_capture_window(C.uint32_t(id))
	defer C.ms_free_frame(frame)
	return frameImage(ctx, frame, "window capture")
}

// DisplayRect captures one rectangle of a display. x, y, width and height
// are points relative to that display's top left.
func DisplayRect(ctx context.Context, id uint32, x, y, width, height float64) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame := C.ms_capture_rect(C.uint32_t(id), C.double(x), C.double(y), C.double(width), C.double(height))
	defer C.ms_free_frame(frame)
	return frameImage(ctx, frame, "capture-rect")
}

func frameImage(ctx context.Context, frame C.MSFrame, label string) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if frame.error != nil {
		return nil, errors.New(C.GoString(frame.error))
	}
	if frame.pixels == nil {
		return nil, errors.New("系统返回空截图")
	}
	img := image.NewRGBA(image.Rect(0, 0, int(frame.width), int(frame.height)))
	copy(img.Pix, unsafe.Slice((*byte)(unsafe.Pointer(frame.pixels)), int(frame.stride*frame.height)))
	if os.Getenv("KSANA_TRACE") != "" {
		log.Printf("%s phases: metadata=%.2fms system=%.2fms convert=%.2fms", label, float64(frame.metadata_ms), float64(frame.capture_ms), float64(frame.conversion_ms))
	}
	return img, nil
}

// DrawText draws Unicode using the system font, without retaining the Go buffer.
func DrawText(img *image.RGBA, x, y, size float64, text string) {
	DrawTextColor(img, x, y, size, text, color.RGBA{255, 64, 77, 255})
}

func DrawTextColor(img *image.RGBA, x, y, size float64, text string, ink color.RGBA) {
	if text == "" || len(img.Pix) == 0 {
		return
	}
	ctext := C.CString(text)
	defer C.free(unsafe.Pointer(ctext))
	C.ms_draw_text((*C.uchar)(unsafe.Pointer(&img.Pix[0])), C.int(img.Rect.Dx()),
		C.int(img.Rect.Dy()), C.int(img.Stride), C.double(x), C.double(y), C.double(size), ctext,
		C.double(float64(ink.R)/255), C.double(float64(ink.G)/255), C.double(float64(ink.B)/255))
}
