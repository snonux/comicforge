package provider

import (
	"errors"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	t.Parallel()

	if got, want := NormalizeName(" Gemini "), Gemini; got != want {
		t.Fatalf("NormalizeName() = %q, want %q", got, want)
	}
}

func TestIsNil(t *testing.T) {
	t.Parallel()

	var pointer *fakeTTSConfig
	var config TTSConfig
	for name, tc := range map[string]struct {
		value any
		want  bool
	}{
		"untyped nil":          {nil, true},
		"nil interface":        {config, true},
		"interface around nil": {TTSConfig(pointer), true},
		"value":                {fakeTTSConfig{}, false},
		"pointer":              {&fakeTTSConfig{}, false},
	} {
		if got := IsNil(tc.value); got != tc.want {
			t.Errorf("IsNil(%s) = %t, want %t", name, got, tc.want)
		}
	}
}

func TestRegistryUnknownProvider(t *testing.T) {
	t.Parallel()

	registry := NewRegistry[TTSProvider, TTSConfig]()
	_, err := registry.New("missing", fakeTTSConfig{})
	if err == nil {
		t.Fatal("expected unknown provider error")
	}
	if !errors.Is(err, ErrUnknownProvider) {
		t.Fatalf("error = %v, want ErrUnknownProvider", err)
	}
}

type fakeTTSConfig struct{}

func (fakeTTSConfig) TTSProviderName() string { return "missing" }
