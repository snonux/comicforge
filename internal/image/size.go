package image

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	// OpenAI image models take pixels: both edges in steps of 16, a long edge of at
	// most 3840, and a bounded total.
	pixelStep     = 16
	maxPixelEdge  = 3840
	maxPixelTotal = 8294400
)

// pixelSize converts an aspect ratio and size tier into the "WIDTHxHEIGHT" form that
// OpenAI models need. It returns the largest exact match for the ratio.
func pixelSize(aspectRatio, size string) (string, error) {
	w, h, err := parseAspectRatio(aspectRatio)
	if err != nil {
		return "", err
	}
	budget := map[string]int{"1K": 1 << 20, "2K": 1 << 22, "4K": maxPixelTotal}[strings.ToUpper(size)]
	if budget == 0 {
		return "", fmt.Errorf("unsupported image size %q (use 1K, 2K, or 4K)", size)
	}
	unitW, unitH := w*pixelStep, h*pixelStep
	scale := int(math.Sqrt(float64(budget) / float64(unitW*unitH)))
	scale = min(scale, maxPixelEdge/max(unitW, unitH))
	if scale < 1 {
		return "", fmt.Errorf("aspect ratio %q does not fit image size %s", aspectRatio, size)
	}
	return fmt.Sprintf("%dx%d", unitW*scale, unitH*scale), nil
}

// parseAspectRatio returns the ratio in lowest terms.
func parseAspectRatio(aspectRatio string) (int, int, error) {
	left, right, ok := strings.Cut(strings.TrimSpace(aspectRatio), ":")
	w, errW := strconv.Atoi(strings.TrimSpace(left))
	h, errH := strconv.Atoi(strings.TrimSpace(right))
	if !ok || errW != nil || errH != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("invalid aspect ratio %q (use W:H)", aspectRatio)
	}
	a, b := w, h
	for b != 0 {
		a, b = b, a%b
	}
	return w / a, h / a, nil
}
