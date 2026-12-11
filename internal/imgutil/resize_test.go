package imgutil

import (
	"image"
	"testing"
)

func TestFitWithin(t *testing.T) {
	tests := []struct {
		name                  string
		width, height         int
		wantWidth, wantHeight int
	}{
		{"landscape photo is scaled to the long edge", 4000, 3000, 2560, 1920},
		{"portrait photo is scaled to the long edge", 3000, 4000, 1920, 2560},
		{"image at the limit is kept", 2560, 1440, 2560, 1440},
		{"small image is not enlarged", 800, 600, 800, 600},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := image.NewRGBA(image.Rect(0, 0, tt.width, tt.height))

			got := FitWithin(src, 2560).Bounds()

			if got.Dx() != tt.wantWidth || got.Dy() != tt.wantHeight {
				t.Errorf("got %dx%d, want %dx%d", got.Dx(), got.Dy(), tt.wantWidth, tt.wantHeight)
			}
		})
	}
}

func TestFitWithinReturnsFittingImagesUnchanged(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 50))

	if got := FitWithin(src, 2560); got != image.Image(src) {
		t.Error("an image that already fits should not be copied")
	}
}
