package comic

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"git.buetow.org/comicforge/internal/provider"
)

// letteringIssue is one piece of misspelled or garbled text in a page.
type letteringIssue struct {
	Seen     string `json:"seen"`
	Expected string `json:"expected"`
}

func (i letteringIssue) String() string {
	return fmt.Sprintf("%q should be %q", i.Seen, i.Expected)
}

// proofreadPage has a vision model read the finished page and asks the image model to
// repair misspelled text in place. A repair is kept only when it leaves fewer
// mistakes. Problems here only produce warnings: a typo, or an unavailable checker,
// must not discard a page that is otherwise done.
func (a *Artist) proofreadPage(ctx context.Context, page provider.ImageRequest, job pageJob) {
	if a.visionProvider == nil {
		return
	}
	issues, err := a.findLetteringIssues(ctx, page.OutputFile, job)
	if ctx.Err() != nil {
		return // the run is being stopped, which says nothing about the page
	}
	if err != nil {
		fmt.Printf("  Warning: could not proofread %s: %v\n", job.label, err)
		return
	}
	for attempt := 1; attempt <= a.letteringRetries && len(issues) > 0; attempt++ {
		fmt.Printf("  Lettering in %s has %d mistake(s): %s; repair %d/%d...\n", job.label, len(issues), joinIssues(issues), attempt, a.letteringRetries)
		remaining, err := a.repairLettering(ctx, page, job, issues)
		if err != nil {
			fmt.Printf("  Warning: lettering repair of %s failed: %v\n", job.label, err)
			break
		}
		issues = remaining
	}
	if len(issues) > 0 {
		fmt.Printf("  Warning: %s still has lettering mistakes: %s\n", job.label, joinIssues(issues))
		return
	}
	fmt.Printf("  Lettering of %s is clean\n", job.label)
}

// repairLettering draws a corrected copy next to the page and swaps it in only if it
// reads better. It returns the mistakes left in whichever version was kept.
func (a *Artist) repairLettering(ctx context.Context, page provider.ImageRequest, job pageJob, issues []letteringIssue) ([]letteringIssue, error) {
	source, err := os.ReadFile(page.OutputFile)
	if err != nil {
		return issues, err
	}
	prompt, err := a.prompts.RenderPrompt(letteringFixTemplate, map[string]any{
		"Issues":       issues,
		"LanguageName": localizedLanguageName(a.language, a.script),
		"ScriptName":   localizedScriptName(a.script),
	})
	if err != nil {
		return issues, err
	}
	candidate := strings.TrimSuffix(page.OutputFile, ".png") + ".repair.tmp"
	defer func() { _ = os.Remove(candidate) }()
	repair := provider.ImageRequest{
		Prompt:      prompt,
		OutputFile:  candidate,
		AspectRatio: page.AspectRatio,
		References:  [][]byte{source},
		Edit:        true,
	}
	if err = a.attemptImage(ctx, repair, job.label+" lettering repair"); err != nil {
		return issues, err
	}
	remaining, err := a.findLetteringIssues(ctx, candidate, job)
	if err != nil {
		return issues, err
	}
	if len(remaining) >= len(issues) {
		return issues, nil
	}
	if err := os.Rename(candidate, page.OutputFile); err != nil {
		return issues, err
	}
	return remaining, nil
}

func (a *Artist) findLetteringIssues(ctx context.Context, path string, job pageJob) ([]letteringIssue, error) {
	img, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	prompt, err := a.prompts.RenderPrompt(letteringCheckTemplate, map[string]any{
		"LanguageName": localizedLanguageName(a.language, a.script),
		"ScriptName":   localizedScriptName(a.script),
		"SourceText":   job.lettering,
	})
	if err != nil {
		return nil, err
	}
	callCtx, cancel := withTimeout(ctx, helperTimeout)
	defer cancel()
	answer, err := a.visionProvider.GenerateTextFromImage(callCtx, prompt, img)
	if err != nil {
		return nil, err
	}
	return parseLetteringIssues(answer)
}

// parseLetteringIssues reads the JSON object in the model's answer, which may be
// wrapped in prose or a code fence. Entries without an actual change are dropped, so
// they cannot trigger a paid repair.
func parseLetteringIssues(answer string) ([]letteringIssue, error) {
	start, end := strings.IndexByte(answer, '{'), strings.LastIndexByte(answer, '}')
	if start < 0 || end < start {
		return nil, fmt.Errorf("proofreader returned no JSON: %q", compactTextSnippet(answer))
	}
	var parsed struct {
		Issues []letteringIssue `json:"issues"`
	}
	if err := json.Unmarshal([]byte(answer[start:end+1]), &parsed); err != nil {
		return nil, fmt.Errorf("proofreader returned invalid JSON: %w", err)
	}
	var issues []letteringIssue
	for _, issue := range parsed.Issues {
		seen, expected := strings.TrimSpace(issue.Seen), strings.TrimSpace(issue.Expected)
		if seen != "" && !strings.EqualFold(seen, expected) {
			issues = append(issues, letteringIssue{Seen: seen, Expected: expected})
		}
	}
	return issues, nil
}

func joinIssues(issues []letteringIssue) string {
	parts := make([]string, len(issues))
	for i, issue := range issues {
		parts[i] = issue.String()
	}
	return strings.Join(parts, "; ")
}
