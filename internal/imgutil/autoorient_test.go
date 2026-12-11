package imgutil

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestDecodeAutoOriented_PNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	got, err := DecodeAutoOriented(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeAutoOriented failed: %v", err)
	}
	if got.Bounds().Dx() != 80 || got.Bounds().Dy() != 40 {
		t.Fatalf("unexpected bounds: %v", got.Bounds())
	}
}

func TestDecodeAutoOriented_JPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 50, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 50; x++ {
			img.Set(x, y, color.RGBA{0, 255, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode jpg: %v", err)
	}
	got, err := DecodeAutoOriented(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeAutoOriented failed: %v", err)
	}
	if got.Bounds().Dx() != 50 || got.Bounds().Dy() != 100 {
		t.Fatalf("unexpected bounds: %v", got.Bounds())
	}
}

// pngHeader returns the start of a PNG file that declares the given dimensions.
// It is enough for image.DecodeConfig and stands in for a decompression bomb.
func pngHeader(width, height uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // colour type: truecolour

	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	buf.Write(chunk)
	binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return buf.Bytes()
}

func TestDecodeAutoOriented_RejectsHugeDimensions(t *testing.T) {
	_, err := DecodeAutoOriented(bytes.NewReader(pngHeader(30000, 30000)))
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge for a 900 megapixel image, got %v", err)
	}
}

func TestDecodeAutoOriented_AllowsDimensionsBelowLimit(t *testing.T) {
	// 8000 x 8000 = 64 megapixels is exactly the limit: the header passes the size check and
	// decoding then fails only because this fixture has no pixel data.
	_, err := DecodeAutoOriented(bytes.NewReader(pngHeader(8000, 8000)))
	if err == nil || errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected a decode error but not ErrTooLarge at the limit, got %v", err)
	}
}
