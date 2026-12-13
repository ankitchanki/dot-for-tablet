# Dot for Tablet

![Dot for Tablet: a PDF beside its notes workspace, shown in the running Android app](android_tab/screenshots/dot-for-tablet-banner.webp)

An offline notebook and PDF study app for Android tablets. Write with a stylus, read with notes beside the page, and keep your files local. No account is required.

**Tablet fork maintainer:** [@ankitchanki](https://github.com/ankitchanki). **Original dot! project:** [Anik Chand](https://github.com/anikchand461/dot).

**[Download for Android tablet](https://github.com/ankitchanki/dot-for-tablet/releases)** · [Build guide](android_tab/README.md) · [Change log](android_tab/CHANGELOG.md)

Public ARM64 APKs labeled **pre-release** are test builds. They install separately from the original dot! app and use separate storage. If you already use this fork's preview, back up your notes and install the newer preview over it rather than uninstalling the old one.

[Current screenshots](#current-tablet-ui) · [Demo](#29-second-walkthrough) · [Upstream comparison](#compared-with-upstream-main) · [Every feature](#complete-feature-guide) · [Android app comparison](#android-note-app-comparison)

## Current tablet UI

**Reader · v0.16.34**

![Dot for Tablet reader with individual Share, Search, Page Display, Pages, Layers and More buttons above the notebook, and PenDock along the left edge](android_tab/screenshots/v01634-reader-toolbar.png)

Share and page tools now open from separate controls. PenDock stays on the edge, leaving space to read and write.

**Library · sage theme**

![Dot for Tablet Library with sage theme, folder categories, document filters, Continue reading card and a red pin ribbon](android_tab/screenshots/v01634-tablet-library.png)

Category filters, tags, recent reading, and pinned files are visible without a second notebook list. The tablet no longer shows a profile picture option. Settings remains in the sidebar on wide tablets.

These screenshots are rendered by the real app UI using demo files. They are not Samsung hardware test results. The Library capture is from the v0.16.32 preview; the layout carries through to v0.16.34.

## 29-second walkthrough

![Animated Dot for Tablet walkthrough: import a PDF and open its side notes; PenDock setup and export are explained with captions.](android_tab/demo/dot-for-tablet-walkthrough.gif)

[Play or download the MP4](android_tab/demo/dot-for-tablet-walkthrough.mp4?raw=true). This is an animated walkthrough made from actual v0.16.19 Android tablet emulator screenshots, not a live recording of every gesture.

- **0:00–0:06 · Import:** Library → Import → choose your PDF in Android Files.
- **0:06–0:16 · Study:** tap the folded-corner icon on a PDF page to open its writing sheet. On a wide screen you can read and write side by side.
- **0:16–0:20 · PenDock guide:** Settings → Writing & S Pen → PenDock. Drag the grip to move it. In the same settings section you can tune pressure sensitivity and stabilisation; there is no separate calibration wizard.
- **0:20–0:29 · Export guide:** More → Export as PDF; choose all, current, or range. HTML and Markdown export typed notes only.

## Compared with upstream `main`

The comparison is pinned to [upstream `main` at `d9fc7e1`](https://github.com/anikchand461/dot/commit/d9fc7e1d8193120b641ea4dc7fbc18f336321cda) and the [tablet v0.16.19 source at `257d2b4`](https://github.com/ankitchanki/dot-for-tablet/commit/257d2b4e6846e17a3657a9d10246c67532939cfb). See the [live GitHub comparison](https://github.com/anikchand461/dot/compare/main...ankitchanki:dot-tablet) for later changes.

| | Upstream dot! | Dot for Tablet fork |
|---|---|---|
| Platforms | Android tablets, Android phones, and desktop | Tablet-focused Android build |
| Core notebook and PDF tools | Offline notes, pen pressure, PDF annotation, split view, and PDF export | Retains the core, with a tablet reader and extra study workflows |
| Interface | General-purpose notebook controls | Optional PenDock, wide-screen Settings, named PDF/notes tabs, and independently adjustable writing and zoom controls |
| Account and activity | Includes optional account and activity features on the compared branch | No sign-in prompt, analytics, badges, or leaderboard in the tablet build |

## Complete feature guide

The sections below include the original walkthrough for the [v0.16.19 public preview](https://github.com/ankitchanki/dot-for-tablet/releases/tag/v0.16.19-tablet-preview) and its [tagged source](https://github.com/ankitchanki/dot-for-tablet/tree/v0.16.19-tablet-preview). Features marked **optional** or **preview** are not always enabled. The public APK is ARM64; Samsung-specific behavior still needs device testing.

### First use

1. Use **Import** in the Library, or open a supported file from Android Files. You can dismiss the Library and notebook tours without changing your notes.
2. In the reader, a **finger scrolls or pinches**; a supported stylus writes. Open the gear near the theme button for Settings.
3. Start with an expendable PDF: add a note, close and reopen it, then try **Export as PDF…**. Use **Back up notebooks** before testing an upgrade with important material.

### Library, reader, and navigation

- Local notebooks, tags, pins, folders, templates, sort/search, recent files, and **Continue reading**. No sign-in at first use; the tablet fork removes account/activity screens, analytics, badges, and leaderboard.
- Wide-tablet Settings categories, light/dark appearance, themed launcher icon on supported launchers, supported Predictive Back on compatible Android screens and layouts, and a dark/light UI that extends around the system bars without hiding the clock or status icons.
- Android PDF first-open fit; last page, zoom, and position restored per PDF. Pan with fingers and pinch around the point you're looking at. Rendering prioritizes sharp visible pages; nearby pages may display lighter previews during fast movement. Settings and reader idle paths reduce avoidable redraw work. These are engineering choices, not independent RAM, battery, or FPS guarantees.
- Move/lock/reset the writing toolbar and zoom controls in **Settings → Reading → Toolbar layout**. Hide drawing controls for reading and reopen them with the eye or the available reader menu.
- **Pages → PDF outline** shows embedded PDF bookmarks if present. **Pages → My chapters** creates personal chapters and subchapters. They follow a saved page ID after reordering, do not change the original PDF outline, and are not exported as native PDF chapters.
- Use the small folded-corner icon on a PDF page to open its **Page N notes**. Touch named tabs or swipe across the top tab strip. On a wide display there are two adjacent panes; narrow displays switch panes. **Show writable PDF margin** makes the writing pane narrower and adjustable; the app remembers its width per PDF. The source layout and PDF file stay intact.
- Page sheets support paper color and rulings. Edits save when closing a tab. A linked sheet is a separate editable notebook stored locally; export that pane separately if you want a standalone PDF of the sheet.

### Writing and PenDock

- Core notebook tools include pressure-aware pens, highlighter styles, eraser, shapes, editable text, image placement, colors/presets, selection/lasso, and undo/redo. **Clean ink** appears for eligible selected pen strokes: one undoable smoothing pass, not a conversion to typed text. **Page setup → Layers** adds, switches, hides, and shows page layers. Only one writing layer is active; object lock is not whole-layer lock.
- **Optional PenDock:** **Settings → Writing & S Pen → PenDock**. It starts off. **Preview** replays the PenDock walkthrough; the guide respects reduced motion.
- The dock offers **Pen, Highlighter, Eraser, Undo, Redo**, collapse/expand, and an edge grip. Drag the grip to the left, top or right. Top keeps the writing tools together in one rail; on narrow panes, only the tools that do not fit are listed under **More**. Only the active pane owns the dock; no separate overlay app or key mapping.
- Tap **Pen**, swipe the inner arc to browse nibs, then choose a nib to reveal its **Size**, **Stroke pattern**, **Color**, and **Presets**. Size opens numeric widths and ±. Color opens an outer arc with swatches, a pin, and a custom hue/brightness/hex picker. Each nib remembers its own choices. The active **Highlighter** still opens its own wheel; text snap depends on selectable PDF text.
- **Follow pen** is optional. The dock changes sides after repeated finished stylus strokes, not mid-stroke; manual placement turns Follow pen off. On a PDF the rail can add a sticky note. With a side-docked rail, **More → Show drawing tools** restores the broader tool set.
- **Floating writing tools** is opt-in under **Settings → Writing & stylus**. Pause after a few S Pen strokes to see a small draggable Pen, Highlighter, Eraser and Undo tray near your work. It clears while writing resumes, or you can dismiss it immediately.

### PDF study tools

- Drag a colored **sticky note** marker anywhere on its page. On a supporting stylus, hover briefly to peek without entering edit mode; move the pen away to dismiss. For **Link exact PDF word**, open the note, choose the link action, and tap a selectable word. On scans you can still make and move an ordinary sticky note.
- Create local study links from a selectable phrase or manual page marker. Peek at the destination before opening it, then return to the original context. Source-linked excerpts and manually made recall cards help with revision. A known in-app rename can be followed if the saved page ID still identifies one exact page; ambiguous links do not guess.
- **Offline OCR pilot:** PDF **More → OCR region to page notes…**. Pick two corners on printed Hindi/English content, review the text and save it with its source link. Scanned OCR is not background document indexing or automatic handwriting search.
- **Pen to Text:** choose Text and open its tool options, then tap **Pen to Text** with a compatible Android 14+ handwriting keyboard. This enters new editable text. It does not recognize or replace existing ink.

### Import, export and backups

| Action | What it does |
|---|---|
| **Library → Import** / **Android Files → Open with** | Open PDFs and supported images, edit imported Markdown/TXT, or view standalone HTML. HTML retains supported embedded styling, tables, and static graphics in a read-only offline reader. Scripts, remote assets, and live web features are not run. |
| **Android split-screen drag and drop** | Bring a supported PDF or image from another app that supplies a readable content item. Tested on host input paths; physical DeX behavior is not established. |
| **More → Export text as HTML… / Export text as Markdown…** | Write visible typed text and supported headings in reading order. **No ink, handwriting recognition, embedded images, PDF background, interactive page links or original imported website markup.** This is a typed-note export, not a visual notebook export. |
| **More → Export as PDF…** | Choose **All**, **Current**, or **Range**; select page lines, print-friendly appearance, skip blank pages, page numbers, date, header, and picture quality. It keeps the original imported PDF pages with annotations where supported; quality settings target notebook-added pictures, not source PDF compression. Sticky notes use standard PDF comments. Source-linked sheets and Dot-only metadata don't become interactive features in the exported PDF. |
| **More → Export page as PNG…** / **Selection → Export selection** | PNG captures the current page as an image; export selected objects as PNG or SVG separately. |
| **Save as…** | Use `.dott` for an editable copy with Dot-specific features. `.xopp` is an interchange format with different PDF dependencies and metadata support. Hidden layers are still in the editable notebook; hiding isn't redaction. |
| **Settings → Your data → Back up notebooks / Verify backup** | Create a local ZIP with notebook data and PDF side notes, including the latest open drafts. Verify archive integrity without restoring anything. This isn't cloud sync or an automatic restore. |

### Preview diagnostics

- **Live pen preview (experimental)** is off by default under **Settings → Writing & S Pen**. Available on compatible Android 14+ inputs in a prediction-enabled build. A short predicted tail is only for display; no predicted coordinates are written to notebook files.
- **Settings → About → Diagnostic report** records local, opt-in preview diagnostics and can distinguish Settings scrolling, PDF scrolling, and zoom. Android window timing and reported refresh mode are not measurements of actual PDF-presented FPS.
- **RAM & battery check** samples process/visibility and battery counters locally. A whole-device charge estimate is not per-app power consumption. No notes are uploaded automatically. Keep the report private unless you choose to share it.

For tagged changes and temporary build switches, see the [tablet change log](android_tab/CHANGELOG.md) and [build guide](android_tab/README.md).

## Android note-app comparison

Checked December 12, 2026 against the official Android documentation linked below. “Not documented” isn't proof that no plug-in, OS share flow, or future version can do it. Desktop and iPad capabilities aren't included. HTML or Markdown export means an actual file, not a share link or copied text.

| App on Android | Standalone styled HTML import/view | Built-in HTML export | Markdown workflow | PDF workflow |
|---|---|---|---|---|
| **Dot for Tablet** | Yes, read-only and offline for supported embedded styles, tables, and static graphics; no scripts or remote assets | **Yes, visible typed notes only** | Edit imported Markdown; export visible typed notes as `.md` | Annotate PDF; export all, current, or a page range, preserving original PDF pages with annotations where supported |
| **[Notion](https://www.notion.com/help/workspaces-on-mobile)** | HTML import is documented for [desktop and web](https://www.notion.com/help/import-data-into-notion), not Android | Yes, page to HTML | Yes, page to Markdown; databases use CSV | Page export to PDF; separate from desktop bulk export |
| **Obsidian** | Official [HTML Importer](https://obsidian.md/help/import/html) converts to Markdown, not a styled reader; Android import support isn't claimed here | Native direct HTML export not documented; community plug-ins are separate | [Native local Markdown files](https://obsidian.md/help/Files%2Band%2Bfolders/How%2BObsidian%2Bstores%2Bdata), so there is no export conversion to make a `.md` copy | [Native mobile note-to-PDF export since 1.15](https://obsidian.md/changelog/2026-11-02-mobile-v1.15.0/) |
| **[Samsung Notes](https://www.samsung.com/us/support/answer/ANS10001384/)** | Not documented as a standalone styled HTML reader | HTML not listed among supported export formats | Plain TXT is listed; not the same as Markdown | [Import, mark up and export PDFs](https://www.samsung.com/us/support/answer/ANS10004548/) |
| **[Microsoft OneNote](https://support.microsoft.com/en-us/onenote/onenote-help-and-learning/how-to-share-a-onenote-notebook)** | Standalone styled HTML import not documented | Android HTML export not documented | Android Markdown export not documented | Share a single page as a PDF in its Android workflow |
| **[Goodnotes](https://support.goodnotes.com/hc/en-us/articles/7353742824975-Export-documents-or-pages)** | Not listed in the [Android import formats](https://support.goodnotes.com/hc/en-us/articles/7353717816463-Import-files-into-Goodnotes) | Not documented for Android | Not documented for Android | Android notebook-to-PDF export with editable or flattened options |

**Which Dot format should I use?** Pick **HTML** or **Markdown** for typed text and supported headings. Pick **PDF** to share the visible page and ink. Keep **`.dott`** to edit your notebook later. The formatted HTML reader is independent of typed-note HTML export; exporting doesn't recreate the imported website.

This compares documented Android file workflows, not subscription cost or equivalent annotation quality.

## Earlier Android emulator screenshots

Captured from a running **v0.16.19 x86-64 Android 10 tablet emulator build** of the pinned source. The PDF shown is a demo document. These are not screenshots from a physical Samsung tablet.

**Side-by-side PDF and page notes**

![Dot for Tablet showing the demo PDF next to its Page 1 writing sheet](android_tab/screenshots/tablet-v01619-side-notes.webp)

**PDF reader and annotation tools**

![Dot for Tablet PDF reader with a sample Field Notes worksheet](android_tab/screenshots/tablet-v01619-pdf.webp)

**First-run library tour**

![Dot for Tablet showing the optional library walkthrough](android_tab/screenshots/tablet-v01619-library-tour.webp)

[Study guide](docs/tablet-study-tools.md) · [OCR pilot and notices](docs/tablet-ocr-pilot.md) · [Apache-2.0 license](LICENSE)
