# Dot for Tablet change register

This fork ships only the Android tablet app. It does not build or
release phone or desktop editions. Entries are grouped so a feature can be
reverted independently without rolling back unrelated work.

| ID | Change |
| --- | --- |
| T01 | Separate public fork and `dot-tablet` branch; no change to upstream `main`. |
| T02 | **Dot for Tablet** launcher label and independently installable preview package. |
| T03 | Faster Settings scrolling: cached backdrop and icons, less layout allocation, and no hidden notebook-grid work while in Settings. |
| T04 | PDF fixes: faster cached notebook reopening, initial-save protection for overlapping imports, and a single repaint when a page finishes rendering. Cold PDF loading still needs physical-device validation. |
| T05 | Native, optional PenDock for tablet notebooks and PDFs, off by default, without an overlay service. |
| T06 | Replayable PenDock walkthrough in Settings, usable with the dock disabled. Reduced-motion mode has manual steps. |
| T07 | Idle rendering fixes for the first-run tour and pending update check; scroll flicks settle at document edges. Active motion follows Android display callbacks rather than forcing a refresh rate. |
| T08 | No automatic Google sign-in prompt on the tablet’s first launch. Manual sign-in was subsequently removed with analytics (T31). |
| T09 | Adaptive launcher icon with a monochrome layer for Pixel/Material You themed icons, and a legacy fallback. |
| T10 | Android Predictive Back for supported Settings routes, with cancel and commit behavior. Other routes keep system Back. |
| T11 | Settings shortcut moved next to the theme control, in both sidebar layouts. |
| T12 | Import Markdown and HTML as editable notes; export visible typed text as Markdown or HTML. |
| T13 | Place the writing toolbar and Zoom controls independently, then lock the layout or reset it. |
| T14 | Tablet-first README with emulator captures, installation guide, and Android-only free/paid comparison. |
| T15 | Align the File and Page setup panels on a shared grid; keep default navigation and Zoom pills on the same baseline. |
| T16 | Settings now lays out visible sections only and no longer checks hidden notebook-grid input; simplified its decorative backdrop and panel while retaining all controls. Tablet lists respond on the first above-threshold touch movement. |
| T17 | PDF scrolling skips obsolete queued renders and uses a lower-allocation resize for cached offscreen previews. Visible full-resolution pages are unchanged. |
| T18 | Opt-in, local tablet diagnostics in testing previews only. Recording and export are excluded from stable builds. |
| T19 | Keep embedded PDF identity unchanged across edits and saves so Home Recents can reopen from the warm cache; stop the previous fling when Settings is reopened. |
| T20 | Defer non-urgent memory cleanup until the tablet UI is idle, while retaining automatic GC and Android low-memory handling. |
| T21 | Keep a backed-up thumbnail queue from blocking the tablet canvas when zoomed far out. |
| T22 | Prevent an older background save from overwriting a newer successful notebook save. |
| T23 | Scrolling across the pressure and stabiliser sliders no longer changes their saved values; taps and horizontal adjustments still work. |
| T24 | Start the tablet PDF flick at finger speed and clear stale pinch momentum; preserve ordinary page-jump timing. |
| T25 | Keep Android picker reads at a constant request size; preview logs report only privacy-safe PDF-open failure categories. |
| T26 | Separate app callbacks, event dispatch, actual viewport motion, and held touch in preview-only logs. |
| T27 | Move existing single-pane tablet notebook saves off the frame thread before showing Home. |
| T28 | Show Dot in Android Open with for local HTML, Markdown, text and PDF. HTML is imported as notes without running scripts. |
| T29 | Remove desktop and separate phone build targets and retain Android tablet verification only. |
| T30 | Preview-only diagnostics can capture a one-time app launch, Settings sections, zoom and optional Go runtime counters without logging note content. |
| T31 | Remove Analytics, activity counters, recaps, badges, leaderboard and the Google account sync used by those features. The profile picture stays local. |
| T32 | Open PDFs with sharp visible pages first, then prepare the rest of a twelve-page opening window as bounded previews. Visible rendering takes priority. |
| T33 | Keep the PDF point under the fingers during pinch and use the latest +/− tap as the zoom target. Reuse ink while zoom changes. |
| T34 | Render uncached pages at a bounded preview size during motion, then request sharp output after the viewport settles. |
| T35 | Use fingers for navigation from the first touch, including imported PDFs and images. Stylus writing works on contact; palm rejection remains enabled. |
| T36 | Fit a newly imported PDF’s first page to the available viewport; restore each notebook’s last zoom and reading position without resaving PDF content. |
| T37 | In private previews only, record whether PenDock is enabled, drawn or collapsed and which built-in controls were tapped. No note content or touch coordinates. |
| T38 | Use immediate PenDock button feedback instead of extra easing frames. The optional walkthrough retains reduced-motion support. |
| T39 | Open a separate A4 writing sheet beside each original PDF page. The adjacent panes have no drawn divider; only the PDF pane has the eye control. |
| T40 | Add movable PenDock, a compact reading toolbar, and an inward crescent for native pen/highlighter choices. Optional Follow pen changes edges only after completed stylus strokes. |
| T41 | Reduce hidden row work and redundant input polling during Settings scrolling. Private diagnostics distinguish held list drags from kinetic scrolling. |

Use the ID or the feature name if a change needs to be revised or removed.

## Dot for Tablet v0.16.28 — private test

### 📖 PDF page turns
- The tablet's Previous/Next page controls and PgUp/PgDn move to the next real PDF page with a short directional transition. Tap or touch the canvas to interrupt. Reduce Motion changes pages immediately.
- Continuous PDF scrolling remains unchanged. This is not a page-curl effect or a pagination claim for EPUB, DOCX or HTML.

### ✍️ Search reviewed handwriting transcripts
- **More → Page transcript (manual)** saves text you enter or review against the current notebook page. **Library → Search inside** can find the text and take you to that page.
- Transcripts stay in the local notebook. This is **manual text entry**, not English handwriting recognition. No handwriting is sent or indexed automatically. Automatic recognition still needs a verified Android English stroke model.

### 🔒 Experimental private text note (Android 11+)
- **Settings → Your data → Private note** opens one new encrypted text note. Android asks for a supported fingerprint or the device screen lock. Saving also re-authenticates; leaving discards unsaved changes.
- This is not a lock for existing notebooks, PDFs or downloaded files. The private note is excluded from the Library, search, Recents and backups. Resetting or uninstalling the app can make it unrecoverable.
- Device authentication and restore behavior have not been tested on a physical tablet yet. Use only sample text in this build, not sensitive notes.

## Dot for Tablet v0.16.27 — private test

### 📂 Library and Home
- **One horizontal navigation bar.** Notebooks, Templates, appearance and Settings stay within reach. The single **+** menu handles both creating and importing; there is no second Import button or inactive Change picture button.
- **Organize by folder, book or category.** Create and rename local folders, choose a color and icon or custom symbol, and add folder tags. The Library can use those tags when filtering documents inside the folder.
- **Browse by time.** Group or filter by a document's last-modified Month or Date, or return to Recent and A–Z. Date filters work alongside folder and tag filters.
- **Search inside files.** Run an explicit local content scan for typed notes, visible HTML and PDFs with a text layer. Results carry a snippet and page link where available. This is not automatic handwriting recognition or OCR for entire scanned books.
- **Separate ink notes from PDFs.** Saved-content filters distinguish standalone handwritten notebooks, plain PDFs and PDF notes. Unknown or flattened content is not called a plain PDF by guesswork.
- **Preview without opening.** Hover with a supported stylus over a Library card to see a larger cached first-page preview. If there is no thumbnail, Dot shows the file details instead. Keeping this separate from opening avoids an unexpected page switch.

### 🗂️ PDF reader and side notes
- **Proper PDF and Notes tabs.** Back, Pages and More live in the same compact header. The active tab is clearly marked, and **Page N** stays beside the writing-margin control. New split views start 50:50 and the widths remain adjustable.
- **Blank notes with guides.** New side notes have top, left and right writing margins. Existing note paper and annotations are not restyled.
- **Pages under Pages.** The page-outline button opens a compact tray beneath it without hiding PenDock. Hover enlarges a thumbnail; tap to go to the page.
- **Controls follow hover.** In side-by-side reading, the page and zoom controls can follow the pointer or supported stylus across panes without changing the writing focus. The zoom buttons no longer show the extra Stylus label.
- **Highlighted text and starred lines.** Open Pages → Highlighted text to view saved PDF highlights. Star useful entries, or tap to return to the page and highlighted region. Image-only marks appear as page marks if no text can be verified; this list is not OCR.
- **Read more local formats.** Open DRM-free EPUB and macro-free DOCX as read-only copies. EPUB preserves spine order and supported local images; DOCX preserves standard headings and text, not full Word layout. Legacy binary DOC is not supported.
- **Adjustable auto-scroll.** The formatted reader offers three speeds. It never starts automatically and stops on a page touch, window focus loss, closing the reader, or reaching the end.
- **Rename from the title.** Rename Dot’s local copy without renaming the original download. The title gets a file-type badge when the format is known. Existing notes with no recorded import type show their actual stored format.

### ✍️ PenDock and writing tools
- **Magnetic dock slots.** While dragging, guides appear at the top, left and right. Releasing near a slot snaps the dock into place; the guides then disappear.
- **Three arcs, in order.** Choose a pen first. Adjust nib size, stroke behavior or color in its own controls. Opening Color shows swatches, favorites and a custom hue/brightness/hex picker.
- **Tools you can recognize.** Pen, highlighter, eraser and lasso use distinct silhouettes. A top-docked rail shows the drawing tools directly; More only holds the tools that do not fit.
- **Hover labels stay on-screen.** Short tooltips open inward on edge rails and above bottom controls, so labels remain readable in narrow panes.
- **Optional tools near the page.** After a short stylus pause, a movable tray puts common writing actions near the work. The edge PenDock fades while the tray is present and returns when it dismisses.

### 📤 Reader menus, exports and saving
- **One Export entry.** Choose PDF, PNG, Markdown or HTML where supported. Star frequently used formats and switch between Favorites and All formats. The Markdown and HTML notebook exporters export typed text.
- **Fewer menu rows.** Search and the light/dark control are easy to reach in the reader, with a compact fallback on narrow panes. **More → Settings** stays available without going back to Home. Routine Tour and update entries are no longer repeated in More.
- **Switch notebooks from the Back control.** Hover or hold to preview the local Recent/All lists, or tap normally to go Home. Select a row to switch after saving pending work.
- **Clearer settings.** About shows app details only. Resource and crash checks live under Diagnostics. Stylus settings are grouped together, and optional barrel-button actions require an actual button event from Android, not a proprietary pairing routine.
- **No interruption for a successful notebook save.** Autosave still runs, and write failures still display an alert.
- Removed the external Circle to Search shortcut and its companion integration. Dot’s own text search is unaffected.

### 🕒 Continue work and study reminders
- **Continue where you left off.** Start on Home with a Continue card, or set Dot to reopen the last available notebook. Existing per-document PDF page and zoom restoration still applies. An optional summary shows the last session's start, end and foreground time. Foreground time is not a reading measurement.
- **Break and test reminders.** Enable a 15-, 25- or 45-minute foreground break reminder. Add, edit and remove dated test reminders locally; due reminders surface when Dot is open or next opened. No background alarm delivery is promised.
- **Pen hover in Settings.** Hover highlights the available setting or section; only tapping changes it. The descriptions stay readable and the current notebook remains open behind the Settings panel.

### ⚡ Reliability and diagnostics
- **Open with PDF guards.** The first app frame is submitted before external import work, large tablet PDFs can be read from disk without holding two whole-file copies, and PDFs with no readable pages return an error instead of terminating the app.
- **Long swipes.** Fling motion advances by elapsed time when a frame arrives late. PDF render completion only refreshes visible pages instead of walking the full document.
- **Local crash classification for test builds.** Diagnostic export can include the previous Android process exit reason when the OS recorded it. It distinguishes an app-not-responding event, a crash and a low-memory exit without exporting note contents or crash traces.

### 🎨 Android launcher
- The new stylus-and-tablet icon uses a distinct Dot mark, with adaptive shapes and a monochrome layer for supported themed launchers.

### Not in this private build
- English handwriting recognition and searchable transcripts are not enabled. The local search above uses real text already present in supported files.
- Per-note encrypted locking with fingerprint/device credentials is not enabled. A hidden preview alone is not encryption.
- EPUB and DOCX use a scrolling reader, not paper-style page flips. Confirm the Open with flow and physical pen behavior on the target tablet before promoting this build publicly.

### Tablet redesign (private candidate)

- Library now has a compact Continue reading row and one Import action.
- Settings has categories on wide tablets instead of one long combined list.
- Reader retains a compact navigation header. PenDock's edge-flush rings
  rotate with swipes and reveal options only on tap.
- Formatted HTML now opens as an isolated read-only document instead of
  being flattened. Editable Markdown and typed note export are unchanged.
- Added cross-file study links, source-linked excerpts and native revision cards.
- PDF viewport lookup and pixel conversion use less CPU work. Idle memory
  trimming has no periodic polling. Samsung on-device validation is separate.

### Private preview v0.16.18

- Hover over PDF sticky notes with a stylus. Move markers independently of
  their optional exact-word links.
- Select a scanned Hindi/English PDF region for offline OCR and review it
  before saving a source-linked note.
- Export selected PDF pages off the UI thread; reject incomplete writes.
- Accept supported image/PDF drops in Android split-screen. Optional live
  pen prediction never enters saved strokes. Preview diagnostics report
  Android window timing, not measured screen presentation FPS.

### Private preview v0.16.19

- Add personal chapters and subchapters in Pages without changing the
  original PDF. Existing chapter and source links use saved page IDs.
- PDF page notes can switch to an adjustable writing margin on wide screens.
- Backups include open drafts and page notes. Verify a ZIP without restoring
  it or replacing any notebook.
- Page setup has fast layer switching and visibility; hidden work stays in
  the notebook and out of exports.
- No cloud sync or automatic handwriting recognition is enabled in this build.

### v0.16.20 public preview

- Offer a skippable first-run feature guide from the tablet Library. Open it again from Settings → About → Feature guide. The guide does not enable PenDock, start diagnostics, or require an account.
