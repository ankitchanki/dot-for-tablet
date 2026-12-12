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
- Optional Circlet shortcut uses the installed companion's normal Android
  launch. No companion code, overlay permissions or screenshots are built in.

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
