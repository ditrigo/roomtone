package api

import (
	"bytes"
	"image"
	"testing"

	"golang.org/x/image/tiff"
)

func TestArtworkRejectsTIFF(t *testing.T) {
	var data bytes.Buffer
	if err := tiff.Encode(&data, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := artworkConfig(data.Bytes()); err == nil {
		t.Fatal("artwork validation accepted a TIFF")
	}
	server := &Server{}
	if _, err := server.fitArtwork(t.Context(), data.Bytes(), "image/png", 96); err == nil {
		t.Fatal("artwork resizing accepted a TIFF mislabeled as PNG")
	}
}
