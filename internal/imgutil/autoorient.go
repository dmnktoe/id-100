package imgutil

import (
	"errors"
	"image"
	"io"

	"github.com/disintegration/imaging"
)

// MaxPixels is the largest image (width x height) that is decoded. Decoding allocates several
// bytes per pixel regardless of the file size, so a small crafted file with huge dimensions
// could otherwise exhaust the server's memory. 64 megapixels covers current phone cameras.
const MaxPixels = 64_000_000

// ErrTooLarge is returned for images with more than MaxPixels pixels
var ErrTooLarge = errors.New("image dimensions too large")

// DecodeAutoOriented decodes an image from r and applies EXIF-based auto-orientation.
// The dimensions are read from the header first and images above MaxPixels are rejected
// before any pixel data is decoded.
func DecodeAutoOriented(r io.ReadSeeker) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxPixels/cfg.Height {
		return nil, ErrTooLarge
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	img, err := imaging.Decode(r, imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	return img, nil
}
