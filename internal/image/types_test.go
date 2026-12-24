package image

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.buetow.org/comicforge/internal/provider"
)

func TestGenerationError(t *testing.T) {
	t.Parallel()

	err := &GenerationError{Provider: "test", Code: "404", Message: "Not found"}
	if got, want := err.Error(), "test: Not found"; got != want {
		t.Fatalf("GenerationError.Error() = %q, want %q", got, want)
	}
}

func TestRegistryNewFromConfig(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	registry.Register(Gemini, func(cfg Config) (Provider, error) {
		fc := cfg.(fakeConfig)
		return fakeProvider{
			name:  fc.name,
			token: fc.token,
		}, nil
	})

	gotProvider, err := registry.NewFromConfig(fakeConfig{name: Gemini, token: "secret"})
	if err != nil {
		t.Fatalf("NewFromConfig() error = %v", err)
	}
	if got, want := gotProvider.Name(), Gemini; got != want {
		t.Fatalf("provider.Name() = %q, want %q", got, want)
	}
	if got, want := gotProvider.(fakeProvider).token, "secret"; got != want {
		t.Fatalf("provider token = %q, want %q", got, want)
	}
}

func TestRegistryNewFromConfigNilRegistry(t *testing.T) {
	t.Parallel()

	var registry *Registry
	_, err := registry.NewFromConfig(fakeConfig{name: Gemini})
	if err == nil {
		t.Fatal("expected nil registry error")
	}
	if !strings.Contains(err.Error(), "image registry is required") {
		t.Fatalf("error = %v, want nil registry error", err)
	}
}

func TestDefaultRegistryNewFromConfig(t *testing.T) {
	t.Parallel()

	registry := DefaultRegistry()
	gotProvider, err := registry.NewFromConfig(fakeConfig{
		name:   Gemini,
		apiKey: "test-key",
		model:  DefaultGeminiImageModel,
	})
	if err != nil {
		t.Fatalf("NewFromConfig() error = %v", err)
	}
	if got, want := gotProvider.Name(), Gemini; got != want {
		t.Fatalf("provider.Name() = %q, want %q", got, want)
	}
}

func TestDefaultRegistryOpenRouter(t *testing.T) {
	t.Parallel()

	registry := DefaultRegistry()
	if _, err := registry.NewFromConfig(fakeConfig{name: OpenRouter}); err == nil || !strings.Contains(err.Error(), "OPENROUTER_API_KEY") {
		t.Fatalf("missing key error = %v, want a hint naming the variable", err)
	}
	got, err := registry.NewFromConfig(fakeConfig{name: OpenRouter, apiKey: "test-key"})
	if err != nil {
		t.Fatalf("NewFromConfig() error = %v", err)
	}
	if model := got.(*OpenRouterProvider).config.Model; model != DefaultOpenRouterImageModel {
		t.Fatalf("model = %q, want the OpenRouter default when none is configured", model)
	}
}

func TestDefaultRegistryUnsupportedProvider(t *testing.T) {
	t.Parallel()

	registry := DefaultRegistry()
	_, err := registry.NewFromConfig(fakeConfig{
		name:   OpenAI,
		apiKey: "test-key",
		model:  "unused",
	})
	if err == nil {
		t.Fatal("expected unsupported provider error")
	}
	if !strings.Contains(err.Error(), "image provider \"openai\" is not implemented") {
		t.Fatalf("error = %v, want unsupported provider error", err)
	}
}

func TestRegistryUnknownProvider(t *testing.T) {
	t.Parallel()

	registry := NewRegistry()
	_, err := registry.New("missing", fakeConfig{})
	if err == nil {
		t.Fatal("expected unknown provider error")
	}
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("error = %v, want ErrUnknownProvider", err)
	}
}

type fakeConfig struct {
	name   string
	token  string
	apiKey string
	model  string
}

func (f fakeConfig) ImageProviderName() string { return f.name }
func (f fakeConfig) GoogleAPIKey() string      { return f.apiKey }
func (f fakeConfig) OpenRouterAPIKey() string  { return f.apiKey }
func (f fakeConfig) ImageModel() string        { return f.model }
func (f fakeConfig) ImageSize() string         { return "" }
func (f fakeConfig) ComicAspectRatio() string  { return "" }

type fakeProvider struct {
	name  string
	token string
}

func (f fakeProvider) Name() string     { return f.name }
func (fakeProvider) IsAvailable() error { return nil }

func (fakeProvider) GenerateImage(context.Context, provider.ImageRequest) error { return nil }
