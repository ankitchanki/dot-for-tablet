# Dot for Tablet · Android build

This fork builds one app for Android tablets. The default APK is ARM64;
add x86-64 only for an Android emulator. Go host tests and vendored Gio
sources are build dependencies, not additional app targets.

## Build from the repository root

Use Go 1.26.3, JDK 17 or later, and an Android SDK with the following components:

```sh
sdkmanager "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"
# Set ANDROID_HOME to your SDK directory first.
export ANDROID_NDK_ROOT="$ANDROID_HOME/ndk/27.2.12479018"
VERSION=0.0.1 ./android_tab/build.sh
# Optional: include the x86-64 emulator ABI.
ARCH=arm64,amd64 VERSION=0.0.1 ./android_tab/build.sh
```

Output: `android_tab/build/dot-android-tab.apk`. Use a numeric
`major.minor.patch` version. The build also packages the Android launcher,
the file-opening and back-gesture bridges, and the app-private storage setup.
The `tabletpreview` tag is for host tests, not a desktop app.

## Signing and testing

Without a configured keystore the script uses a disposable test key.
Use a spare emulator for local builds. Do not uninstall a working app
to resolve a signature mismatch: **uninstalling can delete notebooks**.
Back up notes before testing a preview. Local builds and separately
signed previews are not interchangeable.

For a distributable update, keep the installed package ID and its signing
certificate, and increase the version code. Set `DOT_ANDROID_REQUIRE_KEY=1`,
`DOT_ANDROID_KEYSTORE` (path) and `DOT_ANDROID_KEYSTORE_PASS` securely.
Do not commit keys or passwords. The verification workflow never publishes.

```sh
adb install -r android_tab/build/dot-android-tab.apk
```

## Tablet controls

- The Library offers a skippable **Feature guide** on first use. Reopen it under
  **Settings → About** at any time; it does not enable PenDock, OCR, or diagnostics.

- A stylus writes with supported pressure and tilt, even on first contact.
  Fingers never draw or erase: one finger pans and two pinch to zoom. A two-finger tap undoes;
  three-finger tap redoes.
- Long-press a notebook on Home for actions. Open PDF or text files
  from Android Files. [Note import limits](../docs/tablet-note-import.md)
- Under **Settings → Writing → PenDock**, tap **Preview** for a replayable
  guide. PenDock starts off. Its controls run inside the notebook, with no
  separate app or accessibility service. Tap Pen to browse nibs, then pick one to configure its size, stroke pattern and color. Color opens swatches, a recent-color pin, and a custom picker.
- Local diagnostics are opt-in and compiled only when building with
  `DOT_TABLET_DIAGNOSTICS=1`. [How to record a short test](../docs/tablet-preview-diagnostics.md)

### Pen to Text

Tap the Text tool, then tap it again (or open its style options) and select **Pen to Text**. On Android 14+ with a compatible stylus and keyboard that enables Android's stylus handwriting, write directly inside the native editor. Check the recognised text, then choose **Insert** to add one editable text item to the current page. A single undo removes it. **Cancel** does not insert anything. Typing or pasting is available as a fallback, including on Android 9–13. Dot does not recognise or change existing ink and does not send handwriting to a network service; recognition capabilities, supported languages and processing are controlled by the selected system keyboard.

### Experimental live stylus prediction

For device testing only, set `DOT_TABLET_PREDICTION=1` when building. The default build does not enable it. On Android 14+ and a device/source that reports platform motion prediction support, ordinary single-stylus contact can add a small, short-lived visual tail to solid opaque pen ink. It never changes recorded points, pressure, palm rejection, saved notes or export. Hardware without prediction continues with real samples. This is not Jetpack front-buffered rendering, and its visual benefit has not been measured on a physical device.

### Backup and verification

In **Settings → Your data**, choose **Back up notebooks** to save a local ZIP of the notebook folder and PDF side notes. Dot finishes open drafts and waits for in-progress notebook saves; a failed save stops backup before the file picker. The ZIP is built and checked locally before it is copied to the chosen destination. Previously created, marked Dot backups are skipped instead of being nested, while other ZIP assets are still included. PDF side notes are stored in the archive under `.dot-backup/page-notes/`. An edited notebook outside the library must be saved to the library before starting a backup.

**Verify backup** separately reads and checks ZIP paths and entry checksums, without restoring, extracting, or modifying anything. The check is bounded to 4 GiB of archive input, 8 GiB of uncompressed payload, and 10,000 entries. The backup includes the local folder, not external documents referenced by Xournal++ files or a cloud sync service.
