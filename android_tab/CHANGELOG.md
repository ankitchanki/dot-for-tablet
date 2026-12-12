# Dot for Tablet change register

This is the Android tablet edition. The phone and desktop interfaces keep
their separate release paths. Entries are grouped so a feature can be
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
| T08 | No automatic Google sign-in prompt on the tablet’s first launch. Manual sign-in remains available. |
| T09 | Adaptive launcher icon with a monochrome layer for Pixel/Material You themed icons, and a legacy fallback. |
| T10 | Android Predictive Back for supported Settings routes, with cancel and commit behavior. Other routes keep system Back. |
| T11 | Settings shortcut moved next to the theme control, in both sidebar layouts. |
| T12 | Import Markdown and HTML as editable notes; export visible typed text as Markdown or HTML. |
| T13 | Place the writing toolbar and Zoom controls independently, then lock the layout or reset it. |
| T14 | Tablet-first README with emulator captures, installation guide, and Android-only free/paid comparison. |
| T15 | Align the File and Page setup panels on a shared grid; keep default navigation and Zoom pills on the same baseline. |

Use the ID or the feature name if a change needs to be revised or removed.
