# Dot for Tablet feature guide

This guide describes the [v0.16.19 public preview](https://github.com/ankitchanki/dot-for-tablet/releases/tag/v0.16.19-tablet-preview) and its [tagged source](https://github.com/ankitchanki/dot-for-tablet/tree/v0.16.19-tablet-preview). Features marked **optional** or **preview** are not always enabled. The public APK is ARM64; Samsung-specific behavior still needs device testing.

## First use

1. Use **Import** in the Library, or open a supported file from Android Files. You can dismiss the Library and notebook tours without changing your notes.
2. In the reader, a **finger scrolls or pinches**; a supported stylus writes. Open the gear near the theme button for Settings.
3. Start with an expendable PDF: add a note, close and reopen it, then try **Export as PDF…**. Use **Back up notebooks** before testing an upgrade with important material.

## Library, reader, and navigation

- Local notebooks, tags, pins, folders, templates, sort/search, recent files, and **Continue reading**. No sign-in at first use; the tablet fork removes account/activity screens, analytics, badges, and leaderboard.
- Wide-tablet Settings categories, light/dark appearance, themed launcher icon on supported launchers, supported Predictive Back on compatible Android screens and layouts, and a dark/light UI that extends around the system bars without hiding the clock or status icons.
- Android PDF first-open fit; last page, zoom, and position restored per PDF. Pan with fingers and pinch around the point you're looking at. Rendering prioritizes sharp visible pages; nearby pages may display lighter previews during fast movement. Settings and reader idle paths reduce avoidable redraw work. These are engineering choices, not independent RAM, battery, or FPS guarantees.
- Move/lock/reset the writing toolbar and zoom controls in **Settings → Reading → Toolbar layout**. Hide drawing controls for reading and reopen them with the eye or the available reader menu.
- **Pages → PDF outline** shows embedded PDF bookmarks if present. **Pages → My chapters** creates personal chapters and subchapters. They follow a saved page ID after reordering, do not change the original PDF outline, and are not exported as native PDF chapters.
- Use the small folded-corner icon on a PDF page to open its **Page N notes**. Touch named tabs or swipe across the top tab strip. On a wide display there are two adjacent panes; narrow displays switch panes. **Show writable PDF margin** makes the writing pane narrower and adjustable; the app remembers its width per PDF. The source layout and PDF file stay intact.
- Page sheets support paper color and rulings. Edits save when closing a tab. A linked sheet is a separate editable notebook stored locally; export that pane separately if you want a standalone PDF of the sheet.

## Writing and PenDock

- Core notebook tools include pressure-aware pens, highlighter styles, eraser, shapes, editable text, image placement, colors/presets, selection/lasso, and undo/redo. **Clean ink** appears for eligible selected pen strokes: one undoable smoothing pass, not a conversion to typed text. **Page setup → Layers** adds, switches, hides, and shows page layers. Only one writing layer is active; object lock is not whole-layer lock.
- **Optional PenDock:** **Settings → Writing & S Pen → PenDock**. It starts off. **Preview** replays the PenDock walkthrough; the guide respects reduced motion.
- The dock offers **Pen, Highlighter, Eraser, Undo, Redo**, collapse/expand, and an edge grip. Drag it to the other side. Short panes may show the dock horizontally. Only the active pane owns the dock; no separate overlay app or key mapping.
- Tap an active Pen or Highlighter again for the inward crescent. Swipe to rotate its choices. The inner ring selects the category; the next ring exposes supported nibs/patterns, numeric width and ±, color swatches, pinned recent colors, and saved presets. Highlighter modes include freehand and straight/hold; text snap depends on selectable PDF text.
- **Follow pen** is optional. The dock changes sides after repeated finished stylus strokes, not mid-stroke; manual placement turns Follow pen off. On a PDF the rail can add a sticky note. **More → Show drawing tools** restores the broader tool set.
- **Optional Circlet shortcut** launches the separately installed companion. Dot does not bundle the Google system Circle to Search overlay, remap the Home gesture, or send document/screenshot data to Circlet. The shortcut can be omitted when space is tight.

## PDF study tools

- Drag a colored **sticky note** marker anywhere on its page. On a supporting stylus, hover briefly to peek without entering edit mode; move the pen away to dismiss. For **Link exact PDF word**, open the note, choose the link action, and tap a selectable word. On scans you can still make and move an ordinary sticky note.
- Create local study links from a selectable phrase or manual page marker. Peek at the destination before opening it, then return to the original context. Source-linked excerpts and manually made recall cards help with revision. A known in-app rename can be followed if the saved page ID still identifies one exact page; ambiguous links do not guess.
- **Offline OCR pilot:** PDF **More → OCR region to page notes…**. Pick two corners on printed Hindi/English content, review the text and save it with its source link. Scanned OCR is not background document indexing or automatic handwriting search.
- **Pen to Text:** choose Text and open its tool options, then tap **Pen to Text** with a compatible Android 14+ handwriting keyboard. This enters new editable text. It does not recognize or replace existing ink.

## Import, export and backups

| Action | What it does |
|---|---|
| **Library → Import** / **Android Files → Open with** | Open PDFs and supported images, edit imported Markdown/TXT, or view standalone HTML. HTML retains supported embedded styling, tables, and static graphics in a read-only offline reader. Scripts, remote assets, and live web features are not run. |
| **Android split-screen drag and drop** | Bring a supported PDF or image from another app that supplies a readable content item. Tested on host input paths; physical DeX behavior is not established. |
| **More → Export text as HTML… / Export text as Markdown…** | Write visible typed text and supported headings in reading order. **No ink, handwriting recognition, embedded images, PDF background, interactive page links or original imported website markup.** This is a typed-note export, not a visual notebook export. |
| **More → Export as PDF…** | Choose **All**, **Current**, or **Range**; select page lines, print-friendly appearance, skip blank pages, page numbers, date, header, and picture quality. It keeps the original imported PDF pages with annotations where supported; quality settings target notebook-added pictures, not source PDF compression. Sticky notes use standard PDF comments. Source-linked sheets and Dot-only metadata don't become interactive features in the exported PDF. |
| **More → Export page as PNG…** / **Selection → Export selection** | PNG captures the current page as an image; export selected objects as PNG or SVG separately. |
| **Save as…** | Use `.dott` for an editable copy with Dot-specific features. `.xopp` is an interchange format with different PDF dependencies and metadata support. Hidden layers are still in the editable notebook; hiding isn't redaction. |
| **Settings → Your data → Back up notebooks / Verify backup** | Create a local ZIP with notebook data and PDF side notes, including the latest open drafts. Verify archive integrity without restoring anything. This isn't cloud sync or an automatic restore. |

## Preview diagnostics

- **Live pen preview (experimental)** is off by default under **Settings → Writing & S Pen**. Available on compatible Android 14+ inputs in a prediction-enabled build. A short predicted tail is only for display; no predicted coordinates are written to notebook files.
- **Settings → About → Diagnostic report** records local, opt-in preview diagnostics and can distinguish Settings scrolling, PDF scrolling, and zoom. Android window timing and reported refresh mode are not measurements of actual PDF-presented FPS.
- **RAM & battery check** samples process/visibility and battery counters locally. A whole-device charge estimate is not per-app power consumption. No notes are uploaded automatically. Keep the report private unless you choose to share it.

For tagged changes and temporary build switches, see the [tablet change log](../android_tab/CHANGELOG.md) and [build guide](../android_tab/README.md).
