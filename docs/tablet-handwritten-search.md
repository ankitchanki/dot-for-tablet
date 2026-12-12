# Handwritten search: offline-safe foundation

This is not a user-facing handwriting recognizer yet. No menu, automatic model
download, telemetry integration, page crawl, or handwriting conversion was
added. Printed PDF OCR is a separate feature and is not used here.

The preparation/index code selects strokes already saved in a single explicitly
chosen page rectangle; preserves file order and original stroke sample order;
copies only pen trajectories from one visible layer; and never rewrites the
original page. Hidden layers, highlighters and known vector shapes are omitted.
An edge-crossing stroke or multiple visible layers with selected ink is an
explicit error instead of an attempt to reconstruct chronology. Freehand
drawings and writing look the same to the selection code: review and a real
recognizer are still needed. The code enforces request caps, supports
cancellation, and keeps reviewed Hindi/English phrases separate from the native
ink in an in-memory, per-notebook index with stable page/region references.
Search supports Unicode normalization without deleting Devanagari diacritics;
open only after checking that the source geometry has not changed. No
timestamps were persisted with historical strokes, so none are fabricated.

## Android integration findings

- [Google ML Kit Digital Ink on Android](https://developers.google.com/ml-kit/vision/digital-ink-recognition/android)
  describes vector strokes and on-device recognition, with a separately
  downloaded, roughly 20 MB model per language. Google lists Hindi
  (`hi`) and English for India (`en-IN`) in its
  [official model table](https://developers.google.com/ml-kit/vision/digital-ink-recognition/base-models).
  The published `Point.create(x, y)` overload permits samples without time.
- [Official Maven POM](https://dl.google.com/dl/android/maven2/com/google/mlkit/digital-ink-recognition/19.0.0/digital-ink-recognition-19.0.0.pom):
  client 19.0.0 has 15 direct dependencies, including WorkManager,
  Google Play Services APIs, Firebase components, DataTransport and OkHttp.
  Dot's custom Go/Java packager does not resolve this Maven graph or perform
  general Android AAR manifest/resource merging. Dropping in a JAR would not
  constitute an installable, tested integration.
- [Google's ML Kit terms and privacy](https://developers.google.com/ml-kit/terms)
  distinguish on-device recognition (input/output not sent to Google) from
  possible server communication and usage/performance metrics. Do not advertise
  a strictly no-network implementation with this SDK. The product would need a
  separately authorized model setup/privacy decision, official dependency
  integration and an airplane-mode device test, or an audited offline vector
  recognizer with appropriate model redistribution rights.

Before enabling recognition: make both model selection and download explicit
if the user authorizes that route; only index an explicitly selected region;
bound one request at a time; allow cancel and reviewed corrections; verify
mixed-script accuracy and stale-region handling on real saved stylus samples.
Do not relabel scanned text OCR or a manually entered transcript as automatic
handwriting recognition.
