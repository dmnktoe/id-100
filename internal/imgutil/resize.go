package imgutil

import (
	"image"

	"github.com/disintegration/imaging"
)

// FitWithin scales img down, keeping its aspect ratio, until neither side is longer than
// maxEdge. Images that already fit are returned as they are.
func FitWithin(img image.Image, maxEdge int) image.Image {
	bounds := img.Bounds()
	if bounds.Dx() <= maxEdge && bounds.Dy() <= maxEdge {
		return img
	}
	return imaging.Fit(img, maxEdge, maxEdge, imaging.Lanczos)
}
