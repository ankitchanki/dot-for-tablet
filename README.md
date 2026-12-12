# Dot for Tablet

![Dot for Tablet: a PDF beside its notes workspace, shown in the running Android app](android_tab/screenshots/dot-for-tablet-banner.webp)

An offline notebook and PDF study app for Android tablets. Write with a stylus, read with notes beside the page, and keep your files local. No account is required.

**Tablet fork maintainer:** [@ankitchanki](https://github.com/ankitchanki). **Original dot! project:** [Anik Chand](https://github.com/anikchand461/dot).

**[Download v0.16.19 public preview](https://github.com/ankitchanki/dot-for-tablet/releases/tag/v0.16.19-tablet-preview)** · [Full feature guide](docs/tablet-features.md) · [Android app comparison](docs/android-export-comparison.md) · [Build guide](android_tab/README.md)

Public ARM64 APKs labeled **pre-release** are test builds. They install separately from the original dot! app and use separate storage. If you already use this fork's preview, back up your notes and install the newer preview over it rather than uninstalling the old one.

## Compared with upstream `main`

The comparison is pinned to [upstream `main` at `d9fc7e1`](https://github.com/anikchand461/dot/commit/d9fc7e1d8193120b641ea4dc7fbc18f336321cda) and the [tablet v0.16.19 source at `257d2b4`](https://github.com/ankitchanki/dot-for-tablet/commit/257d2b4e6846e17a3657a9d10246c67532939cfb). See the [live GitHub comparison](https://github.com/anikchand461/dot/compare/main...ankitchanki:dot-tablet) for later changes.

| | Upstream dot! | Dot for Tablet fork |
|---|---|---|
| Platforms | Android tablets, Android phones, and desktop | Tablet-focused Android build |
| Core notebook and PDF tools | Offline notes, pen pressure, PDF annotation, split view, and PDF export | Retains the core, with a tablet reader and extra study workflows |
| Interface | General-purpose notebook controls | Optional PenDock, wide-screen Settings, named PDF/notes tabs, and independently adjustable writing and zoom controls |
| Account and activity | Includes optional account and activity features on the compared branch | No sign-in prompt, analytics, badges, or leaderboard in the tablet build |

## Tablet features

- **Pen and touch.** Fingers navigate and zoom; the stylus writes on contact. Optional PenDock moves to either side and uses nested tool, nib, width, and color rings. It follows the active pane without adding a second dock. Clean ink smooths selected strokes and is undoable.
- **PDF reading.** Fit on first open; remember the last position and zoom when reopening. Includes named tabs, side-by-side writing sheets, a resizable writing margin, embedded outlines, and personal chapters and subchapters. Pages can have their own writing layers; hidden layers are excluded from export, not erased or redacted.
- **Study notes.** Add colored draggable sticky notes, preview them with stylus hover, and link them to selectable PDF words. Local study links return to a passage or note. Save source-linked excerpts or create recall cards from selected material.
- **Import and export.** Open PDF, images, Markdown, TXT, and self-contained HTML from Android Files. HTML retains supported styles, tables, and static graphics without running page scripts or loading remote resources. Supported files can also be dropped from another app in split screen. Export selected PDF pages in the background or export typed notes as Markdown or HTML.
- **Local recovery.** Back up your library with open drafts and PDF side notes included. **Verify backup** checks a ZIP without restoring it or changing your notebooks.
- **Tablet UI.** Compact Library and Continue Reading, categorized Settings on wide screens, themed icons on supported launchers, and Predictive Back on supported Settings routes.

## Files: HTML, Markdown and PDF

**HTML and Markdown export are for typed notes.** Use **PDF** to share visible handwriting and layout, or **`.dott`** to keep editing the notebook. Dot's read-only styled HTML import is a separate feature and doesn't recreate the original web page on export. See [how to use each format](docs/tablet-features.md#import-export-and-backups).

The [Android comparison](docs/android-export-comparison.md) covers Notion, Obsidian, Samsung Notes, OneNote, and Goodnotes, with official sources. It distinguishes a downloadable export from native Markdown files and Android features from desktop features.

## Optional tools in the preview

- **Pen to Text:** uses a compatible Android 14+ handwriting keyboard for new text; it does not convert existing ink.
- **Offline Hindi/English OCR:** select a printed region on a scanned PDF, review the text, then save it with a source link. This is not automatic handwriting search.
- **Live pen prediction:** off by default; compatible Android 14+ devices may draw a short preview ahead of the pen. Predicted points are never saved.
- **Circlet shortcut:** opens the separately installed Circlet companion. It does not bundle Google's system overlay.
- **Diagnostics:** available in test builds. Android window timings are not measurements of screen presentation FPS. Samsung hardware and DeX verification are still pending.

## Screenshots

Captured from a running **v0.16.19 x86-64 Android 10 tablet emulator build** of the pinned source. The PDF shown is a demo document. These are not screenshots from a physical Samsung tablet.

**Side-by-side PDF and page notes**

![Dot for Tablet showing the demo PDF next to its Page 1 writing sheet](android_tab/screenshots/tablet-v01619-side-notes.webp)

**PDF reader and annotation tools**

![Dot for Tablet PDF reader with a sample Field Notes worksheet](android_tab/screenshots/tablet-v01619-pdf.webp)

**First-run library tour**

![Dot for Tablet showing the optional library walkthrough](android_tab/screenshots/tablet-v01619-library-tour.webp)

[Study guide](docs/tablet-study-tools.md) · [OCR pilot and notices](docs/tablet-ocr-pilot.md) · [Apache-2.0 license](LICENSE)
