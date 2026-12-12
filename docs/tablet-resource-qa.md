# Private tablet QA: RAM, battery and background work

The preview's **Settings → About → RAM & battery check → Start check** takes
low-rate resource readings for up to ten minutes. No frame trace is collected
in this mode. For scroll hitching, use the regular two-minute Diagnostics
recording and, if needed, enable Runtime counters first.

For a short comparison, use the same notes/PDF with a similar screen
brightness and refresh rate. Unplug the tablet. Keep it on Dot for about
two minutes, press Android Home for two minutes, then return to Dot and tap
**Export** under Diagnostic report. Do not force stop or swipe Dot away
before export, since the report is in memory. No log is uploaded by the app.

- **RAM:** sampled process PSS (actual resident RAM apportioned across shared
  pages); the highest value is the highest sample, not a precise peak.
  The optional Go heap figure is different. Independent processes such as
  the Android WebView renderer are not counted in Dot's process PSS.
- **Activity:** Android onStart/onStop identifies when the tablet app is
  visible. The log records elapsed time and CPU time while not visible,
  not whether a background service was present. A cached process is not
  automatically doing CPU work.
- **Battery:** Android's charge counter and percent describe the whole
  tablet. They are not a per-app estimate. No change on a short test does
  not mean zero energy; other apps, screen and radios matter. A summary
  charge delta is shown only if sampled readings are unplugged and
  available. Android Battery usage provides the OS's own app-level
  estimate when supported.

This is opt-in preview diagnostics only. It does not hold a wake lock, add
permissions, start a background service or collect any note content.
