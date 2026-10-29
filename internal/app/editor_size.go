package app

import (
	"fmt"
	"image/png"

	"github.com/egoist/mygo"
	"kSana/internal/capture"
	"kSana/internal/editor"
)

// Count the actual export encoding without retaining another PNG buffer.
type byteCounter int64

func (n *byteCounter) Write(p []byte) (int, error) {
	*n += byteCounter(len(p))
	return len(p), nil
}

func encodedPNGSize(doc editor.Document) (int64, error) {
	img, err := doc.Render(capture.DrawTextColor)
	if err != nil {
		return 0, err
	}
	var n byteCounter
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err = enc.Encode(&n, img)
	return int64(n), err
}

func (e *shotEditor) pngSizeLabel() string {
	if e.pngMeasured != e.pngRevision {
		return "PNG …"
	}
	if e.pngFailed {
		return "PNG —"
	}
	if e.pngBytes < 1024 {
		return fmt.Sprintf("PNG %d B", e.pngBytes)
	}
	if e.pngBytes < 1024*1024 {
		return fmt.Sprintf("PNG %.1f KB", float64(e.pngBytes)/1024)
	}
	return fmt.Sprintf("PNG %.1f MB", float64(e.pngBytes)/(1024*1024))
}

// UI-thread state; only the immutable document snapshot crosses threads.
// A drag never starts an encoder, and each window has at most one in flight.
func (e *shotEditor) refreshPNGSize() {
	if e.closed || e.win == nil || e.dragging || e.pngPending || e.pngMeasured == e.pngRevision {
		return
	}
	e.pngPending = true
	revision, snapshot := e.pngRevision, e.doc.Snapshot()
	go func() {
		n, err := encodedPNGSize(snapshot)
		mygo.RunOnMain(func() {
			e.pngPending = false
			if e.closed {
				return
			}
			if revision == e.pngRevision {
				e.pngBytes, e.pngFailed, e.pngMeasured = n, err != nil, revision
				e.win.Update(func() {})
			}
			e.refreshPNGSize()
		})
	}()
}
