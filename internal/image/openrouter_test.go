package image

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.buetow.org/comicforge/internal/provider"
)

func TestOpenRouterRequestPerModelFamily(t *testing.T) {
	for _, tt := range []struct {
		model                     string
		wantSize, wantRatio, tier string
	}{
		{model: "openai/gpt-image-2.6-flare", wantSize: "1664x2496"},
		{model: "bytedance-seed/seedream-5-5", wantRatio: "2:3", tier: "2K"},
	} {
		t.Run(tt.model, func(t *testing.T) {
			var got openRouterRequest
			p := openRouterServer(t, tt.model, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-key" {
					t.Errorf("authorization = %q", r.Header.Get("Authorization"))
				}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{"data":[{"b64_json":"`+base64.StdEncoding.EncodeToString(mustJPEGBytes(t))+`"}],"usage":{"cost":0.02}}`)
			})
			out := filepath.Join(t.TempDir(), "out.png")
			req := provider.ImageRequest{Prompt: "a fox", OutputFile: out, AspectRatio: "2:3", References: [][]byte{mustPNGBytes(t)}}
			if err := p.GenerateImage(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if got.Size != tt.wantSize || got.AspectRatio != tt.wantRatio || got.Resolution != tt.tier {
				t.Fatalf("dimensions = %q/%q/%q, want %q/%q/%q", got.Size, got.AspectRatio, got.Resolution, tt.wantSize, tt.wantRatio, tt.tier)
			}
			if len(got.InputReferences) != 1 || !strings.HasPrefix(got.InputReferences[0].ImageURL.URL, "data:image/png;base64,") {
				t.Fatalf("references = %+v", got.InputReferences)
			}
			if !strings.HasSuffix(got.Prompt, "Now generate:\n\na fox") {
				t.Fatalf("prompt = %q, want the reference note followed by the page prompt", got.Prompt)
			}
			data, err := os.ReadFile(out)
			if err != nil || http.DetectContentType(data) != "image/png" {
				t.Fatalf("output must be PNG: %v", err)
			}
		})
	}
}

func TestOpenRouterErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		want      string
		permanent bool
	}{
		{"unknown model", 404, `{"error":{"message":"No model found"}}`, "No model found", true},
		{"out of credit", 402, `{"error":{"message":"Insufficient credits"}}`, "Insufficient credits", true},
		{"rate limit", 429, `{"error":{"message":"slow down"}}`, "slow down", false},
		{"proxy error page", 502, `<html>bad gateway</html>`, "HTTP 502", false},
		{"empty result", 200, `{"data":[]}`, "no image data", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := openRouterServer(t, "black-forest-labs/flux-3-1-image", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			out := filepath.Join(t.TempDir(), "out.png")
			err := p.GenerateImage(context.Background(), provider.ImageRequest{Prompt: "x", OutputFile: out})
			if err == nil || !strings.Contains(err.Error(), tt.want) || provider.IsPermanent(err) != tt.permanent {
				t.Fatalf("error = %v (permanent=%t), want %q (permanent=%t)", err, provider.IsPermanent(err), tt.want, tt.permanent)
			}
			if strings.Contains(err.Error(), "test-key") {
				t.Fatal("error leaks the API key")
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Fatal("failed request must not create output")
			}
		})
	}
}

func openRouterServer(t *testing.T, model string, handler http.HandlerFunc) *OpenRouterProvider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewOpenRouterProvider(&OpenRouterConfig{APIKey: "test-key", Model: model, endpoint: server.URL, httpClient: server.Client()})
}
