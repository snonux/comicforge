package image

import (
	"context"
	"fmt"
	"strings"

	"git.buetow.org/comicforge/internal/provider"
)

const (
	defaultAspectRatio = "4:3"
	// defaultImageSize is sharp enough for lettering and A4 print, and costs only
	// slightly more than 1K on current models.
	defaultImageSize = "2K"
)

// checkRequest rejects requests that would waste a paid API call.
func checkRequest(req provider.ImageRequest) error {
	switch {
	case strings.TrimSpace(req.Prompt) == "":
		return provider.Permanent(fmt.Errorf("prompt is required"))
	case strings.TrimSpace(req.OutputFile) == "":
		return provider.Permanent(fmt.Errorf("output file is required"))
	case req.Edit && len(req.References) == 0:
		return provider.Permanent(fmt.Errorf("an edit needs a source image"))
	default:
		return nil
	}
}

// requestPrompt prefixes the page prompt with what its reference images mean.
// Edits go out unchanged because their prompt already describes the source image.
func requestPrompt(req provider.ImageRequest) string {
	prompt := strings.TrimSpace(req.Prompt)
	if req.Edit || len(req.References) == 0 {
		return prompt
	}
	return fmt.Sprintf(
		"The %d reference image(s) above show the exact character appearance that must be preserved. "+
			"Every character, animal, or object must keep the same identity, face, costume, colors, and markings. "+
			"If one of them is a character model sheet, it is the authoritative source for how the characters look. "+
			"Use the references for identity only: do not copy their scene, pose, camera angle, panel layout, lighting, action, or background. "+
			"The new image must follow the new prompt's story beat and composition. Now generate:\n\n",
		len(req.References),
	) + prompt
}

// firstNonBlank returns the first value that has content, trimmed.
func firstNonBlank(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func contextOrBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
