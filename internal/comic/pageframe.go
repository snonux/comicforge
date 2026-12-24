package comic

import (
	"fmt"
	"strings"

	"git.buetow.org/comicforge/internal/provider"
)

// DescribePageFrame returns human-readable page shape text for image prompts,
// derived from a Gemini-style aspect ratio such as "16:9" or "2:3".
func DescribePageFrame(aspectRatio string) string {
	aspectRatio = strings.TrimSpace(aspectRatio)
	if aspectRatio == "" {
		aspectRatio = comicPageAspectRatio
	}
	w, h, err := provider.ParseAspectRatio(aspectRatio)
	if err != nil {
		return fmt.Sprintf("%s format", aspectRatio)
	}
	switch {
	case w < h:
		if w == 3 && h == 4 {
			return "portrait 3:4 format (ISO A4–class sheet: 210×297 mm target; image API uses 3:4 as the closest standard ratio)"
		}
		return fmt.Sprintf("portrait %s format (tall comic book page proportions)", aspectRatio)
	case w > h:
		return fmt.Sprintf("landscape %s format (widescreen)", aspectRatio)
	default:
		return fmt.Sprintf("square %s format", aspectRatio)
	}
}
