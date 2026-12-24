package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"git.buetow.org/comicforge/internal/apicircuit"
	"git.buetow.org/comicforge/internal/httpctx"
	"git.buetow.org/comicforge/internal/provider"
)

const (
	// DefaultOpenRouterImageModel is used when no image model is configured. It is
	// OpenAI's detailed model, the strongest alternative to Gemini for lettering.
	DefaultOpenRouterImageModel = "openai/gpt-image-2.6-sunburst"

	openRouterImagesURL = "https://openrouter.ai/api/v1/images"
	// maxOpenRouterResponse bounds the body; a base64 4K PNG stays well below it.
	maxOpenRouterResponse = 128 << 20
)

// OpenRouterConfig holds the settings needed to build an OpenRouter image provider.
type OpenRouterConfig struct {
	APIKey      string
	Model       string
	AspectRatio string
	Size        string

	// endpoint and httpClient are replaced in tests.
	endpoint   string
	httpClient *http.Client
}

// OpenRouterProvider generates images with any image model OpenRouter serves.
type OpenRouterProvider struct {
	config OpenRouterConfig
}

var _ Provider = (*OpenRouterProvider)(nil)

type openRouterRequest struct {
	Model           string                `json:"model"`
	Prompt          string                `json:"prompt"`
	AspectRatio     string                `json:"aspect_ratio,omitempty"`
	Resolution      string                `json:"resolution,omitempty"`
	Size            string                `json:"size,omitempty"`
	ResponseFormat  string                `json:"response_format"`
	InputReferences []openRouterReference `json:"input_references,omitempty"`
}

type openRouterReference struct {
	Type     string             `json:"type"`
	ImageURL openRouterImageURL `json:"image_url"`
}

type openRouterImageURL struct {
	URL string `json:"url"`
}

type openRouterResponse struct {
	Data []struct {
		Base64 string `json:"b64_json"`
	} `json:"data"`
	Usage struct {
		Cost float64 `json:"cost"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// NewOpenRouterProvider creates an OpenRouter image provider. A missing key is
// reported by IsAvailable rather than here.
func NewOpenRouterProvider(config *OpenRouterConfig) *OpenRouterProvider {
	p := &OpenRouterProvider{}
	if config != nil {
		p.config = *config
	}
	p.config.APIKey = strings.TrimSpace(p.config.APIKey)
	p.config.Model = firstNonBlank(p.config.Model, DefaultOpenRouterImageModel)
	p.config.AspectRatio = firstNonBlank(p.config.AspectRatio, defaultAspectRatio)
	p.config.Size = firstNonBlank(p.config.Size, defaultImageSize)
	p.config.endpoint = firstNonBlank(p.config.endpoint, openRouterImagesURL)
	if p.config.httpClient == nil {
		p.config.httpClient = httpctx.GenAIHTTPClient()
	}
	return p
}

// Name returns the provider name.
func (p *OpenRouterProvider) Name() string { return OpenRouter }

// IsAvailable reports whether the provider has credentials.
func (p *OpenRouterProvider) IsAvailable() error {
	if p == nil {
		return fmt.Errorf("image provider is nil")
	}
	if p.config.APIKey == "" {
		return p.failure("NO_API_KEY", errors.New("OpenRouter API key not configured (set OPENROUTER_API_KEY)"))
	}
	return nil
}

// GenerateImage renders req and writes the result to req.OutputFile.
func (p *OpenRouterProvider) GenerateImage(ctx context.Context, req provider.ImageRequest) error {
	if err := p.IsAvailable(); err != nil {
		return provider.Permanent(err)
	}
	if err := checkRequest(req); err != nil {
		return err
	}
	body, err := p.requestBody(req)
	if err != nil {
		return provider.Permanent(p.failure("INVALID_OPTIONS", err))
	}
	ctx, cancel := httpctx.WithTimeoutUnlessSet(contextOrBackground(ctx), httpctx.OperationTimeoutDefault)
	defer cancel()

	fmt.Printf("  Image: %s, %s, %s, %d reference(s)\n", p.config.Model,
		firstNonBlank(req.AspectRatio, p.config.AspectRatio), p.config.Size, len(req.References))
	resp, err := apicircuit.Execute(nil, p.Name(), apicircuit.CapabilityImage, func() (*openRouterResponse, error) {
		return p.post(ctx, body)
	})
	if err != nil {
		return p.failure("API_ERROR", err)
	}
	if len(resp.Data) == 0 || resp.Data[0].Base64 == "" {
		return p.failure("NO_RESULTS", errors.New("no image data returned"))
	}
	data, err := base64.StdEncoding.DecodeString(resp.Data[0].Base64)
	if err != nil {
		return p.failure("NO_RESULTS", fmt.Errorf("decode image data: %w", err))
	}
	if resp.Usage.Cost > 0 {
		// Models may be drawing at the same time, so name the one that charged.
		fmt.Printf("  Image cost: $%.4f (%s)\n", resp.Usage.Cost, p.config.Model)
	}
	return writePNG(req.OutputFile, data)
}

func (p *OpenRouterProvider) requestBody(req provider.ImageRequest) ([]byte, error) {
	aspectRatio := firstNonBlank(req.AspectRatio, p.config.AspectRatio)
	body := openRouterRequest{
		Model:          p.config.Model,
		Prompt:         requestPrompt(req),
		ResponseFormat: "b64_json",
	}
	// The gateway does not hide this difference: OpenAI models ignore the resolution
	// tier and need pixels, while others such as FLUX reject explicit pixels.
	if strings.HasPrefix(p.config.Model, "openai/") {
		size, err := pixelSize(aspectRatio, p.config.Size)
		if err != nil {
			return nil, err
		}
		body.Size = size
	} else {
		body.AspectRatio = aspectRatio
		body.Resolution = p.config.Size
	}
	for _, ref := range req.References {
		data, mimeType := prepareReference(ref, referenceEdge(req))
		body.InputReferences = append(body.InputReferences, openRouterReference{
			Type:     "image_url",
			ImageURL: openRouterImageURL{URL: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)},
		})
	}
	return json.Marshal(body)
}

func (p *OpenRouterProvider) post(ctx context.Context, body []byte) (*openRouterResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.config.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.config.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.config.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOpenRouterResponse))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	var parsed openRouterResponse
	decodeErr := json.Unmarshal(raw, &parsed)
	if parsed.Error != nil {
		err = fmt.Errorf("HTTP %d: %s", resp.StatusCode, parsed.Error.Message)
	} else if resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("HTTP %d", resp.StatusCode)
	} else if decodeErr != nil {
		err = fmt.Errorf("decode response: %w", decodeErr)
	}
	if err != nil {
		return nil, provider.ClassifyHTTPStatus(resp.StatusCode, err)
	}
	return &parsed, nil
}

func (p *OpenRouterProvider) failure(code string, err error) error {
	return &GenerationError{Provider: OpenRouter, Code: code, Message: err.Error(), Err: err}
}
