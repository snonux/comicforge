package image

import (
	"git.buetow.org/comicforge/internal/provider"
)

const (
	// Gemini is the canonical provider name for Google's Gemini backend.
	Gemini = provider.Gemini

	// OpenAI is the canonical provider name for OpenAI backends.
	OpenAI = provider.OpenAI

	// OpenRouter is the canonical provider name for the OpenRouter gateway.
	OpenRouter = provider.OpenRouter
)

// Provider is the shared image provider contract.
type Provider = provider.ImageProvider

// GenerationError represents an image provider failure. Err keeps the cause so
// callers can tell permanent failures from retryable ones.
type GenerationError struct {
	Provider string
	Code     string
	Message  string
	Err      error
}

func (e *GenerationError) Error() string {
	switch {
	case e == nil:
		return ""
	case e.Provider == "":
		return e.Message
	case e.Message == "":
		return e.Provider
	default:
		return e.Provider + ": " + e.Message
	}
}

// Unwrap exposes the underlying cause.
func (e *GenerationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ErrUnknownProvider indicates that no provider is registered for a name.
var ErrUnknownProvider = provider.ErrUnknownProvider
