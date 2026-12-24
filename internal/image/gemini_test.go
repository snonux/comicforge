package image

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/genai"

	"git.buetow.org/comicforge/internal/provider"
)

func TestGeminiProviderNoAPIKey(t *testing.T) {
	t.Parallel()

	p := NewGeminiProvider(&GeminiConfig{})
	var genErr *GenerationError
	if err := p.IsAvailable(); !errors.As(err, &genErr) || genErr.Code != "NO_API_KEY" {
		t.Fatalf("IsAvailable() = %v, want NO_API_KEY", err)
	}
	err := p.GenerateImage(context.Background(), provider.ImageRequest{Prompt: "x", OutputFile: "y"})
	if !provider.IsPermanent(err) {
		t.Fatalf("a missing key must not be retried: %v", err)
	}
}

func TestGeminiProviderSendsAspectRatioAndSize(t *testing.T) {
	for _, tt := range []struct {
		name, model, size, override string
		wantRatio, wantSize         string
	}{
		{name: "defaults", wantRatio: "1:1", wantSize: "2K"},
		{name: "configured size and ratio override", size: "4K", override: "2:3", wantRatio: "2:3", wantSize: "4K"},
		{name: "fixed-resolution model", model: "gemini-2.5-flash-image", wantRatio: "1:1", wantSize: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got struct {
				GenerationConfig struct {
					ImageConfig struct{ AspectRatio, ImageSize string }
				}
			}
			p := NewGeminiProvider(&GeminiConfig{
				APIKey: "test-key", Model: tt.model, AspectRatio: "1:1", Size: tt.size,
				newClient: func(ctx context.Context, cfg *genai.ClientConfig) (*genai.Client, error) {
					cfg.HTTPClient = &http.Client{Transport: promptTestTransport(func(req *http.Request) (*http.Response, error) {
						if err := json.NewDecoder(req.Body).Decode(&got); err != nil {
							t.Error(err)
						}
						body := `{"candidates":[{"content":{"parts":[{"inlineData":{"data":"` + base64.StdEncoding.EncodeToString(mustJPEGBytes(t)) + `"}}]}}]}`
						return promptTestResponse(http.StatusOK, body), nil
					})}
					return genai.NewClient(ctx, cfg)
				},
			})
			req := provider.ImageRequest{Prompt: "a fox", OutputFile: filepath.Join(t.TempDir(), "out.png"), AspectRatio: tt.override}
			if err := p.GenerateImage(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			image := got.GenerationConfig.ImageConfig
			if image.AspectRatio != tt.wantRatio || image.ImageSize != tt.wantSize {
				t.Fatalf("image config = %+v, want ratio %q and size %q", image, tt.wantRatio, tt.wantSize)
			}
		})
	}
}

func TestGeminiProviderRetriesServerErrors(t *testing.T) {
	p := newPromptTestProvider(t, func(*http.Request) (*http.Response, error) {
		return promptTestResponse(http.StatusServiceUnavailable, `{"error":{"code":503,"message":"overloaded","status":"UNAVAILABLE"}}`), nil
	})
	err := p.GenerateImage(context.Background(), provider.ImageRequest{Prompt: "x", OutputFile: filepath.Join(t.TempDir(), "x.png")})
	if err == nil || provider.IsPermanent(err) {
		t.Fatalf("overload error = %v, want a retryable failure", err)
	}
}

func TestExtractGeneratedImage(t *testing.T) {
	t.Parallel()

	want := mustPNGBytes(t)
	image := func(data []byte, thought bool) *genai.Part {
		return &genai.Part{InlineData: &genai.Blob{Data: data}, Thought: thought}
	}
	resp := &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{
		Content: &genai.Content{Parts: []*genai.Part{image([]byte("draft"), true), {Text: "done"}, image(want, false)}},
	}}}
	got, err := extractGeneratedImage(resp)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("extractGeneratedImage() = %q, %v; want the final image, not the draft", got, err)
	}

	blocked := &genai.GenerateContentResponse{Candidates: []*genai.Candidate{{FinishReason: "IMAGE_SAFETY"}}}
	if _, err := extractGeneratedImage(blocked); err == nil || !strings.Contains(err.Error(), "IMAGE_SAFETY") {
		t.Fatalf("blocked response error = %v, want the finish reason", err)
	}
	if _, err := extractGeneratedImage(nil); err == nil {
		t.Fatal("expected an error for a nil response")
	}
}
