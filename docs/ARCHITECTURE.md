# ComicForge Architecture

This document describes the architecture of **ComicForge**, a Go CLI application that generates AI-powered comic books from vocabulary word lists or direct prompts.

## Table of Contents

1. [High-Level Overview](#high-level-overview)
2. [System Architecture](#system-architecture)
3. [Package Structure](#package-structure)
4. [Data Flow](#data-flow)
5. [Provider Architecture](#provider-architecture)
6. [Configuration System](#configuration-system)
7. [Comic Generation Pipeline](#comic-generation-pipeline)
8. [Key Design Patterns](#key-design-patterns)

---

## High-Level Overview

ComicForge is a command-line tool that orchestrates multiple AI providers to produce complete comic books. Given a vocabulary file containing words in a target language, it:

1. Generates a story incorporating those words
2. Creates a character bible for visual consistency
3. Renders comic pages (cover, story pages, gallery, back cover)
4. Assembles a PDF
5. Optionally generates cinematic audio narration

---

## System Architecture

```mermaid
graph TB
    subgraph CLI["Command Layer"]
        CMD["cmd/comicforge/main.go<br/>Minimal bootstrap"]
        CLI_GO["cmd/comicforge/cli.go<br/>Cobra flags & wiring"]
    end

    subgraph Internal["Internal Packages"]
        CFG["internal/config<br/>Configuration loading"]
        PRV["internal/provider<br/>Provider interfaces"]
        COM["internal/comic<br/>Generation pipeline"]
        IMG["internal/image<br/>Image providers"]
        TXT["internal/text<br/>Text providers"]
        TTS["internal/tts<br/>TTS providers"]
        VOC["internal/vocab<br/>Vocabulary parsing"]
        HTP["internal/httpctx<br/>HTTP/GenAI clients"]
        FF["internal/ffmpegutil<br/>ffmpeg lookup/flags"]
        SG["internal/stylegrid<br/>Style montage helper"]
        CIR["internal/apicircuit<br/>Circuit breakers"]
    end

    subgraph External["External Services"]
        GEMINI["Google Gemini API<br/>(Text, Image, TTS)"]
        OPENROUTER["OpenRouter API<br/>(Images from other vendors)"]
        FS["Local Filesystem<br/>(Output, PDFs, Audio)"]
        IM["ImageMagick convert/montage"]
        FFMPEG["ffmpeg"]
    end

    CMD --> CLI_GO
    CLI_GO --> CFG
    CLI_GO --> COM
    CLI_GO --> PRV
    PRV --> TXT
    PRV --> IMG
    PRV --> TTS
    COM --> TXT
    COM --> IMG
    COM --> TTS
    COM --> VOC
    COM --> FF
    TXT --> HTP
    IMG --> HTP
    TTS --> HTP
    TTS --> FF
    HTP --> GEMINI
    HTP --> OPENROUTER
    COM --> FS
    COM --> IM
    COM --> FFMPEG
    SG --> IMG
    SG --> IM
    TXT --> CIR
    IMG --> CIR
    TTS --> CIR
```

---

## Package Structure

```mermaid
graph LR
    subgraph Entry["Entry Point"]
        M[main.go]
        C[cli.go]
    end

    subgraph Config["Configuration"]
        CFG[config.go]
        HOME[home.go]
    end

    subgraph Providers["Provider Layer"]
        P[provider.go]
        TR[text/registry.go]
        IR[image/registry.go]
        TTR[tts/registry.go]
        TG[text/gemini.go]
        IG[image/gemini.go]
        IO[image/openrouter.go]
        TTG[tts/gemini.go]
    end

    subgraph Pipeline["Comic Pipeline"]
        RUN[runner.go]
        GEN[generator.go]
        ART[artist.go<br/>artist_render.go<br/>lettering.go]
        BUN[story_bundle.go]
        NAR[narrator.go]
        STORE[asset_store.go]
        PDFA[pdf_assembler.go]
        STY[styles.go]
        TYP[types.go]
    end

    subgraph Support["Supporting Packages"]
        VOC[vocab/reader.go]
        HTP[httpctx/httpctx.go]
        CIR[apicircuit/apicircuit.go]
        FF[ffmpegutil]
        SG[stylegrid]
    end

    M --> C
    C --> CFG
    C --> RUN
    C --> TR
    C --> IR
    C --> TTR
    RUN --> GEN
    RUN --> ART
    RUN --> NAR
    RUN --> STORE
    RUN --> PDFA
    RUN --> VOC
    ART --> STY
    GEN --> TG
    ART --> IG
    ART --> IO
    RUN --> BUN
    ART --> TG
    NAR --> TTG
    NAR --> TG
    NAR --> FF
    PDFA --> FF
    TR --> P
    IR --> P
    TTR --> P
    TG --> HTP
    IG --> HTP
    TTG --> HTP
    TG --> CIR
    IG --> CIR
    IO --> HTP
    IO --> CIR
    TTG --> CIR
```

---

## Data Flow

### Vocabulary Mode (Full Comic)

```mermaid
sequenceDiagram
    participant User
    participant CLI as cli.go
    participant Run as Runner
    participant Gen as Generator
    participant Art as Artist
    participant Nar as Narrator
    participant TP as TextProvider
    participant IP as ImageProvider
    participant TTS as TTSProvider
    participant FS as Filesystem

    User->>CLI: comicforge --vocab words.txt
    CLI->>Run: NewRunner(cfg)
    Run->>Gen: NewGenerator()
    Run->>Art: NewArtist()
    Run->>Nar: NewNarrator()

    Run->>Gen: GenerateFull(entries)
    Gen->>TP: GenerateText(storyPrompt)
    TP-->>Gen: story + bible + title + panelScript
    Gen-->>Run: GenerateResult

    Run->>FS: Save identity and story bundle (for --resume)
    Run->>Art: DrawComicPages(story, bible, title, entries, panelScript)
    loop For each page
        Art->>Art: Render prompt template
        Art->>IP: GenerateImage(prompt, refs)
        IP-->>FS: Write page file
        opt Page has lettering
            Art->>Art: Proofread with VisionProvider
            Art->>IP: GenerateImage(edit) if misspelled
        end
    end
    Art-->>Run: []pagePaths

    Run->>FS: Save story.txt
    Run->>FS: Save vocabulary.txt
    Run->>FS: Save theme.txt
    Run->>FS: Assemble PDF

    opt Narration enabled
        Run->>Nar: Narrate(storyText)
        Nar->>TP: GenerateText(intro prompt)
        Nar->>TTS: GenerateAudio(chunks)
        Nar->>FS: Save narration.mp3
    end

    Run-->>CLI: success
    CLI-->>User: Done
```

### Prompt Mode (Single Image)

```mermaid
sequenceDiagram
    participant User
    participant CLI as cli.go
    participant Run as Runner
    participant Art as Artist
    participant TP as TextProvider
    participant IP as ImageProvider
    participant FS as Filesystem

    User->>CLI: comicforge --prompt "dragon in space"
    CLI->>Run: NewRunner(cfg)
    Run->>Art: NewArtist()

    Run->>Run: Generate title slug via TP
    Run->>Art: generatePromptImage(prompt)
    Art->>Art: Render manual prompt template
    Art->>IP: GenerateImage(renderedPrompt)
    IP-->>Art: image.png
    Art->>FS: Write prompt.png

    Run-->>CLI: success
    CLI-->>User: Done
```

---

## Provider Architecture

ComicForge uses a **registry-based provider system** that abstracts over different AI backends. **Google Gemini** serves text, images and speech. **OpenRouter** serves images from other vendors. The `openai` name is reserved but not implemented.

```mermaid
classDiagram
    class TextProvider {
        <<interface>>
        +Name() string
        +IsAvailable() error
        +GenerateText(ctx, prompt) (string, error)
    }

    class ImageProvider {
        <<interface>>
        +Name() string
        +IsAvailable() error
        +GenerateImage(ctx, ImageRequest) error
    }

    class ImageRequest {
        +Prompt string
        +OutputFile string
        +AspectRatio string
        +References [][]byte
        +Edit bool
    }

    class VisionProvider {
        <<interface>>
        +Name() string
        +GenerateTextFromImage(ctx, prompt, image) (string, error)
    }

    class TTSProvider {
        <<interface>>
        +Name() string
        +IsAvailable() error
        +GenerateAudio(ctx, SpeechRequest) error
    }

    class GeminiTextProvider {
        +client *genai.Client
        +model string
        +GenerateText(ctx, prompt) (string, error)
        +GenerateTextFromImage(ctx, prompt, image) (string, error)
    }

    class GeminiImageProvider {
        +client *genai.Client
        +config GeminiConfig
        +GenerateImage(ctx, ImageRequest) error
    }

    class OpenRouterProvider {
        +config OpenRouterConfig
        +GenerateImage(ctx, ImageRequest) error
    }

    class GeminiTTSProvider {
        +client *genai.Client
        +model string
        +voice string
        +GenerateAudio(ctx, SpeechRequest) error
    }

    class Registry~T, C~ {
        +Register(name, factory)
        +Resolve(name) Factory
        +New(name, cfg) T
    }

    TextProvider <|.. GeminiTextProvider
    ImageProvider <|.. GeminiImageProvider
    ImageProvider <|.. OpenRouterProvider
    ImageProvider ..> ImageRequest
    VisionProvider <|.. GeminiTextProvider
    TTSProvider <|.. GeminiTTSProvider
    Registry --> TextProvider
    Registry --> ImageProvider
    Registry --> TTSProvider
```

### Provider Registry Flow

```mermaid
graph LR
    A[CLI Flags<br/>--text-provider gemini] --> B[Config.Normalize]
    B --> C[Registry.Resolve"gemini"]
    C --> D[Factory Function]
    D --> E[GeminiProvider]
    E --> F[IsAvailable Check]
    F --> G[Inject into Runner]
```

---

## Configuration System

Configuration is loaded via **Viper** with layered priority:

1. **Defaults** (code-defined, including style catalogs from `comic.DefaultStyleLines()`)
2. **Config file** (`config.yaml` and search paths)
3. **Environment variables** (`COMICFORGE_*`)
4. **CLI flags** (highest priority)

Provider **name** validation does not import `image`/`text`/`tts` into `config`. The CLI (and stylegrid) inject lightweight `NameCheck` callbacks via `config.WithProviderNameChecks` so `config` stays a leaf package.

```mermaid
graph TD
    A[DefaultConfig] --> B[Viper SetDefaults]
    C[config.yaml] --> D[Viper ReadInConfig]
    E[COMICFORGE_API_GOOGLE_API_KEY] --> F[Viper AutomaticEnv]
    G[CLI Flags<br/>--text-model, --style] --> H[Apply Overrides]
    N[WithProviderNameChecks<br/>registry.Has from CLI] --> J

    B --> I[Loaded Config]
    D --> I
    F --> I
    H --> I
    I --> J[Validate Providers]
    J --> K[Return *Config]
```

The `Config` struct implements multiple small interfaces so each package only depends on what it needs:

```mermaid
graph TD
    CFG[Config] --> TC[TextConfig]
    CFG --> IC[ImageConfig]
    CFG --> TTC[TTSConfig]
    CFG --> TXTC[text.Config]
    CFG --> IMGC[image.Config]
    CFG --> TTSC[tts.Config]

    TC --> TXT[internal/text]
    IC --> IMG[internal/image]
    TTC --> TTS[internal/tts]
```

---

## Comic Generation Pipeline

The pipeline is divided into three specialized stages:

```mermaid
graph LR
    subgraph Stage1["Stage 1: Story Generation"]
        direction TB
        VOC[Vocabulary Words] --> GEN
        GEN[Generator] --> STORY[Story Text]
        GEN --> BIBLE[Character Bible]
        GEN --> TITLE[Comic Title]
        GEN --> PANEL[Panel Script]
    end

    subgraph Stage2["Stage 2: Visual Art"]
        direction TB
        STORY --> ART[Artist]
        BIBLE --> ART
        PANEL --> ART
        ART --> SHEET[Character Sheet]
        ART --> COVER[Cover Page]
        ART --> PAGES[Story Pages]
        ART --> GALLERY[Gallery Pages]
        ART --> BACK[Back Cover]
    end

    subgraph Stage3["Stage 3: Assembly"]
        direction TB
        COVER --> PDF[PDF Assembly]
        PAGES --> PDF
        GALLERY --> PDF
        BACK --> PDF
        STORY --> NAR[Narrator]
        NAR --> AUDIO[MP3 Narration]
    end
```

### Reference Image Chaining

To keep characters consistent, `referenceSet` (`references.go`) passes images to every request:

```mermaid
graph LR
    SHEET[Character sheet] -->|pinned| P[Every later page]
    COVER[Cover] -->|pinned| P
    PREV[Previous page] -->|latest| P
```

The sheet and the cover are **pinned**; only the **newest** page is added to them. Providers shrink references before sending them, so 2K pages stay within request limits.

### Resuming

Before the first image, the Runner saves a `StoryBundle` (`.comicforge-story.json`): the story, vocabulary, and the artwork settings, including those picked at random. `Runner.Resume` restores them, checks the comic's identity, and draws the pages whose files are missing. Pages are written to a temporary file and renamed, so an existing page is always complete.

---

## Key Design Patterns

### Dependency Injection

The CLI uses a `commandDeps` struct to inject provider factories, making the entire command layer testable without real API calls:

```go
type commandDeps struct {
    loadConfig       func(string) (*config.Config, error)
    newTextProvider  func(*config.Config) (provider.TextProvider, error)
    newImageProvider func(*config.Config) (provider.ImageProvider, error)
    newVisionProvider func(*config.Config) (provider.VisionProvider, error)
    newTTSProvider   func(*config.Config, string) (provider.TTSProvider, error)
    newRunner        func(*comic.RunnerConfig) comic.StoryRunner
}
```

### Template-Driven Prompts

All LLM prompts are **Go text/template files** rendered with structured data. Templates live in `prompts/` and can be overridden at runtime via `--prompts-dir`:

```mermaid
graph LR
    DATA[Template Data<br/>Language, Style, Bible] --> RENDER[config.RenderPrompt]
    TPL[Template File<br/>story_full_prompt.md] --> RENDER
    RENDER --> PROMPT[Final Prompt]
    PROMPT --> LLM[Gemini API]
```

### Circuit Breaker

The `internal/apicircuit` package provides circuit breaker protection for all **image, text, and TTS** calls so repeated provider failures fail fast instead of piling up unbounded work.

### Permanent Failures

Providers mark errors that a retry cannot fix (bad key, unknown model, no credit, rejected input) with `provider.Permanent`. The page retry loop stops on those at once and backs off only for the rest.

### Defensive Defaults

Every component uses the **functional options / config struct** pattern with sensible defaults:

```mermaid
graph TD
    A[User Config] --> B{Field Set?}
    B -->|Yes| C[Use User Value]
    B -->|No| D[Use Default Value]
    C --> E[Initialized Component]
    D --> E
```

---

## File Output Structure

When running with `--output .` and a comic titled "Space Adventure":

```
comics/
├── assets/
│   └── space-adventure/
│       ├── .comicforge-identity
│       ├── .comicforge-story.json
│       ├── space-adventure_character_sheet.png
│       ├── space-adventure_cover.png
│       ├── space-adventure_page_1.png
│       ├── space-adventure_page_2.png
│       ├── space-adventure_gallery_1.png
│       ├── space-adventure_back.png
│       ├── space-adventure_story.txt
│       ├── space-adventure_comic_vocabulary.txt
│       ├── space-adventure_theme.txt
│       └── space-adventure_narration.mp3
├── PDF/
│   └── space-adventure.pdf
└── gallery/
    ├── space-adventure_gallery_1.png
    └── ...
```

---

## Technology Stack

| Component | Technology |
|-----------|------------|
| Language | Go 1.25+ (see `go.mod`) |
| CLI Framework | Cobra |
| Configuration | Viper |
| AI Provider SDK | `google.golang.org/genai`; plain HTTP for OpenRouter |
| PDF Generation | ImageMagick `convert` via injectable `PDFAssembler` (`pdf_assembler.go` / presentation helpers in `pdf.go`) |
| Audio Processing | `ffmpeg` via injectable `AudioMixer` and `internal/ffmpegutil` |
| Asset I/O | Injectable `AssetStore` (`FSAssetStore` default) |
| Lint | golangci-lint (`.golangci.yml`, `mage lint`) |
| Testing | Go standard testing + race detector (`mage test`) |
| Module Path | `git.buetow.org/comicforge` |

---

## Future Extension Points

- **New AI Providers**: Implement `TextProvider`/`ImageProvider`/`TTSProvider` and register in the respective registries (OpenAI names are registered but return “not implemented”)
- **New Style Modes**: Add a key under `styles` in config (map of category → prompt lines) and optional localized pairs in `internal/comic/styles.go`; `pickStyle()` / stylegrid pick new categories up automatically
- **Custom Output Formats**: The `PDFAssembler` field on `Runner` / `RunnerConfig` is injectable for alternative exporters; the default `ImageMagickPDFAssembler` takes `PDFAssembleOptions` (density, JPEG quality, print/book presentation). Narration post-processing uses an injectable `AudioMixer` (default `FFmpegAudioMixer`), with shared ffmpeg flags/lookup in `internal/ffmpegutil`. File writes go through injectable `AssetStore`.
- **Additional Languages**: Extend the co-located `English`/`Localized` style catalog and related localization helpers rather than a separate string-matched switch
