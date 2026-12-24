package provider

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseAspectRatio reads a "W:H" ratio such as "16:9". It is the only definition of
// what a valid ratio looks like, so a value accepted from the user cannot be rejected
// later, after the story has been paid for.
func ParseAspectRatio(ratio string) (width, height int, err error) {
	left, right, ok := strings.Cut(strings.TrimSpace(ratio), ":")
	width, errW := strconv.Atoi(left)
	height, errH := strconv.Atoi(right)
	if !ok || errW != nil || errH != nil || width <= 0 || height <= 0 {
		return 0, 0, fmt.Errorf("invalid aspect ratio %q (use W:H, for example 2:3)", ratio)
	}
	return width, height, nil
}
