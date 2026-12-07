package app

import (
	"github.com/egoist/mygo"
	"kSana/internal/editor"
)

// Count the actual export encoding without retaining another PNG buffer.
type byteCounter int64

func (n *byteCounter) Write(p []byte) (int, error) {
	*n += byteCounter(len(p))
	return len(p), nil
}

func encodedPNGSize(doc editor.Document) (int64, error) {
	var n byteCounter
	err := writeDocumentPNG(&n, doc)
	return int64(n), err
}

func (e *shotEditor) pngSizeLabel() string { return e.pngSize.label() }

// Only the immutable snapshot crosses threads. Drags never start an encoder.
func (e *shotEditor) refreshPNGSize() {
	if e.closed || e.win == nil {
		return
	}
	if !e.pngSize.begin(e.dragging) {
		return
	}
	revision, snapshot := e.pngSize.revision, e.doc.Snapshot()
	go func() {
		n, err := encodedPNGSize(snapshot)
		mygo.RunOnMain(func() {
			e.finishPNGSize(pngSizeResult{revision: revision, bytes: n, err: err})
		})
	}()
}

func (e *shotEditor) finishPNGSize(result pngSizeResult) {
	if e.closed {
		return
	}
	if e.pngSize.complete(result) && e.win != nil {
		e.win.Update(func() { e.publish() })
	}
	e.refreshPNGSize()
}
