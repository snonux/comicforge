// Package httpctx provides HTTP client defaults and context helpers for outbound
// Gemini API calls.
package httpctx

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"google.golang.org/genai"
)

const (
	// genAIAPIVersion is set explicitly because newer SDKs default to v1, which rejects
	// the speech settings that narration needs.
	genAIAPIVersion = "v1beta"

	// GenAIHTTPTimeout bounds each Google GenAI SDK HTTP request.
	GenAIHTTPTimeout = 30 * time.Minute

	// OperationTimeoutDefault caps a full high-level operation when the caller did not set a deadline.
	OperationTimeoutDefault = 15 * time.Minute
)

// GenAIHTTPClient returns an http.Client for google.golang.org/genai.
func GenAIHTTPClient() *http.Client {
	return &http.Client{Timeout: GenAIHTTPTimeout}
}

// NewGenAIClient wraps genai.NewClient, setting HTTPClient when the config does
// not supply one so outbound requests never rely on an unbounded default. It also
// selects the API version unless the config names one.
func NewGenAIClient(ctx context.Context, cfg *genai.ClientConfig) (*genai.Client, error) {
	if cfg == nil {
		cfg = &genai.ClientConfig{}
	}

	merged := *cfg
	if merged.HTTPClient == nil {
		merged.HTTPClient = GenAIHTTPClient()
	}
	if merged.HTTPOptions.APIVersion == "" {
		merged.HTTPOptions.APIVersion = genAIAPIVersion
	}

	client, err := genai.NewClient(ctx, &merged)
	if err != nil {
		return nil, fmt.Errorf("create genai client: %w", err)
	}

	return client, nil
}

// WithTimeoutUnlessSet returns a child context with timeout d when ctx has no
// deadline. If ctx already has a deadline, it returns ctx and a no-op cancel.
func WithTimeoutUnlessSet(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}

	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}

	return context.WithTimeout(ctx, d)
}
