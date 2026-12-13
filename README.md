# AnnoPen

![AnnoPen: Library on the left and notebook workspace on the right](android_tab/screenshots/annopen-library-notebook-banner.webp)

Formerly **Dot for Tablet**. An open-source Android app for handwritten notebooks, PDF study, and reading with notes beside the page. No account is required for the local notebook workflow.

**[Download Dot for Tablet v0.16.34 (ARM64 public test build)](https://github.com/ankitchanki/dot-for-tablet/releases/tag/v0.16.34)** · **[Detailed fixes](https://github.com/ankitchanki/dot-for-tablet/releases/tag/v0.16.34#whats-new-in-v01634)** · [Build guide](android_tab/README.md)

**[Website](https://annopen.vercel.app/)** · **[Request a feature](https://annopen.vercel.app/#feedback)**

[Current UI](#current-ui) · [Feature guide](#feature-guide) · [Android comparison](#android-note-app-comparison)

## Current UI

| Library | Notebook reader |
|---|---|
| ![Tablet Library with tags, categories, paper previews and a pinned notebook](android_tab/screenshots/v01634-tablet-library.png) | ![Notebook reader with separate Share, Search, Page Display, Pages and Layers buttons, and an edge PenDock](android_tab/screenshots/v01634-reader-toolbar.png) |

The banner uses genuine preview captures from before the rename. The two screenshots above show the public v0.16.34 build; they are not physical Samsung test results.

## Feature guide

### Library and import

- **Create or open a file.** Use **+ New** or **Quick actions → Import PDF**. From Android Files, you can also open a supported item with the app. Import PDFs and supported images, edit Markdown or plain text imports, and open EPUB and DOCX reading copies.
- **Read standalone HTML offline.** Supported styling, tables, and static graphics are rendered rather than shown as code. Scripts and remote assets are not loaded.
- **Organize and find.** Pin notebooks with the red ribbon, filter by tags or file and annotation type, group by date or month, and make custom folders. **In files** searches supported local text. **Continue reading** returns to your saved place.
- **Customize the Library.** Light and dark modes and peach, sage, and lavender accents are real settings. There is one Library destination and no profile picture control.

### Reader and PDF study

- **Separate controls.** Share, Search, Page Display, Pages, Layers, and More each have their own button on wide layouts. **Pages** opens a compact thumbnail and outline panel; a supported hover previews without jumping.
- **Fit, return and keep reading.** A new PDF fits the display instead of starting over-zoomed. AnnoPen remembers page, position, and zoom for reopened PDFs. Adjustable auto-scroll is available in supported formatted reading views.
- **Write beside a page.** Tap the folded-corner icon to create or reopen that PDF page’s notes. Read and write side by side on a wide tablet, switch by the named tabs, and resize the writing area. Your source PDF is not rewritten.
- **Find important passages again.** Attach colored sticky notes to selectable PDF words, add local study links, and save highlighted lines that return to the relevant page. S Pen hover previews depend on device input support. Scanned pages without selectable text cannot link an exact word.
- **Back with a preview.** Supported Android 14+ paths preview the Library or the page under an open panel while swiping back. Cancelling leaves the current reading state intact.

### PenDock, pages and layers

- **Enable PenDock** in **Settings → Writing & stylus**. Drag its grip to snap left, right, or top; optional Follow Pen changes sides after completed stylus strokes. Calibrate the feel with pressure sensitivity and stabiliser; there is no separate calibration wizard.
- **Pick a nib, then width, stroke pattern or color.** The nested controls include saved colors and a custom picker. A supported hovering S Pen double side-button press opens Quick Tools at the pen position. Samsung hardware event delivery is not established by the emulator.
- **Page design and ink control.** Change the current notebook page color or ruling separately from the app theme. Use **Layers** to organize ink; the eraser defaults to the active layer, with **All visible** as an explicit choice. **Clean ink** smooths eligible strokes and can be undone; it does not turn them into text.
- **Less clutter while working.** PenDock can fade during stylus writing and the small writing tray is optional. Desktop key hints stay hidden until a compatible physical keyboard or mouse is detected.

### Sharing, export and recovery

- **Share PDF** opens a compact chooser beneath the Share button. Pick current page, all pages, or a range; Android’s share sheet opens only after confirmation.
- **Export** provides one format chooser. PDF is for the visible page and ink; PNG is for a page image; HTML and Markdown export visible typed notes, not handwriting, original HTML markup, or an annotated PDF facsimile. Keep `.dott` for the editable notebook.
- **Study offline.** Local reminders and session summaries are optional. Back up and verify your notebook archive without restoring over files. There is no automatic cloud sync in this fork.
- **Know the preview limits.** Printed-region OCR is optional in supported builds. Manual Page transcripts are searchable, but this release does not automatically recognize handwriting. The reported Samsung force-close and S Pen hardware behavior remain under device verification.

## Android note-app comparison

Android only, checked 13 December 2026 against the linked official documentation. **Not documented** does not rule out a plug-in, an OS share action, or a feature on another platform.

| App | Standalone styled HTML | HTML / Markdown files | PDF and pen workflow |
|---|---|---|---|
| **Dot for Tablet v0.16.34** | Offline read-only viewer for supported embedded styles, tables, and static graphics | Built-in HTML and Markdown export for typed notes; editable Markdown imports | Annotate PDFs and export all, current, or a range; use a separate notes pane |
| **Samsung Notes** | Not documented | [Formats include plain text, not HTML or Markdown](https://www.samsung.com/us/support/answer/ANS10001384/) | [Import, add S Pen ink, and export PDFs](https://www.samsung.com/us/support/answer/ANS10004548/) |
| **Obsidian** | [Importer converts HTML into Markdown](https://obsidian.md/help/import/html); not a standalone styled reader | [Notes are already local Markdown files](https://obsidian.md/help/Files%2Band%2Bfolders/How%2BObsidian%2Bstores%2Bdata); built-in HTML export not documented | [Embed and view PDFs](https://obsidian.md/help/file-formats); [mobile notes can export to PDF](https://obsidian.md/changelog/2026-11-02-mobile-v1.15.0/). PDF annotation plug-ins are separate |
| **OneNote** | Not documented | Built-in Android HTML or Markdown file export not documented | [Notebook pen and highlighter](https://support.microsoft.com/en-us/onenote/take-handwritten-notes-in-onenote-for-android); [share an Android page as a PDF](https://support.microsoft.com/en-us/onenote/onenote-help-and-learning/how-to-share-a-onenote-notebook) |
| **Goodnotes** | Not in [documented Android import formats](https://support.goodnotes.com/hc/en-us/articles/7353717816463-Import-files-into-Goodnotes) | Built-in Android HTML or Markdown export not documented | [Import PDFs for markup](https://support.goodnotes.com/hc/en-us/articles/7378598719759-Get-Started-With-Goodnotes-for-Android-Windows-and-Web) and [export editable or flattened PDFs](https://support.goodnotes.com/hc/en-us/articles/7353742824975-Export-documents-or-pages) |
| **Notion** | [HTML import is on desktop/web](https://www.notion.com/help/import-data-into-notion) | [Android exports pages as HTML or Markdown](https://www.notion.com/help/workspaces-on-mobile) | Page-to-PDF export, not a PDF ink workflow |

### Compared with upstream dot!

Both Android tablet apps support notebooks, pen pressure, split view, PDF annotation, and PDF export. This fork focuses on PenDock, the local study Library, standalone HTML viewing, typed-note file export, and tablet-specific reader controls. Upstream and this fork have separate release lines.

AnnoPen is maintained by [@ankitchanki](https://github.com/ankitchanki), based on [Anik Chand’s dot!](https://github.com/anikchand461/dot). [See current upstream and fork source differences](https://github.com/anikchand461/dot/compare/main...ankitchanki:dot-tablet). · [Apache-2.0](LICENSE)
