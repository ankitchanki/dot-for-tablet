# Tablet redesign performance gate

Keep the Android tablet preview private while UX and stability are being validated. Do not create any release, upload a new APK to a public host, merge upstream, or tag it as stable as part of this work.

## Architecture decision

- Rebuild the reader chrome, Home, Settings and edge tools around the tablet workflow without rewriting the file format or the ink model.
- Use the Go/Gio engine as the compatibility baseline. A small Kotlin/Compose Home/Settings alternative can be benchmarked independently. A prototype must use equivalent test data, offline mode and realistic first-open behavior. A faster Settings prototype does not prove a faster ink surface or PDF renderer.
- If PDF rasterization is confirmed as a dominant bottleneck, prototype Android PdfRenderer for the visible preview only. Compare modern and older supported Android versions and complex PDFs. Keep existing PDFium paths for text, outline, export and compatibility until tests demonstrate parity.
- Use Android low-latency rendering as a separate experiment for the temporary, in-progress stroke. Preserve pressure, tilt, eraser, palm/finger rejection and committed stroke data. Not an optimization for full-page zoom/scroll.
- Consider Rust only for a traced, isolated hotspot with measurable net benefit after including the Android/Go/native boundary and data conversion. No extra language runtime or cross-language calls in the per-frame drawing path without evidence.

## Local gates

Use a release-optimized diagnostics build and the same Samsung tablet, actual reported refresh rate, input, documents and orientation. Use backups, not original notes. Run multiple identical trips on preview 9 and the candidate, alternated after a short cooldown.

| Journey | Measure |
| --- | --- |
| Home cold/warm, then Recent resume | Time to interactive Home, time to first visible PDF and sharp page, restored page/zoom, PSS |
| Settings drag and fling | Missed-deadline percentage and p95/p99 frame overrun; verify categories and no control lost |
| Long PDF: text and scanned | Drag/fling, rapid reversals, pinch; check frame timing, memory high-water and texture cache behavior |
| PenDock and note edits | Continuous rotation, both edges, recent/starred tools, rail does not mark paper, stylus touch and commit/undo |
| Study links, notes, recall and HTML | Exact source/back, reopen durability, layout survives rotation; offline HTML with SVG, photos, tables; no script execution or network |
| Idle, screen off/resume and repeated use | PSS from dumpsys meminfo and low-memory signals, CPU/GPU activity and job/wake counts; compare energy in a controlled interval rather than promising zero battery usage |

Use Android system FrameTimeline/Perfetto or release Macrobenchmark to judge missed display deadlines. Go UI callback gaps and host benchmarks are diagnostic, not measurements of frames shown to the user. One frame is roughly 11.1 ms at 90 Hz and 8.3 ms at 120 Hz. Report medians and tail values (p95/p99) and use the hardware's actual active mode. Typical idle may still incur OS activity.

Validate import, export, autosave, orientation, background/foreground and process restart on backup copies. No merge/release until UI issues are clarified and the user asks to publish.
