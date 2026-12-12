# Offline scanned PDF OCR pilot

Build from the existing Android SDK/NDK setup with
`DOT_TABLET_OCR=1 ARCH=arm64 sh android_tab/build.sh`. The first build fetches
the pinned Tesseract4Android 4.9.0 AAR and tessdata_fast 4.1.0 Hindi and English
models; subsequent builds verify the downloaded bytes against checked hashes.
The feature is not enabled in regular APKs. The APK carries its models and
recognizes regions locally, without network access, automatic upload, a
Google Play dependency, or a temporary PDF/image file. It copies the model
assets to Android's private app files on first use. The source, crop, and
recognized text are not transmitted.

In a saved PDF, open the menu, choose **OCR region to page notes…**, and tap two
opposite corners surrounding a small printed passage. Review/edit the result
before selecting **Add to notes**. A linked text item appends after existing
content; it can return to the original page and region. Cancel or Android Back
abandons the result, and cancellation attempts to interrupt current
recognition. Page rendering or model initialization already running may still
finish in the background; any stale result is discarded without modifying
notes. Scan print quality, layout, and script can affect the transcription.

The supplied 150 DPI scan fixture comprises a raster-only page with synthetic
English and Hindi phrases, with an English line above the intended region to
test exclusion. On Linux with both models installed, run:
`DOT_OCR_PREVIEW=1 TESSDATA_PREFIX=/path/to/models go test -tags tabletpreview ./internal/ui -run TestStudyOCR -v`.
Set `EGL_PLATFORM=surfaceless` and project-specific EGL/Go paths as necessary.
This exercises real Tesseract region OCR and the application’s edit, cancel,
notes opening and exact source-anchor flow on the tablet preview. It is not a
substitute for testing the native Android JNI path on-device.

References:
- https://github.com/adaptech-cz/Tesseract4Android/tree/4.9.0
- https://github.com/tesseract-ocr/tessdata_fast/tree/4.1.0
- https://tesseract-ocr.github.io/tessdoc/Data-Files.html

## Packaging and distribution gates

The opt-in APK embeds `assets/ocr/NOTICE.txt` and complete verbatim upstream
license/notice texts in `assets/ocr/licenses/`. The notice identifies the
unmodified AAR and exact upstream source versions, including the IJG
acknowledgement. No third-party source changes were made. Copies of these notices
are maintained in `android_tab/ocr_licenses`.

For an OCR test APK, run
`python3 android_tab/check_ocr_apk.py APK NDK_ROOT` after a build such as
`DOT_TABLET_OCR=1 ARCH=arm64,amd64 sh android_tab/build.sh`. It checks the
archive layout, exact notice files, model SHA-256s, ELF architectures, 16 KiB
load segment alignment for both 64-bit ABIs, and every strong OCR native import
against other bundled OCR libraries and the Android API 28 NDK stubs.
APK-signature verification is separate: `apksigner verify --verbose APK`.
This is package validation, not certification on a physical 16 KiB device.

The package installs on compatible ABI/API combinations only. Keep preview
signing separate from a public release and do not call the pilot stable until a
cold/offline Android run verifies mix-script recognition, editing and saving a
source-linked note, and Cancel/Back followed by another successful attempt.
Test on a physical ARM64 device before making it a default feature.
