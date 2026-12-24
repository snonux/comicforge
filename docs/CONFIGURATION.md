# Configuration

[Back to README](../README.md)

ComicForge loads configuration from:

1. `--config <file>` when provided
2. `~/.config/comicforge/config.yaml`
3. `~/config.yaml`
4. `./config.yaml`

Environment variables also work. `COMICFORGE_` is the prefix, and dots in config keys become underscores. Examples:

- `COMICFORGE_API_GOOGLE_API_KEY`
- `COMICFORGE_API_OPENROUTER_API_KEY`
- `COMICFORGE_PROVIDER_TEXT`
- `COMICFORGE_MODELS_IMAGE`
- `COMICFORGE_COMIC_STORY_PAGES`
- `COMICFORGE_COMIC_GALLERY_PAGES`
- `COMICFORGE_COMIC_ASPECT_RATIO`
- `COMICFORGE_COMIC_IMAGE_SIZE`
- `COMICFORGE_COMIC_CHARACTER_SHEET`
- `COMICFORGE_COMIC_LETTERING_CHECK`
- `COMICFORGE_LANGUAGE_STORY_LANGUAGE`
- `COMICFORGE_LANGUAGE_SCRIPT`
- `COMICFORGE_PDF_DENSITY`
- `COMICFORGE_PDF_JPEG_QUALITY`
- `COMICFORGE_PDF_PRESENTATION`

If `COMICFORGE_API_GOOGLE_API_KEY` is not set, ComicForge falls back to `GOOGLE_API_KEY`. `OPENROUTER_API_KEY` is the same fallback for `COMICFORGE_API_OPENROUTER_API_KEY`.

Start from [`config.yaml.example`](../config.yaml.example). The important settings are:

```yaml
provider:
  text: gemini
  image: gemini
  tts: gemini

api:
  google_api_key: ""
  openrouter_api_key: ""

models:
  text: gemini-3.8-flash
  image: ""                     # empty = the image provider's default model
  image_text: gemini-3.8-flash  # proofreads page lettering
  tts: gemini-3.8-flash-tts

comic:
  story_pages: 5
  gallery_pages: 5
  # Layout prompts: 4 panels require at least three horizontal rows (no 2×2-only grid).
  panels_per_page: 4
  # Image aspect ratio (e.g. 16:9 widescreen, 2:3 portrait comic page).
  aspect_ratio: "16:9"
  image_size: "2K"        # 1K, 2K, or 4K
  character_sheet: true   # one extra image; keeps characters consistent
  lettering_check: true   # proofread and repair text in the artwork
  lettering_retries: 2    # repairs per page, one image each
  prompt_max_chars: 900
  page_max_retries: 5
  page_retry_base_seconds: 15

# Final PDF assembly via ImageMagick `convert` (requires ImageMagick on PATH).
pdf:
  density: 150
  # 0 = default PDF encoding; 1–100 = JPEG compression (smaller files).
  jpeg_quality: 0
  # none = full-bleed; print/book = ISO A4 portrait PDF pages (print = matte; book = aged + tilt + shadow + thick edge).
  presentation: none

language:
  story_language: English
  script: Latin

story:
  # Probability of picking the photorealistic style family when --ultra-realistic
  # / --no-ultra-realistic are unset (0.0–1.0; values outside that range are clamped).
  realistic_weight: 0.4

styles:
  comic:
    - classic comic book with bold ink outlines
    - graphic novel with dramatic shadows
  realistic:
    - ultra-realistic DSLR photography, cinematic 35mm lens
    - cinematic realism with natural light
  # Also supported (see config.yaml.example): cartoon, action_90s, manga, horror,
  # watercolor, pulp, mecha, pixel_art, ink_wash, clay.

narration:
  voices:
    - Charon
    - Fenrir
  chunk_words: 100

prompts_dir: ./prompts
```

## Providers

| Setting | Values | Key |
|---------|--------|-----|
| `provider.text`, `provider.tts` | `gemini` | Google |
| `provider.image` | `gemini` (default) | Google |
| `provider.image` | `openrouter` | OpenRouter |

A Google key is always needed, because stories, narration and the lettering check run on Gemini. With `openrouter`, page prompts and reference images are sent to OpenRouter and on to the vendor of the chosen model.

[OpenRouter](https://openrouter.ai/) serves image models from many vendors. Pick one with `models.image` or `--image-model`, for example:

- `openai/gpt-image-2.6-sunburst` (default) or `openai/gpt-image-2.6-flare`
- `bytedance-seed/seedream-5-5` (up to 2K)
- `black-forest-labs/flux-3-1-image`
- `qwen/qwen-image-3` (up to 2K, at most 3 reference images); misspelled Cyrillic lettering in our test

Prices differ a lot: a 2K page with several panels cost about $0.30 with `gpt-image-2.6-sunburst`, while the default Gemini model lists $0.05 per 2K image. ComicForge prints what OpenRouter charged for each image.

Every page is sent with up to three reference images, so the model must accept references. The current list is at `https://openrouter.ai/api/v1/images/models`. `provider.image: openai` is reserved but not implemented; use OpenRouter for OpenAI models.

To see how models draw the same scene, use the [model comparison](STYLEGRID.md#comparing-image-models).

## Character sheet and lettering check

- **Character sheet** (`comic.character_sheet`): before the cover, ComicForge draws a model sheet of all characters. Every page gets it as a reference, together with the cover and the previous page. It is saved as `<slug>_character_sheet.png` and is not part of the PDF. Skip it with `--no-character-sheet`.
- **Lettering check** (`comic.lettering_check`): `models.image_text` reads the cover, story pages and back cover. Misspelled text is repaired by editing the page, up to `comic.lettering_retries` times, and a repair is kept only if it leaves fewer mistakes. Remaining mistakes are printed as warnings. Skip it with `--no-lettering-check`.

## Style selection

When none of `--style`, `--ultra-realistic` and `--no-ultra-realistic` is set:

1. With probability `story.realistic_weight`, ComicForge picks the **realistic** (photorealistic) style family.
2. Otherwise it picks uniformly among the **non-realistic** configured families (comic, cartoon, manga, …).
3. Within the chosen family, it picks one style line at random (with a mild comic-family bias when that family is selected).

`--ultra-realistic` forces the realistic family; `--no-ultra-realistic` forces classic comic. `--style` replaces the concrete style line for story and prompt mode and turns off the random photorealistic draw; add `--ultra-realistic` to combine the two.

See [Page shape and PDF export](PDF.md) for aspect-ratio precedence and PDF settings, and [Usage](USAGE.md#vocabulary-and-language) for vocabulary and story-language alignment.
