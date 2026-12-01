package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetectImageContentType(t *testing.T) {
	ftyp := func(brand string) []byte {
		return append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, []byte(brand+"\x00\x00\x00\x00")...)
	}
	unknown := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}

	tests := []struct {
		name    string
		content []byte
		title   string
		want    string
	}{
		{"iPhone HEIC by header, upper-case name", ftyp("heic"), "IMG_1234.HEIC", "image/heic"},
		{"HEIF mif1 brand, no extension", ftyp("mif1"), "photo", "image/heic"},
		{"AVIF by header", ftyp("avif"), "x.bin", "image/avif"},
		{"upper-case extension fallback", unknown, "IMG_1.HEIF", "image/heic"},
		{"JXL codestream", []byte{0xFF, 0x0A, 0, 0}, "a", "image/jxl"},
		{"PNG still sniffed normally", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), "a.HEIC", "image/png"},
		{"unknown stays octet-stream", unknown, "notes.bin", "application/octet-stream"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, detectImageContentType(tt.content, tt.title))
		})
	}
}
