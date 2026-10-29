package app

import (
	"image/png"
	"io"

	"kSana/internal/capture"
	"kSana/internal/editor"
)

// Saving, copying and size measurement share the same encoding decision.
func writeDocumentPNG(w io.Writer, doc editor.Document) error {
	img, err := doc.Render(capture.DrawTextColor)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return enc.Encode(w, img)
}
