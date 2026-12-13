# Experimental private text note

Build a **private test APK only** with `DOT_TABLET_PRIVATE_VAULT=1`. This feature is off by default. Android 11+ shows **Settings → Your data → Private note**. Older versions do not show it.

- This creates a separate local text note, **not** a lock for existing notebooks, PDFs, images, annotations, or exported copies. Nothing is migrated or deleted.
- Unlock and Save and lock each require supported strong biometrics or the Android screen PIN, pattern or password. Dot does not receive credentials. Unsaved edits are discarded when leaving, switching away or canceling authentication. The previous saved version stays available after a canceled or failed write.
- Each note record uses an auth-per-operation Android Keystore AES-256-GCM key. The ciphertext file is in the system no-backup directory, separate from Dot's Library/search/preview/exports and app notebook backups. The native activity is not exported, excludes itself from Recents and requests a secure window. The editor disables state persistence, ordinary copy/cut/share, autofill, content capture and requests no personalized keyboard learning.
- Enter sensitive text only with a keyboard and accessibility services you trust. This does not protect against a compromised device or someone who knows your device unlock credential. There is intentionally no recovery/export feature. Reinstalling the app, resetting the device or invalidating the device-bound key can make stored text unrecoverable.
- Test before enabling by default: Android 11+ with no screen lock, PIN/pattern fallback and strong fingerprint, lock/reopen after killing the app, cancel/retry, interrupted save, app switching/screen lock/rotation, deny screen capture, and confirm Android/Dot backup archives and indexes do not contain the sentinel note. Existing files should remain unchanged.

Run the standalone Java codec check (requires JDK, no device):
```sh
out=$(mktemp -d)
javac --release 11 -d "$out" android_tab/vault-java/app/dot/PrivateNoteCodec.java android_tab/vault-test/app/dot/PrivateNoteCodecTest.java
java -cp "$out" app.dot.PrivateNoteCodecTest
rm -r "$out"
```
