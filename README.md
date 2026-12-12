<p align="center">
  <img src="android_tab/appicon.png" width="104" height="104" alt="Dot for Tablet icon">
</p>

<h1 align="center">Dot for Tablet</h1>
<p align="center"><strong>A pen-first notebook and PDF workspace for Android tablets.</strong><br>
Write, annotate, and import study notes without an account.</p>

<p align="center">
  <a href="https://github.com/ankitchanki/dot-for-tablet/releases">Download the Android preview</a>
  · <a href="android_tab/CHANGELOG.md">Change register</a>
  · <a href="android_tab/README.md#build">Build from source</a>
</p>

<img src="android_tab/screenshots/pdf-workspace.webp" alt="Dot for Tablet PDF workspace with the PenDock rail" width="100%">

## Made for a tablet

- **Write and annotate.** Use a stylus with pressure and eraser support, annotate PDFs, and keep your notes in local `.dott` or `.xopp` files.
- **Optional PenDock.** Open **Settings → Writing → PenDock** for Pen, Highlighter, Eraser, Undo and Redo beside the page. Tap **Preview** for the animated guide. PenDock is off by default and runs inside Dot, not as an overlay.
- **Bring your notes.** From Home, use **Open / Import…** to open Markdown and HTML as readable, editable notes. HTML is treated as text and structure, not executed as a website.
- **Take your notes with you.** Choose **Export text as Markdown** or **Export text as HTML** from the notebook menu. Use `.dott` to keep editing pen strokes and layout, or PDF to share their appearance.
- **Quick Settings.** Tap the gear next to the Light/Dark theme shortcut. No Google sign-in prompt on first launch.
- **Android integration.** Supports adaptive and themed launcher icons on compatible launchers, plus Predictive Back previews for supported Settings routes on Android 14+.

<details>
<summary>See the PenDock walkthrough</summary>
<br>
<img src="android_tab/screenshots/pendock-preview.webp" alt="PenDock guide showing pen, eraser, undo and replay controls" width="100%">
</details>

*Screenshots show the app running in an Android tablet emulator. The PDF contains synthetic test text.*

## Install the preview

Download the **ARM64 tablet APK** from [Releases](https://github.com/ankitchanki/dot-for-tablet/releases). The preview is test-signed and installs alongside the upstream Android app with separate storage. **Keep the original app installed.** Import a sample file into the preview if you want to compare behavior.

Emulator and source tests cover Settings, PDF reopening and PenDock. Physical-device frame rates and cold PDF timings have not been verified. See the [tablet build guide](android_tab/README.md) and [change register](android_tab/CHANGELOG.md) for details.

## Upstream and license

Dot for Tablet is a fork of [dot! by Anik Chand](https://github.com/anikchand461/dot). For the desktop and phone editions, go to the upstream project. This fork retains the [Apache 2.0 license](LICENSE).
