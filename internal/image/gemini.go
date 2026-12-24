package image

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/genai"

	"git.buetow.org/comicforge/internal/apicircuit"
	"git.buetow.org/comicforge/internal/httpctx"
	"git.buetow.org/comicforge/internal/provider"
)

// DefaultGeminiImageModel is used when no image model is configured.
const DefaultGeminiImageModel = "gemini-nano-banana-3"

// GeminiConfig holds the settings needed to build a Gemini-backed image provider.
type GeminiConfig struct {
	APIKey      string
	Model       string
	AspectRatio string
	Size        string

	// newClient overrides the GenAI client factory; nil uses httpctx.NewGenAIClient.
	newClient func(context.Context, *genai.ClientConfig) (*genai.Client, error)
}

// GeminiProvider generates images with Google Gemini.
type GeminiProvider struct {
	client  *genai.Client
	initErr error
	config  GeminiConfig
}

var _ Provider = (*GeminiProvider)(nil)

// NewGeminiProvider creates a Gemini image provider. Setup problems are reported by
// IsAvailable rather than here.
func NewGeminiProvider(config *GeminiConfig) *GeminiProvider {
	p := &GeminiProvider{}
	if config != nil {
		p.config = *config
	}
	p.config.APIKey = strings.TrimSpace(p.config.APIKey)
	p.config.Model = firstNonBlank(p.config.Model, DefaultGeminiImageModel)
	p.config.AspectRatio = firstNonBlank(p.config.AspectRatio, defaultAspectRatio)
	p.config.Size = firstNonBlank(p.config.Size, defaultImageSize)
	if p.config.APIKey == "" {
		p.initErr = p.failure("NO_API_KEY", "Google API key not configured", nil)
		return p
	}

	newClient := httpctx.NewGenAIClient
	if p.config.newClient != nil {
		newClient = p.config.newClient
	}
	client, err := newClient(context.Background(), &genai.ClientConfig{
		APIKey:  p.config.APIKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		p.initErr = p.failure("CLIENT_INIT_FAILED", "failed to initialize client", err)
		return p
	}
	p.client = client
	return p
}

// Name returns the provider name.
func (p *GeminiProvider) Name() string { return Gemini }

// IsAvailable reports whether the provider was initialized successfully.
func (p *GeminiProvider) IsAvailable() error {
	if p == nil {
		return fmt.Errorf("image provider is nil")
	}
	return p.initErr
}

// GenerateImage renders req and writes the result to req.OutputFile.
func (p *GeminiProvider) GenerateImage(ctx context.Context, req provider.ImageRequest) error {
	if err := p.IsAvailable(); err != nil {
		return provider.Permanent(err)
	}
	if err := checkRequest(req); err != nil {
		return err
	}
	ctx, cancel := httpctx.WithTimeoutUnlessSet(contextOrBackground(ctx), httpctx.OperationTimeoutDefault)
	defer cancel()

	aspectRatio := firstNonBlank(req.AspectRatio, p.config.AspectRatio)
	fmt.Printf("  Image: %s, %s, %s, %d reference(s)\n", p.config.Model, aspectRatio, p.config.Size, len(req.References))
	resp, err := apicircuit.Execute(nil, p.Name(), apicircuit.CapabilityImage, func() (*genai.GenerateContentResponse, error) {
		return p.client.Models.GenerateContent(ctx, p.config.Model, []*genai.Content{
			{Role: string(genai.RoleUser), Parts: geminiParts(req)},
		}, p.generationConfig(aspectRatio))
	})
	if err != nil {
		return p.failure("API_ERROR", "failed to generate image", classifyGeminiError(err))
	}
	data, err := extractGeneratedImage(resp)
	if err != nil {
		return p.failure("NO_RESULTS", "no usable image", err)
	}
	return writePNG(req.OutputFile, data)
}

func (p *GeminiProvider) generationConfig(aspectRatio string) *genai.GenerateContentConfig {
	imageConfig := &genai.ImageConfig{AspectRatio: aspectRatio, ImageSize: p.config.Size}
	if strings.HasPrefix(p.config.Model, "gemini-2.5-") {
		// The original Nano Banana has one fixed resolution per ratio.
		imageConfig.ImageSize = ""
	}
	return &genai.GenerateContentConfig{
		ResponseModalities: []string{string(genai.ModalityImage)},
		ImageConfig:        imageConfig,
	}
}

func (p *GeminiProvider) failure(code, message string, err error) error {
	if err != nil {
		message = fmt.Sprintf("%s: %v", message, err)
	}
	return &GenerationError{Provider: Gemini, Code: code, Message: message, Err: err}
}

func geminiParts(req provider.ImageRequest) []*genai.Part {
	parts := make([]*genai.Part, 0, len(req.References)+1)
	for _, ref := range req.References {
		data, mimeType := prepareReference(ref, referenceEdge(req))
		parts = append(parts, &genai.Part{InlineData: &genai.Blob{MIMEType: mimeType, Data: data}})
	}
	return append(parts, &genai.Part{Text: requestPrompt(req)})
}

// referenceEdge keeps edit sources sharp, since the model returns them mostly as is.
func referenceEdge(req provider.ImageRequest) int {
	if req.Edit {
		return editReferenceEdge
	}
	return identityReferenceEdge
}

func classifyGeminiError(err error) error {
	var apiErr genai.APIError
	if errors.As(err, &apiErr) {
		// The SDK's own text also dumps the raw detail maps, which bury the message.
		return provider.ClassifyHTTPStatus(apiErr.Code, fmt.Errorf("HTTP %d: %s", apiErr.Code, apiErr.Message))
	}
	return err
}

func extractGeneratedImage(response *genai.GenerateContentResponse) ([]byte, error) {
	if response == nil {
		return nil, fmt.Errorf("no response from Gemini")
	}
	reason := ""
	if feedback := response.PromptFeedback; feedback != nil {
		reason = strings.TrimSpace(fmt.Sprintf("%s %s", feedback.BlockReason, feedback.BlockReasonMessage))
	}
	for _, candidate := range response.Candidates {
		if candidate == nil {
			continue
		}
		reason = firstNonBlank(reason, string(candidate.FinishReason))
		if candidate.Content == nil {
			continue
		}
		for _, part := range candidate.Content.Parts {
			// Thinking models may return draft images as thoughts before the final one.
			if part != nil && !part.Thought && part.InlineData != nil && len(part.InlineData.Data) > 0 {
				return part.InlineData.Data, nil
			}
		}
	}
	return nil, fmt.Errorf("no image data returned from Gemini (reason: %s)", firstNonBlank(reason, "unknown"))
}
