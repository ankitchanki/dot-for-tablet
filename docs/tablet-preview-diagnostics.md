# Testing scroll on a tablet

Use the signed **diagnostic preview** to test on a physical device. It
updates the tablet fork preview, not the original dot! app. Back up
important notebooks before testing any preview build.

## Record a short reproduction

1. In **Settings → About → Diagnostics**, start a recording.
2. Scroll Settings up and down with your finger for about 5 seconds.
   Include a short pause with your finger still on the glass, then lift.
3. Open a PDF that reproduces the lag and scroll for about 5 seconds. If
   possible compare a fresh open with reopening the same PDF from Home.
4. Return to **Settings → About → Diagnostics**, stop the recording and export
   the report. Tell us which screen felt slow and whether the first
   PDF page was already visible when scrolling started.

Record just one short repeatable problem at a time. You can use a
non-sensitive PDF. Recording is off by default and stays on the device
until you explicitly export it.

The report is for app diagnostics: coarse device/display information,
timing and categorized app events. It does not include notebook text,
PDF contents, file paths, account details or general device logs. App
timings are not the same as a measurement of presentations by the display.
A process termination or native crash can prevent the report from being
exported. Stable builds omit the recorder.

## Isolate one cause per recording

For a PDF jump, keep the same document and zoom. Do one continuous
finger swipe, then release and let it glide. Don't pause mid-swipe.
For a Home stall, add one small mark on a backed-up PDF, then tap
Home and reopen it from Recents. Record the two cases separately.
Mention which device you tested. Reports from one Android model do
not measure behavior on another model.

Report v2 distinguishes viewport displacement, a held touch, and
an active scroll animation. Dispatch measures the time between Gio
creating the frame event and the Go app loop receiving it. Callback
time is the result-drain portion of layout, not a separate frame.
The refresh hint is a display configuration reading at attachment,
not a count of presented or dropped frames.

## Capture a launch, scroll, or zoom

- For a live test, open Settings → About → Diagnostics and tap Start.
- To include startup, tap **Record next launch → Arm once**. Save any active
  edits, fully close the app, and reopen it within 30 minutes. The switch is
  consumed before recording starts, and can be cancelled before restarting.
  It captures the app-loop launch and first completed frame, not Android's
  launcher time before the app process starts.
- **Runtime counters** adds optional Go heap size and completed GC cycles.
  Select it before starting. A GC counter change is not pause duration or
  proof that GC delayed a frame. Use **Mark** between test cases if useful.
- Test a normal PDF fling, then pinch and use +/− separately. A report
  records the top visible Settings group, screen, whether zoom changed, and
  measured app timings. It does not record setting values, file names,
  input coordinates or content.
- Report v3 compares consecutive moving app frames with the reported display
  mode. On a 120 Hz display that reference is approximately 8.33 ms. The
  count of long app intervals is not a count of display frames dropped:
  Android can change rate, and these timings end before actual presentation.

Recording stops after two minutes and never uploads automatically. Export
the report explicitly. Analytics and this preview-only test tool are separate;
stable builds do not include the latter.

If this report cannot explain a visible hitch, [Android System Tracing](https://developer.android.com/topic/performance/tracing/on-device) can help correlate scheduling, graphics and display events. Dot renders into a SurfaceView; do not assume the standard [FrameTimeline jank table](https://perfetto.dev/docs/data-sources/frametimeline) contains all of its frames. Only capture a short reproduction on your own device; a system trace can contain more device-wide information than the Dot report.

## Android window timings and display mode (v6)

Start **Settings → About → Diagnostics**, then do a Settings scroll, PDF
finger scroll and PDF pinch zoom. Stop and export the report. The v6 report
adds separate `settings_scroll`, `pdf_scroll` and `pdf_zoom` rows and
labels unattributed observations `unscoped`.

- **Display mode** is sampled from the Android display when each interaction
  begins and when Android signals a display change; the minimum and maximum
  observed refresh rates are in millihertz (120,000 means 120 Hz). This is an
  OS-reported active mode, not displayed FPS.
- **Window timing** uses Android's [FrameMetrics](https://developer.android.com/reference/android/view/FrameMetrics).
  An Android-reported deadline is available from API 31 onward, when the
  renderer provides it. Only a frame with a reported deadline is eligible
  to be counted late; no fixed 60/120 Hz deadline is substituted.
- **What this cannot show:** Dot's Gio renderer uses a separate SurfaceView.
  Android window samples are not proof of how often its PDF surface was
  presented. A row with zero window samples or zero deadline samples means
  no such samples, not that the PDF was smooth. Callback drops count timing
  callbacks lost, not displayed frames dropped. Interaction classification
  uses intended-vsync timestamps near Go-side gesture state transitions and
  is approximate.
- Only a normal, explicitly started diagnostic recording registers the
  Android listener (including one-shot armed launch). The RAM/battery-only
  check and stable builds do not register it. No content or input coordinates
  enter the new metrics, and there is no upload.
