package image

import (
	"fmt"

	"git.buetow.org/comicforge/internal/provider"
)

// Config exposes the configured image provider settings.
type Config interface {
	provider.ImageConfig
	GoogleAPIKey() string
	OpenRouterAPIKey() string
	// ImageModel may be empty, which selects the provider's own default.
	ImageModel() string
	ImageSize() string
	ComicAspectRatio() string
}

// Registry resolves provider names to factories.
type Registry struct {
	*provider.Registry[Provider, Config]
}

// NewRegistry creates an empty image-provider registry.
func NewRegistry() *Registry {
	return &Registry{
		Registry: provider.NewRegistry[Provider, Config](),
	}
}

// DefaultRegistry returns the built-in image provider registry.
func DefaultRegistry() *Registry {
	registry := NewRegistry()
	registry.Register(Gemini, func(cfg Config) (Provider, error) {
		return available(NewGeminiProvider(&GeminiConfig{
			APIKey:      cfg.GoogleAPIKey(),
			Model:       cfg.ImageModel(),
			AspectRatio: cfg.ComicAspectRatio(),
			Size:        cfg.ImageSize(),
		}))
	})
	registry.Register(OpenRouter, func(cfg Config) (Provider, error) {
		return available(NewOpenRouterProvider(&OpenRouterConfig{
			APIKey:      cfg.OpenRouterAPIKey(),
			Model:       cfg.ImageModel(),
			AspectRatio: cfg.ComicAspectRatio(),
			Size:        cfg.ImageSize(),
		}))
	})
	registry.Register(OpenAI, func(Config) (Provider, error) {
		// OpenRouter already serves these models, so point there instead of failing
		// with a dead end.
		return nil, fmt.Errorf("image provider %q is not implemented; use %q with model %q", OpenAI, OpenRouter, DefaultOpenRouterImageModel)
	})
	return registry
}

// available returns p only when its setup succeeded.
func available(p Provider) (Provider, error) {
	if err := p.IsAvailable(); err != nil {
		return nil, err
	}
	return p, nil
}

// NewFromConfig resolves the provider name from cfg and constructs it.
func (r *Registry) NewFromConfig(cfg Config) (Provider, error) {
	if r == nil || r.Registry == nil {
		return nil, fmt.Errorf("image registry is required")
	}
	if provider.IsNil(cfg) {
		return nil, fmt.Errorf("image config is required")
	}
	return r.New(cfg.ImageProviderName(), cfg)
}
