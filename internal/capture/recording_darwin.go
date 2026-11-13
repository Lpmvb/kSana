//go:build darwin && cgo

package capture

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fblocks -mmacosx-version-min=14.0
#cgo LDFLAGS: -framework AppKit -framework ScreenCaptureKit -framework AVFoundation -framework CoreMedia -framework CoreGraphics
#include <stdlib.h>
#include "recording_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image/color"
	"time"
	"unsafe"
)

// RecordingTarget is a display and an optional rectangle in that display's
// local point coordinates. A zero Width or Height records the whole display.
type RecordingTarget struct {
	DisplayID           uint32
	X, Y, Width, Height float64
}

func (t RecordingTarget) FullDisplay() bool { return t.Width <= 0 || t.Height <= 0 }

type RecordingOptions struct {
	Target     RecordingTarget
	Audio      bool
	ShowCursor bool
	ShowClicks bool
}

// Recorder owns one native ScreenCaptureKit recording. StartRecording may
// block while ScreenCaptureKit prepares the stream; call it off the UI thread.
type Recorder struct {
	handle C.MSRecorderRef
}

type RecordingInfo struct {
	Duration    time.Duration
	FileSize    int64
	Width       int
	Height      int
	HasAudio    bool
	SelfApps    int
	SelfWindows int
}

type VideoInfo = RecordingInfo

func RecordingSupported() bool { return C.ms_recording_supported() != 0 }

func StartRecording(opts RecordingOptions, path string) (*Recorder, RecordingInfo, error) {
	var cfg C.MSRecordingConfig
	cfg.display_id = C.uint32_t(opts.Target.DisplayID)
	cfg.x = C.double(opts.Target.X)
	cfg.y = C.double(opts.Target.Y)
	cfg.width = C.double(opts.Target.Width)
	cfg.height = C.double(opts.Target.Height)
	cfg.has_region = boolInt(!opts.Target.FullDisplay())
	cfg.capture_audio = boolInt(opts.Audio)
	cfg.show_cursor = boolInt(opts.ShowCursor)
	cfg.show_clicks = boolInt(opts.ShowClicks)
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	cfg.path = cpath

	var info C.MSRecordingInfo
	var cerr *C.char
	handle := C.ms_record_start(cfg, &info, &cerr)
	if handle == nil {
		return nil, RecordingInfo{}, takeError(cerr)
	}
	return &Recorder{handle: handle}, infoFromC(info), nil
}

func (r *Recorder) Stop() (RecordingInfo, error) {
	if r == nil || r.handle == nil {
		return RecordingInfo{}, errors.New("录屏尚未开始")
	}
	var info C.MSRecordingInfo
	var cerr *C.char
	code := C.ms_record_stop(r.handle, &info, &cerr)
	if code != 0 {
		return infoFromC(info), takeError(cerr)
	}
	return infoFromC(info), nil
}

// Status returns 0 while active, 1 when the stream failed, and 2 when the
// recording finished before Stop. It is safe to poll from a worker.
func (r *Recorder) Status() (int, string) {
	if r == nil || r.handle == nil {
		return 1, "录屏尚未开始"
	}
	var status C.MSRecordingStatus
	C.ms_record_status(r.handle, &status)
	message := ""
	if status.error != nil {
		message = C.GoString(status.error)
		C.ms_record_free_error(status.error)
	}
	return int(status.state), message
}

func (r *Recorder) Free() {
	if r == nil || r.handle == nil {
		return
	}
	C.ms_record_free(r.handle)
	r.handle = nil
}

func ConfigurePrivateWindow(handle uintptr) { C.ms_configure_private_window(C.uintptr_t(handle)) }

func ProbeVideo(path string) (VideoInfo, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var info C.MSRecordingInfo
	var cerr *C.char
	if C.ms_probe_video(cpath, &info, &cerr) == 0 {
		return infoFromC(info), nil
	}
	return RecordingInfo{}, takeError(cerr)
}

// SampleVideoPixel decodes one frame and reads a pixel with a top-left origin,
// as the editor and the recording verification expect.
func SampleVideoPixel(path string, at time.Duration, x, y int) (color.RGBA, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var red, green, blue C.int
	var cerr *C.char
	seconds := at.Seconds()
	if C.ms_sample_video_pixel(cpath, C.double(seconds), C.int(x), C.int(y), &red, &green, &blue, &cerr) != 0 {
		return color.RGBA{}, takeError(cerr)
	}
	return color.RGBA{R: uint8(red), G: uint8(green), B: uint8(blue), A: 255}, nil
}

func infoFromC(info C.MSRecordingInfo) RecordingInfo {
	return RecordingInfo{
		Duration:    time.Duration(float64(info.duration_seconds) * float64(time.Second)),
		FileSize:    int64(info.file_size),
		Width:       int(info.width),
		Height:      int(info.height),
		HasAudio:    info.has_audio != 0,
		SelfApps:    int(info.self_apps),
		SelfWindows: int(info.self_windows),
	}
}

func takeError(cerr *C.char) error {
	if cerr == nil {
		return errors.New("录屏失败")
	}
	defer C.ms_record_free_error(cerr)
	message := C.GoString(cerr)
	if message == "" {
		message = "录屏失败"
	}
	return fmt.Errorf("%s", message)
}

func boolInt(value bool) C.int {
	if value {
		return 1
	}
	return 0
}
