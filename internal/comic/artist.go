package comic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"git.buetow.org/comicforge/internal/provider"
)

// ArtistConfig configures comic page generation.
type ArtistConfig struct {
	ImageProvider provider.ImageProvider
	TextProvider  provider.TextProvider
	// VisionProvider proofreads page lettering; nil disables proofreading.
	VisionProvider provider.VisionProvider
	Prompts        PromptRenderer
	OutputDir      string
	Style          string
	StyleMode      string
	Styles         map[string][]string
	Theme          string
	AspectRatio    string
	Language       string
	Script         string
	UltraRealistic bool
	StoryPages     int
	GalleryPages   int
	PanelsPerPage  int
	PromptMaxChars int
	PageMaxRetries int
	PageRetryBase  time.Duration
	// CharacterSheet draws a model sheet first and passes it to every page.
	CharacterSheet bool
	// LetteringRetries is how often a page's misspelled lettering may be repaired.
	LetteringRetries int
	// DINA4PDF is true when pdf.presentation is print or book (ISO A4 portrait PDF pages).
	DINA4PDF bool
}

// Artist generates comic-book pages.
type Artist struct {
	imageProvider    provider.ImageProvider
	textProvider     provider.TextProvider
	visionProvider   provider.VisionProvider
	prompts          PromptRenderer
	outputDir        string
	style            string
	styleMode        string
	title            string // story title for the cover; empty lets the image model invent one
	styles           map[string][]string
	theme            string
	aspectRatio      string
	pageFrame        string
	language         string
	script           string
	ultraRealistic   bool
	storyPages       int
	galleryPages     int
	panelsPerPage    int
	promptMaxChars   int
	pageMaxRetries   int
	pageRetryBase    time.Duration
	dina4PDF         bool
	characterSheet   bool
	letteringRetries int
	sleep            func(context.Context, time.Duration) error
	validateImage    imageOutputValidator
	initErr          error
}

// NewArtist creates an Artist.
func NewArtist(cfg *ArtistConfig) *Artist {
	a := &Artist{
		outputDir:      ".",
		language:       "Bulgarian",
		script:         "Cyrillic",
		storyPages:     defaultStoryPagesInScript,
		galleryPages:   5,
		panelsPerPage:  defaultStoryPanelsPerPage,
		ultraRealistic: true,
		sleep:          waitForImageRetry,
		validateImage:  validateImagePromptLeakage,
	}
	if cfg == nil {
		a.initErr = fmt.Errorf("artist config is required")
		return a
	}

	a.configure(cfg)

	if a.imageProvider == nil {
		a.initErr = fmt.Errorf("%w: image provider", ErrMissingProvider)
	}
	if a.prompts == nil {
		a.initErr = errorsJoin(a.initErr, fmt.Errorf("%w: prompt renderer", ErrMissingProvider))
	}
	return a
}

// configure copies cfg over the defaults set by NewArtist.
func (a *Artist) configure(cfg *ArtistConfig) {
	a.imageProvider = cfg.ImageProvider
	a.textProvider = cfg.TextProvider
	a.visionProvider = cfg.VisionProvider
	a.characterSheet = cfg.CharacterSheet
	a.letteringRetries = cfg.LetteringRetries
	a.prompts = cfg.Prompts
	a.outputDir = orDefault(cfg.OutputDir, a.outputDir)
	a.style = cfg.Style
	a.styleMode = orDefault(cfg.StyleMode, styleModeComic)
	a.styles = cloneStyleMap(cfg.Styles)
	a.theme = cfg.Theme
	a.aspectRatio = orDefault(cfg.AspectRatio, comicPageAspectRatio)
	a.pageFrame = DescribePageFrame(a.aspectRatio)
	a.language = orDefault(cfg.Language, a.language)
	a.script = orDefault(cfg.Script, a.script)
	a.ultraRealistic = cfg.UltraRealistic
	if cfg.StoryPages > 0 {
		a.storyPages = cfg.StoryPages
	}
	if cfg.GalleryPages >= 0 {
		a.galleryPages = cfg.GalleryPages
	}
	if cfg.PanelsPerPage > 0 {
		a.panelsPerPage = cfg.PanelsPerPage
	}
	a.promptMaxChars = normalizePositive(cfg.PromptMaxChars, comicPromptMaxChars)
	a.pageMaxRetries = normalizePositive(cfg.PageMaxRetries, pageMaxRetries)
	if cfg.PageRetryBase > 0 {
		a.pageRetryBase = cfg.PageRetryBase
	} else {
		a.pageRetryBase = pageRetryBase
	}
	a.dina4PDF = cfg.DINA4PDF
}

// DrawComicPages renders the cover, story pages, gallery pages, and back cover.
// It returns the pages in reading order; the character sheet is not one of them.
func (a *Artist) DrawComicPages(ctx context.Context, storyText, bible, titleSlug string, entries []WordEntry, panelScript [][]string) ([]string, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	style := a.style
	if style == "" {
		style = pickStyle(a.styles, a.styleMode)
	}
	fmt.Printf("  Comic style: %s\n", style)

	resolvedBible, blurb, err := a.resolveHelperTexts(ctx, storyText, bible)
	if err != nil {
		return nil, err
	}
	refs := &referenceSet{}
	if err := a.drawCharacterSheet(ctx, titleSlug, style, resolvedBible, refs); err != nil {
		return nil, err
	}

	var paths []string
	for i, job := range a.pageJobs(storyText, style, resolvedBible, blurb, titleSlug, entries, panelScript) {
		path, err := a.renderPage(ctx, job, refs.images())
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
		img, readErr := os.ReadFile(path)
		if readErr != nil {
			fmt.Printf("  Warning: %s cannot serve as a reference: %v\n", job.label, readErr)
			continue
		}
		if i == 0 {
			refs.pin(img) // the cover sets the look of the whole comic
		} else {
			refs.setLatest(img)
		}
	}
	return paths, nil
}

// drawCharacterSheet renders the model sheet and pins it as a reference. The comic can
// do without one, so only cancellation and permanent failures, which would hit every
// page as well, stop the run.
func (a *Artist) drawCharacterSheet(ctx context.Context, titleSlug, style, bible string, refs *referenceSet) error {
	if !a.characterSheet || strings.TrimSpace(bible) == "" {
		return nil
	}
	path, err := a.renderPage(ctx, pageJob{
		fileName: titleSlug + "_character_sheet",
		template: characterSheetTemplate,
		label:    "character sheet",
		data: map[string]any{
			"Style":                   localizedStylePrompt(style, a.language, a.script),
			"Bible":                   bible,
			"RenderingRequirement":    a.renderingRequirement(),
			"RenderingRequirementEnd": a.renderingRequirementEnd(),
		},
		// Several full-body views side by side need width, whatever the page shape.
		aspectRatio: characterSheetAspectRatio,
	}, nil)
	if err != nil {
		if (ctx != nil && ctx.Err() != nil) || provider.IsPermanent(err) {
			return err
		}
		fmt.Printf("  Warning: continuing without a character sheet: %v\n", err)
		return nil
	}
	img, err := os.ReadFile(path)
	if err != nil {
		fmt.Printf("  Warning: continuing without a character sheet: %v\n", err)
		return nil
	}
	refs.pin(img)
	return nil
}

// pageJobs lists the comic's pages in reading order, starting with the cover.
func (a *Artist) pageJobs(storyText, style, bible, blurb, titleSlug string, entries []WordEntry, panelScript [][]string) []pageJob {
	jobs := []pageJob{{
		fileName:  titleSlug + "_cover",
		template:  coverPromptTemplate,
		label:     "cover page",
		data:      a.coverPromptData(storyText, style, bible),
		lettering: strings.TrimSpace(a.title + "\n" + localizedBrandName(a.language, a.script) + "\n" + storyText),
	}}
	for i, section := range splitIntoSections(storyText, a.storyPages) {
		script := strings.Join(pageScriptForPage(panelScript, i), "\n")
		jobs = append(jobs, pageJob{
			fileName:  fmt.Sprintf("%s_page_%d", titleSlug, i+1),
			template:  storyPagePromptTemplate,
			label:     fmt.Sprintf("story page %d", i+1),
			data:      a.storyPagePromptData(section, i+1, style, bible, entries, panelScript),
			lettering: strings.TrimSpace(script + "\n" + section + "\n" + buildWordList(entries, "")),
		})
	}
	for i := 1; i <= a.galleryPages; i++ {
		jobs = append(jobs, pageJob{
			fileName: fmt.Sprintf("%s_gallery_%d", titleSlug, i),
			template: galleryPagePromptTemplate,
			label:    fmt.Sprintf("gallery page %d/%d", i, a.galleryPages),
			data:     a.galleryPromptData(style, bible, i),
		})
	}
	return append(jobs, pageJob{
		fileName:  titleSlug + "_back",
		template:  backCoverPromptTemplate,
		label:     "back cover",
		data:      a.backPromptData(storyText, style, bible, blurb),
		lettering: strings.Join([]string{blurb, localizedBrandName(a.language, a.script), storyText}, "\n"),
	})
}

func (a *Artist) ready() error {
	if a == nil {
		return fmt.Errorf("artist is nil")
	}
	if a.initErr != nil {
		return a.initErr
	}
	return nil
}

func (a *Artist) generatePromptImage(ctx context.Context, prompt, outputFile string) error {
	renderedPrompt, err := a.prompts.RenderPrompt(manualPromptTemplate, a.manualPromptData(prompt))
	if err != nil {
		return fmt.Errorf("render manual prompt: %w", err)
	}
	return a.generateWithRetry(ctx, provider.ImageRequest{
		Prompt:      renderedPrompt,
		OutputFile:  outputFile,
		AspectRatio: a.aspectRatio,
	}, "manual prompt image")
}

// resolveHelperTexts returns the character bible and the back-cover blurb.
func (a *Artist) resolveHelperTexts(ctx context.Context, storyText, prebuiltBible string) (string, string, error) {
	bible := strings.TrimSpace(prebuiltBible)
	if bible != "" {
		fmt.Printf("  Character bible ready (%d chars)\n", len(bible))
	}
	if a.textProvider == nil {
		return bible, "", nil
	}
	systemPrompt, err := a.prompts.RenderPrompt(blurbSystemTemplate, map[string]any{
		"StoryText":    storyText,
		"Language":     a.language,
		"LanguageName": localizedLanguageName(a.language, a.script),
		"Script":       a.script,
		"ScriptName":   localizedScriptName(a.script),
	})
	if err != nil {
		return "", "", fmt.Errorf("render blurb prompt: %w", err)
	}
	blurb, err := a.generateBlurb(ctx, systemPrompt+"\n\n"+storyText)
	if err != nil {
		// The back cover works with an empty box, so this must not stop the comic.
		fmt.Printf("  Warning: continuing without a back-cover blurb: %v\n", err)
		return bible, "", nil
	}
	fmt.Printf("  Back-cover blurb ready (%d chars)\n", len(blurb))
	return bible, blurb, nil
}

// generateBlurb asks for the blurb and rejects text that must not be printed.
func (a *Artist) generateBlurb(ctx context.Context, prompt string) (string, error) {
	callCtx, cancel := withTimeout(ctx, helperTimeout)
	defer cancel()
	text, err := a.textProvider.GenerateText(callCtx, prompt)
	if err != nil {
		return "", err
	}
	blurb := strings.TrimSpace(text)
	if err := validateTextScript("back-cover blurb", blurb, a.script); err != nil {
		return "", err
	}
	if err := validateNoPromptLeakage("back-cover blurb", blurb); err != nil {
		return "", err
	}
	return blurb, nil
}

func (a *Artist) coverPromptData(storyText, style, bible string) map[string]any {
	return map[string]any{
		"Language":                a.language,
		"LanguageName":            localizedLanguageName(a.language, a.script),
		"Script":                  a.script,
		"ScriptName":              localizedScriptName(a.script),
		"PageFrame":               a.pageFrame,
		"DINA4PDF":                a.dina4PDF,
		"Style":                   localizedStylePrompt(style, a.language, a.script),
		"Bible":                   bible,
		"Title":                   strings.TrimSpace(a.title),
		"Subtitle":                localizedBrandName(a.language, a.script),
		"StoryText":               storyText,
		"RenderingRequirement":    a.renderingRequirement(),
		"RenderingRequirementEnd": a.renderingRequirementEnd(),
	}
}

func (a *Artist) storyPagePromptData(section string, pageNum int, style, bible string, entries []WordEntry, panelScript [][]string) map[string]any {
	return map[string]any{
		"Language":                a.language,
		"LanguageName":            localizedLanguageName(a.language, a.script),
		"Script":                  a.script,
		"ScriptName":              localizedScriptName(a.script),
		"PageFrame":               a.pageFrame,
		"Style":                   localizedStylePrompt(style, a.language, a.script),
		"Bible":                   bible,
		"Words":                   buildWordList(entries, ""),
		"PageNum":                 pageNum,
		"TotalPages":              a.storyPages,
		"PanelsPerPage":           a.panelsPerPage,
		"RequiredDialoguePanels":  requiredDialoguePanels(a.panelsPerPage),
		"TotalPanels":             a.storyPages * a.panelsPerPage,
		"PanelLabelsText":         panelLabelsText(a.panelsPerPage),
		"PanelLayout":             buildPanelLayout(section, pageScriptForPage(panelScript, pageNum-1), a.panelsPerPage, a.promptMaxChars),
		"RenderingRequirement":    a.renderingRequirement(),
		"RenderingRequirementEnd": a.renderingRequirementEnd(),
	}
}

func (a *Artist) galleryPromptData(style, bible string, galleryNum int) map[string]any {
	return map[string]any{
		"Language":                a.language,
		"LanguageName":            localizedLanguageName(a.language, a.script),
		"Script":                  a.script,
		"ScriptName":              localizedScriptName(a.script),
		"PageFrame":               a.pageFrame,
		"DINA4PDF":                a.dina4PDF,
		"Style":                   localizedStylePrompt(style, a.language, a.script),
		"Bible":                   bible,
		"GalleryNum":              galleryNum,
		"TotalGalleryPages":       a.galleryPages,
		"Pose":                    galleryPoses[(galleryNum-1)%len(galleryPoses)],
		"RenderingRequirement":    a.renderingRequirement(),
		"RenderingRequirementEnd": a.renderingRequirementEnd(),
	}
}

func (a *Artist) backPromptData(storyText, style, bible, blurb string) map[string]any {
	return map[string]any{
		"Language":                a.language,
		"LanguageName":            localizedLanguageName(a.language, a.script),
		"Script":                  a.script,
		"ScriptName":              localizedScriptName(a.script),
		"PageFrame":               a.pageFrame,
		"DINA4PDF":                a.dina4PDF,
		"Style":                   localizedStylePrompt(style, a.language, a.script),
		"Bible":                   bible,
		"BlurbBox":                blurbBoxInstruction(blurb),
		"SeriesTitle":             localizedBrandName(a.language, a.script),
		"StoryText":               storyText,
		"RenderingRequirement":    a.renderingRequirement(),
		"RenderingRequirementEnd": a.renderingRequirementEnd(),
	}
}

func (a *Artist) manualPromptData(prompt string) map[string]any {
	return map[string]any{
		"Prompt":                  strings.TrimSpace(prompt),
		"PageFrame":               a.pageFrame,
		"Style":                   localizedStylePrompt(a.style, a.language, a.script),
		"Theme":                   a.theme,
		"RenderingRequirement":    a.renderingRequirement(),
		"RenderingRequirementEnd": a.renderingRequirementEnd(),
	}
}

func (a *Artist) renderingRequirement() string {
	if a.ultraRealistic {
		text, err := a.prompts.RenderPrompt(renderingRequirementPrompt, nil)
		if err == nil {
			return text
		}
	}
	return ""
}

func (a *Artist) renderingRequirementEnd() string {
	if a.ultraRealistic {
		text, err := a.prompts.RenderPrompt(renderingRequirementEndPrompt, nil)
		if err == nil {
			return text
		}
	}
	return ""
}

func pageScriptForPage(panelScript [][]string, idx int) []string {
	if idx < 0 || idx >= len(panelScript) {
		return nil
	}
	return panelScript[idx]
}

func buildPanelLayout(section string, pagePanels []string, panelCount, promptMaxChars int) string {
	panelCount = normalizePositive(panelCount, defaultStoryPanelsPerPage)
	if len(pagePanels) == panelCount && allPanelsPresent(pagePanels) {
		var sb strings.Builder
		sb.WriteString(panelLayoutLead(panelCount))
		sb.WriteString(" The panels must tell the scene in sequence and remain visually distinct from each other.\n")
		for i, panel := range pagePanels {
			if panel == "" {
				continue
			}
			fmt.Fprintf(&sb, "Panel %s: %s\n", panelLabel(i), panel)
		}
		return sb.String()
	}

	excerpt := strings.TrimSpace(section)
	promptMaxChars = normalizePositive(promptMaxChars, comicPromptMaxChars)
	if utf8.RuneCountInString(excerpt) > promptMaxChars {
		excerpt = string([]rune(excerpt)[:promptMaxChars])
		if idx := strings.LastIndex(excerpt, " "); idx > 0 {
			excerpt = excerpt[:idx]
		}
		excerpt += "…"
	}
	return panelLayoutLead(panelCount) + " The panels must tell the story in sequence from beginning to end and remain visually distinct.\n" +
		"Story excerpt:\n\n" + excerpt + "\n"
}

func allPanelsPresent(pagePanels []string) bool {
	for _, panel := range pagePanels {
		if strings.TrimSpace(panel) == "" {
			return false
		}
	}
	return true
}

func panelLayoutLead(panelCount int) string {
	switch panelCount {
	case 1:
		return "Divide the image into exactly 1 distinct panel."
	case 2:
		return "Divide the image into exactly 2 distinct panels in a balanced two-panel layout."
	case 3:
		return "Divide the image into exactly 3 distinct panels in three horizontal rows (three stacked tiers, one panel per row)."
	case 4:
		return "Divide the image into exactly 4 distinct panels in a layout with AT LEAST THREE horizontal rows — for example four stacked tiers (one panel per row), or banding such as 2+1+1, 1+2+1, or 1+1+2. Do NOT use a 2×2 grid with only two rows."
	case 5:
		return "Divide the image into exactly 5 distinct panels in a layout with at least three horizontal rows (for example 2+2+1, 1+2+2, or 2+1+2 banding)."
	case 6:
		return "Divide the image into exactly 6 distinct panels in a 3-row × 2-column grid (three horizontal rows, two panels wide), or another layout with at least three horizontal rows."
	default:
		return fmt.Sprintf("Divide the image into exactly %d distinct panels in a balanced grid with at least three horizontal rows.", panelCount)
	}
}

func blurbBoxInstruction(blurb string) string {
	if strings.TrimSpace(blurb) == "" {
		return "a rectangular text box near the bottom with a white or cream background and a thin black border, styled like a classic back-cover synopsis box"
	}
	return fmt.Sprintf("a rectangular text box near the bottom with a white or cream background and a thin black border, displaying this italic text:\n    %q", blurb)
}

func errorsJoin(errs ...error) error {
	var filtered []error
	for _, err := range errs {
		if err != nil {
			filtered = append(filtered, err)
		}
	}
	return errors.Join(filtered...)
}
