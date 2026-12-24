package comic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.buetow.org/comicforge/internal/provider"
)

// scriptedVision returns one prepared answer per image it is shown.
type scriptedVision struct {
	answers []string
	images  []string
}

func (v *scriptedVision) Name() string { return "scripted-vision" }
func (v *scriptedVision) GenerateTextFromImage(_ context.Context, _ string, image []byte) (string, error) {
	v.images = append(v.images, string(image))
	answer := v.answers[min(len(v.images), len(v.answers))-1]
	if answer == "" {
		return "", errors.New("vision unavailable")
	}
	return answer, nil
}

// versionedImageProvider writes "v1", "v2", ... and records its requests.
type versionedImageProvider struct{ requests []provider.ImageRequest }

func (p *versionedImageProvider) Name() string       { return "versioned-image" }
func (p *versionedImageProvider) IsAvailable() error { return nil }
func (p *versionedImageProvider) GenerateImage(_ context.Context, req provider.ImageRequest) error {
	p.requests = append(p.requests, req)
	return os.WriteFile(req.OutputFile, []byte{'v', byte('0' + len(p.requests))}, 0o644)
}

func TestProofreadPage(t *testing.T) {
	const clean = `{"issues":[]}`
	one := `{"issues":[{"seen":"Здарвей","expected":"Здравей"}]}`
	two := `{"issues":[{"seen":"Здарвей","expected":"Здравей"},{"seen":"кокта","expected":"котка"}]}`
	for _, tt := range []struct {
		name     string
		answers  []string
		wantFile string
		wantDraw int
	}{
		{"clean page", []string{clean}, "v1", 1},
		{"repaired", []string{one, clean}, "v2", 2},
		{"repair makes it worse", []string{one, two, two}, "v1", 3},
		{"partly repaired", []string{two, one, one}, "v2", 3},
		{"checker unavailable", []string{""}, "v1", 1},
		{"checker talks nonsense", []string{"looks fine to me"}, "v1", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			images := &versionedImageProvider{}
			a := NewArtist(&ArtistConfig{
				ImageProvider: images, VisionProvider: &scriptedVision{answers: tt.answers},
				Prompts: fakePromptRenderer{}, OutputDir: dir, LetteringRetries: 2, AspectRatio: "2:3",
			})
			stubArtistSeams(a)
			path, err := a.renderPage(context.Background(), pageJob{fileName: "p", template: coverPromptTemplate, label: "p", lettering: "текст"}, nil)
			if err != nil {
				t.Fatalf("lettering problems must not fail the page: %v", err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != tt.wantFile {
				t.Fatalf("kept %q, %v; want %q", got, err, tt.wantFile)
			}
			if len(images.requests) != tt.wantDraw {
				t.Fatalf("image calls = %d, want %d", len(images.requests), tt.wantDraw)
			}
			for _, req := range images.requests[1:] {
				if !req.Edit || len(req.References) != 1 || req.AspectRatio != "2:3" {
					t.Fatalf("repair request = %+v, want an edit of the page", req)
				}
			}
			leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
			if len(leftovers) != 0 {
				t.Fatalf("temporary repairs remain: %v", leftovers)
			}
		})
	}
}

func TestTextFreePagesAreNotProofread(t *testing.T) {
	vision := &scriptedVision{answers: []string{`{"issues":[]}`}}
	a := NewArtist(&ArtistConfig{
		ImageProvider: &versionedImageProvider{}, VisionProvider: vision, Prompts: fakePromptRenderer{},
		OutputDir: t.TempDir(), CharacterSheet: true, StoryPages: 1, GalleryPages: 2,
	})
	stubArtistSeams(a)
	if _, err := a.DrawComicPages(context.Background(), "история", "библия", "slug", nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(vision.images) != 3 {
		t.Fatalf("proofread %d images, want cover, story page and back cover", len(vision.images))
	}
}

func TestParseLetteringIssues(t *testing.T) {
	t.Parallel()

	got, err := parseLetteringIssues("```json\n" + `{"issues":[{"seen":"ФАР","expected":"фар"},{"seen":"","expected":"x"},{"seen":" бура ","expected":"буря"},{"seen":"ъгкл","expected":""}]}` + "\n```")
	if err != nil || joinIssues(got) != `"бура" should be "буря"; "ъгкл" should be ""` {
		t.Fatalf("issues = %v, %v; want only real changes", got, err)
	}
	for _, bad := range []string{"", "}{", `{"issues": 3}`} {
		if _, err := parseLetteringIssues(bad); err == nil {
			t.Errorf("parseLetteringIssues(%q) must fail", bad)
		}
	}
	if !strings.Contains(joinIssues(got), "буря") {
		t.Error("issues must name the correction")
	}
}
