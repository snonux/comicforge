package tts

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"google.golang.org/genai"

	"git.buetow.org/comicforge/internal/apicircuit"
	"git.buetow.org/comicforge/internal/ffmpegutil"
	"git.buetow.org/comicforge/internal/httpctx"
	"git.buetow.org/comicforge/internal/provider"
)

const (
	// DefaultModel is the Gemini TTS model used for narration.
	DefaultModel = "gemini-3.8-flash-tts"
)

// GeminiConfig configures the Gemini TTS provider.
type GeminiConfig struct {
	APIKey   string
	Model    string
	Voice    string
	Language string
}

// GeminiProvider generates MP3 audio with Gemini TTS.
type GeminiProvider struct {
	client       *genai.Client
	model        string
	voice        string
	languageCode string // for requests that do not name a language
	err          error
}

var _ provider.TTSProvider = (*GeminiProvider)(nil)

var newGeminiClient = httpctx.NewGenAIClient
var geminiGenerateContent = func(ctx context.Context, client *genai.Client, model string, contents []*genai.Content, cfg *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	return client.Models.GenerateContent(ctx, model, contents, cfg)
}

// circuitRegistry overrides the breaker registry in tests; nil uses apicircuit.DefaultRegistry.
var circuitRegistry *apicircuit.Registry

// NewGeminiProvider creates a Gemini TTS provider.
func NewGeminiProvider(cfg *GeminiConfig) *GeminiProvider {
	g := &GeminiProvider{model: DefaultModel}
	if cfg == nil {
		g.err = fmt.Errorf("tts config is required")
		return g
	}
	g.model = defaultOr(cfg.Model, DefaultModel)
	g.voice = cfg.Voice
	g.languageCode = speechLanguageCode(cfg.Language)
	if strings.TrimSpace(cfg.APIKey) == "" {
		g.err = fmt.Errorf("google API key is required for TTS")
		return g
	}
	client, err := newGeminiClient(context.Background(), &genai.ClientConfig{
		APIKey:  cfg.APIKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		g.err = fmt.Errorf("create Gemini client: %w", err)
		return g
	}
	g.client = client
	return g
}

// Name returns the provider name.
func (g *GeminiProvider) Name() string { return "gemini" }

// IsAvailable reports whether the provider was initialized successfully.
func (g *GeminiProvider) IsAvailable() error {
	if g == nil {
		return fmt.Errorf("tts provider is nil")
	}
	return g.err
}

// GenerateAudio speaks the requested text and writes it as MP3.
func (g *GeminiProvider) GenerateAudio(ctx context.Context, req provider.SpeechRequest) error {
	if g == nil {
		return fmt.Errorf("tts provider is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if g.err != nil {
		return g.err
	}
	if strings.TrimSpace(req.Text) == "" {
		return fmt.Errorf("text is required")
	}
	if strings.TrimSpace(req.OutputFile) == "" {
		return fmt.Errorf("output file is required")
	}
	voiceName := g.voice
	if strings.TrimSpace(voiceName) == "" {
		voiceName = "Aoede"
	}

	languageCode := g.languageCode
	if strings.TrimSpace(req.Language) != "" {
		languageCode = speechLanguageCode(req.Language)
	}

	speechCfg := &genai.SpeechConfig{
		VoiceConfig: &genai.VoiceConfig{
			PrebuiltVoiceConfig: &genai.PrebuiltVoiceConfig{VoiceName: voiceName},
		},
		LanguageCode: languageCode,
	}
	resp, err := apicircuit.Execute(circuitRegistry, g.Name(), apicircuit.CapabilityTTS, func() (*genai.GenerateContentResponse, error) {
		return geminiGenerateContent(ctx, g.client, g.model, speechContents(g.model, req), &genai.GenerateContentConfig{
			ResponseModalities: []string{"AUDIO"},
			SpeechConfig:       speechCfg,
		})
	})
	if err != nil {
		return fmt.Errorf("generate audio: %w", err)
	}
	data, mimeType, err := extractAudio(resp)
	if err != nil {
		return err
	}
	return writeAudioFile(ctx, data, mimeType, req.OutputFile)
}

// speechContents passes the style as metadata. Models before Gemini 3.8 have no such
// field and take directions as text in front of the transcript, whereas 3.8 would read
// that text aloud.
func speechContents(model string, req provider.SpeechRequest) []*genai.Content {
	part := &genai.Part{Text: req.Text}
	switch {
	case strings.TrimSpace(req.Style) == "":
	case strings.HasPrefix(model, "gemini-2.") || strings.HasPrefix(model, "gemini-3.1-"):
		part.Text = "Read the following text aloud. Style: " + req.Style + "\n\n" + req.Text
	default:
		part.SpeechMetadata = &genai.SpeechMetadata{Style: req.Style}
	}
	return []*genai.Content{genai.NewContentFromParts([]*genai.Part{part}, genai.RoleUser)}
}

func extractAudio(resp *genai.GenerateContentResponse) ([]byte, string, error) {
	if resp == nil || len(resp.Candidates) == 0 || resp.Candidates[0] == nil || resp.Candidates[0].Content == nil {
		return nil, "", fmt.Errorf("no audio returned")
	}
	for _, part := range resp.Candidates[0].Content.Parts {
		if part != nil && part.InlineData != nil && len(part.InlineData.Data) > 0 {
			return part.InlineData.Data, part.InlineData.MIMEType, nil
		}
	}
	return nil, "", fmt.Errorf("audio payload missing")
}

func writeAudioFile(ctx context.Context, data []byte, mimeType, outputFile string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("write audio: %w", err)
	}
	if strings.TrimSpace(outputFile) == "" {
		return fmt.Errorf("output file is required")
	}
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
	switch {
	case strings.HasPrefix(lowerMime, "audio/mpeg"), strings.HasPrefix(lowerMime, "audio/mp3"):
		if err := os.WriteFile(outputFile, data, 0o644); err != nil {
			return fmt.Errorf("write audio: %w", err)
		}
		return ctx.Err()
	case strings.HasPrefix(lowerMime, "audio/wav"), strings.HasPrefix(lowerMime, "audio/x-wav"):
		// Gemini 3.8 TTS returns WAV, whose header already describes the samples.
		return encodeToMP3(ctx, data, nil, outputFile)
	case strings.Contains(lowerMime, "audio/l16"), strings.Contains(lowerMime, "codec=pcm"), lowerMime == "":
		// Older models return bare samples, so ffmpeg must be told their layout.
		return encodeToMP3(ctx, data, rawPCMInput(lowerMime), outputFile)
	default:
		return fmt.Errorf("unsupported audio mime type %q", mimeType)
	}
}

// encodeToMP3 converts audio bytes with ffmpeg. inputArgs describe headerless input
// and stay empty for self-describing formats.
func encodeToMP3(ctx context.Context, data []byte, inputArgs []string, outputFile string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("encode audio: %w", err)
	}
	ffmpegPath, err := ffmpegutil.LookPath()
	if err != nil {
		return fmt.Errorf("ffmpeg not found for audio conversion: %w", err)
	}

	rawPath, err := writeTempAudio(data, outputFile)
	if err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(rawPath)
	}()

	return convertFileToMP3(ctx, ffmpegPath, rawPath, inputArgs, outputFile)
}

func rawPCMInput(mimeType string) []string {
	return []string{"-f", "s16le", "-ar", strconv.Itoa(pcmSampleRate(mimeType)), "-ac", "1"}
}

func pcmSampleRate(mimeType string) int {
	rate := 24000
	idx := strings.Index(mimeType, "rate=")
	if idx < 0 {
		return rate
	}
	value := mimeType[idx+len("rate="):]
	for i, r := range value {
		if r < '0' || r > '9' {
			value = value[:i]
			break
		}
	}
	if parsed, parseErr := strconv.Atoi(value); parseErr == nil && parsed > 0 {
		return parsed
	}
	return rate
}

func writeTempAudio(data []byte, outputFile string) (string, error) {
	rawFile, err := os.CreateTemp(filepath.Dir(outputFile), "comicforge-tts-*.audio")
	if err != nil {
		return "", fmt.Errorf("create temporary audio file: %w", err)
	}
	rawPath := rawFile.Name()
	if _, err := rawFile.Write(data); err != nil {
		_ = rawFile.Close()
		_ = os.Remove(rawPath)
		return "", fmt.Errorf("write temporary audio file: %w", err)
	}
	if err := rawFile.Close(); err != nil {
		_ = os.Remove(rawPath)
		return "", fmt.Errorf("close temporary audio file: %w", err)
	}
	return rawPath, nil
}

func convertFileToMP3(ctx context.Context, ffmpegPath, inputPath string, inputArgs []string, outputFile string) error {
	args := append([]string{"-y"}, inputArgs...)
	args = append(args, "-i", inputPath, "-codec:a", "libmp3lame", "-q:a", "2", outputFile)
	out, err := ffmpegutil.CommandContext(ctx, ffmpegPath, args...).CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("convert audio to mp3: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("convert audio to mp3: %w\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func defaultOr(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
