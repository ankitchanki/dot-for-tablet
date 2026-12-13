package app.dot;

import android.app.Activity;
import android.app.KeyguardManager;
import android.content.Context;
import android.content.Intent;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.Build;
import android.os.Bundle;
import android.os.CancellationSignal;
import android.os.Handler;
import android.os.Looper;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.text.InputFilter;
import android.text.InputType;
import android.text.TextUtils;
import android.util.AtomicFile;
import android.view.ActionMode;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.view.textclassifier.TextClassifier;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileNotFoundException;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.CharBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;

/** New local text note, deliberately isolated from existing notebook/import/search systems. */
public final class TabletPrivateNoteActivity extends Activity {
    private static final String ALIAS = "dot.tablet.privateTextNote.v1";
    private static final int AUTH = BiometricManager.Authenticators.BIOMETRIC_STRONG
            | BiometricManager.Authenticators.DEVICE_CREDENTIAL;

    private final Handler ui = new Handler(Looper.getMainLooper());
    private AtomicFile file;
    private TextView message;
    private EditText editor;
    private Button open, save, lock;
    private CancellationSignal pending;
    private byte[] pendingText;
    private boolean authorized;
    private boolean resumed;
    private boolean focused;
    private Runnable deferredUnlock;

    public static boolean available() { return Build.VERSION.SDK_INT >= 30; }

    public static boolean launch(Context ctx) {
        if (!available()) return false;
        try {
            Intent intent = new Intent(ctx, TabletPrivateNoteActivity.class);
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
            ctx.startActivity(intent);
            return true;
        } catch (RuntimeException e) {
            return false;
        }
    }

    @Override protected void onCreate(Bundle ignored) {
        super.onCreate(ignored);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        if (Build.VERSION.SDK_INT < 30) { finish(); return; }
        setTitle("Private note");
        file = new AtomicFile(new File(getNoBackupFilesDir(), "private-text-note-v1.bin"));

        LinearLayout layout = new LinearLayout(this);
        layout.setOrientation(LinearLayout.VERTICAL);
        layout.setSaveFromParentEnabled(false);
        int padding = Math.round(20 * getResources().getDisplayMetrics().density);
        layout.setPadding(padding, padding, padding, padding);
        if (Build.VERSION.SDK_INT >= 26) layout.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        if (Build.VERSION.SDK_INT >= 29) layout.setImportantForContentCapture(View.IMPORTANT_FOR_CONTENT_CAPTURE_NO_EXCLUDE_DESCENDANTS);
        TextView title = new TextView(this);
        title.setText("Private note");
        title.setTextSize(26);
        layout.addView(title);
        message = new TextView(this);
        message.setTextSize(15);
        layout.addView(message);

        editor = new EditText(this) {
            @Override public boolean onTextContextMenuItem(int id) {
                if (id == android.R.id.copy || id == android.R.id.cut || id == android.R.id.shareText) {
                    return false;
                }
                return super.onTextContextMenuItem(id);
            }
        };
        editor.setSaveEnabled(false);
        editor.setSaveFromParentEnabled(false);
        editor.setTextIsSelectable(false);
        editor.setTextClassifier(TextClassifier.NO_OP);
        // Do not surface a system "Process text" or smart-selection action for
        // private text, even where an external keyboard can select it.
        ActionMode.Callback noExternalSelectionActions = new ActionMode.Callback() {
            public boolean onCreateActionMode(ActionMode mode, Menu menu) { return false; }
            public boolean onPrepareActionMode(ActionMode mode, Menu menu) { return false; }
            public boolean onActionItemClicked(ActionMode mode, MenuItem item) { return false; }
            public void onDestroyActionMode(ActionMode mode) {}
        };
        editor.setCustomSelectionActionModeCallback(noExternalSelectionActions);
        editor.setCustomInsertionActionModeCallback(noExternalSelectionActions);
        editor.setLongClickable(false);
        editor.setImeOptions(EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        editor.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        editor.setFilters(new InputFilter[]{new InputFilter.LengthFilter(16_384)});
        editor.setGravity(android.view.Gravity.TOP);
        editor.setHint("Write a private text note");
        layout.addView(editor, new LinearLayout.LayoutParams(-1, 0, 1));

        open = button(layout, "Unlock private note", v -> unlock());
        save = button(layout, "Save and lock", v -> save());
        lock = button(layout, "Lock without saving", v -> relock("Locked. Unsaved edits were discarded."));
        setContentView(layout);
        closed("On this device only and not backed up. Uninstalling, resetting the device, or losing the screen-lock key may make this note unrecoverable.");
    }

    private Button button(LinearLayout layout, String label, View.OnClickListener handler) {
        Button button = new Button(this);
        button.setText(label);
        button.setOnClickListener(handler);
        layout.addView(button);
        return button;
    }

    private SecretKey key(boolean create) throws Exception {
        KeyStore store = KeyStore.getInstance("AndroidKeyStore");
        store.load(null);
        SecretKey key = (SecretKey) store.getKey(ALIAS, null);
        if (key != null) return key;
        if (!create) throw new IOException("Key unavailable");
        KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        generator.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setKeySize(256)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .setUserAuthenticationRequired(true)
                .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG | KeyProperties.AUTH_DEVICE_CREDENTIAL)
                .build());
        return generator.generateKey();
    }

    private boolean configured() {
        KeyguardManager manager = getSystemService(KeyguardManager.class);
        return manager != null && manager.isDeviceSecure();
    }

    private void unlock() {
        if (pending != null || !resumed) return;
        if (!configured()) { message.setText("Set an Android screen lock to use a private note."); return; }
        try {
            // First unlock authorizes creating a real encrypted empty note. Once opened,
            // later saves also authenticate against an encryption operation.
            final byte[] record = readIfPresent();
            boolean existing = record != null;
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            if (existing) cipher.init(Cipher.DECRYPT_MODE, key(false), PrivateNoteCodec.parameters(record));
            else cipher.init(Cipher.ENCRYPT_MODE, key(true));
            authenticate(cipher, true, used -> {
                if (record == null) {
                    writeCiphertext(PrivateNoteCodec.encrypt(used, new byte[0]));
                    showText(new char[0]);
                } else {
                    byte[] raw = PrivateNoteCodec.decrypt(used, record);
                    try {
                        CharBuffer decoded = StandardCharsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(raw));
                        char[] chars = new char[decoded.remaining()];
                        decoded.get(chars);
                        if (decoded.hasArray()) Arrays.fill(decoded.array(), '\0');
                        showText(chars);
                    } finally { Arrays.fill(raw, (byte) 0); }
                }
            });
        } catch (Exception e) {
            closed("Could not unlock. Saved data was not changed.");
        }
    }

    private void save() {
        if (!authorized || pending != null || !resumed) return;
        try {
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.ENCRYPT_MODE, key(false));
            char[] chars = new char[editor.length()];
            TextUtils.getChars(editor.getText(), 0, chars.length, chars, 0);
            try {
                ByteBuffer encoded = StandardCharsets.UTF_8.encode(CharBuffer.wrap(chars));
                pendingText = new byte[encoded.remaining()];
                encoded.get(pendingText);
                if (encoded.hasArray()) Arrays.fill(encoded.array(), (byte) 0);
            } finally { Arrays.fill(chars, '\0'); }
            closed("Confirm device authentication to save.");
            authenticate(cipher, false, used -> {
                writeCiphertext(PrivateNoteCodec.encrypt(used, pendingText));
                closed("Saved and locked.");
            });
        } catch (Exception e) {
            if (authorized) message.setText("Could not start secure save. Your edits are still open.");
            else closed("Not saved. The previous saved version was kept.");
            wipePending();
        }
    }

    private interface Authenticated { void apply(Cipher cipher) throws Exception; }
    private void authenticate(Cipher cipher, boolean revealsText, Authenticated authenticated) {
        CancellationSignal signal = new CancellationSignal();
        pending = signal;
        open.setEnabled(false);
        try {
            // A device credential prompt can temporarily pause this Activity.
            // If the system neither completes nor cancels, discard the pending
            // operation and any in-memory draft instead of leaving it live.
            ui.postDelayed(() -> {
                if (pending == signal) relock("Authentication timed out. Only the previous saved version was kept.");
            }, 90_000);
            new BiometricPrompt.Builder(this)
                .setTitle("Authenticate private note")
                .setAllowedAuthenticators(AUTH)
                .build()
                .authenticate(new BiometricPrompt.CryptoObject(cipher), signal, getMainExecutor(),
                    new BiometricPrompt.AuthenticationCallback() {
                        @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                            if (pending != signal || isFinishing() || isDestroyed()) return;
                            pending = null;
                            open.setEnabled(true);
                            try {
                                BiometricPrompt.CryptoObject object = result.getCryptoObject();
                                if (object == null || object.getCipher() == null) throw new IOException("No authenticated cipher");
                                Cipher approved = object.getCipher();
                                if (revealsText && (!resumed || !focused)) {
                                    // The credential sheet can return after the auth callback.
                                    // Retain only the approved operation and ciphertext until
                                    // the note has focus; never decrypt in the background.
                                    Runnable next = () -> applyAuthenticated(authenticated, approved);
                                    deferredUnlock = next;
                                    open.setEnabled(false);
                                    open.postDelayed(() -> {
                                        if (deferredUnlock == next) relock("Locked. Unlock again to view the note.");
                                    }, 5000);
                                } else {
                                    applyAuthenticated(authenticated, approved);
                                }
                            } catch (Exception e) {
                                wipePending();
                                closed("Device authorization could not be confirmed.");
                            }
                        }

                        @Override public void onAuthenticationError(int code, CharSequence ignored) {
                            if (pending != signal) return;
                            pending = null;
                            wipePending();
                            closed("Authentication canceled or unavailable. No changes saved.");
                        }
                    });
        } catch (RuntimeException e) {
            pending = null;
            wipePending();
            closed("Device authentication unavailable. No changes saved.");
        }
    }

    private void applyAuthenticated(Authenticated authenticated, Cipher approved) {
        try {
            authenticated.apply(approved);
        } catch (Exception e) {
            closed("Authentication or storage could not be confirmed. Unlock again to check what was saved.");
        } finally { wipePending(); }
    }

    private byte[] readIfPresent() throws Exception {
        try {
            return readBounded();
        } catch (FileNotFoundException e) {
            File base = file.getBaseFile();
            // Do not silently recreate if Android could not open a known record.
            if (base.exists() || new File(base.getPath() + ".bak").exists()) throw e;
            return null;
        }
    }

    private byte[] readBounded() throws Exception {
        try (FileInputStream input = file.openRead()) {
            byte[] result = new byte[PrivateNoteCodec.MAX_ENVELOPE + 1];
            int offset = 0;
            while (offset < result.length) {
                int n = input.read(result, offset, result.length - offset);
                if (n < 0) break;
                if (n == 0) throw new IOException("Could not read private note");
                offset += n;
            }
            if (offset > PrivateNoteCodec.MAX_ENVELOPE) throw new IOException("Private note exceeds size limit");
            return Arrays.copyOf(result, offset);
        }
    }

    private void writeCiphertext(byte[] ciphertext) throws Exception {
        FileOutputStream out = file.startWrite();
        try {
            out.write(ciphertext);
            out.getFD().sync();
        } catch (Exception e) {
            file.failWrite(out);
            throw e;
        }
        file.finishWrite(out);
        if (!Arrays.equals(ciphertext, readBounded())) throw new IOException("Encrypted write not confirmed");
    }

    private void showText(char[] chars) {
        try {
            if (!resumed || !focused) return;
            authorized = true;
            editor.getText().replace(0, editor.length(), CharBuffer.wrap(chars));
            editor.setVisibility(View.VISIBLE);
            save.setVisibility(View.VISIBLE);
            lock.setVisibility(View.VISIBLE);
            open.setVisibility(View.GONE);
            message.setText("Use Save and lock to keep edits. Leaving without saving discards changes.");
        } finally { Arrays.fill(chars, '\0'); }
    }

    private void closed(String text) {
        authorized = false;
        if (editor.getText() != null) editor.getText().clear();
        editor.clearFocus();
        editor.setVisibility(View.GONE);
        save.setVisibility(View.GONE);
        lock.setVisibility(View.GONE);
        open.setVisibility(View.VISIBLE);
        open.setEnabled(pending == null);
        message.setText(text);
    }

    private void wipePending() {
        if (pendingText != null) { Arrays.fill(pendingText, (byte) 0); pendingText = null; }
    }

    private void relock(String text) {
        CancellationSignal old = pending;
        pending = null;
        if (old != null) old.cancel();
        deferredUnlock = null;
        wipePending();
        closed(text);
    }

    @Override protected void onPause() {
        resumed = false;
        if (editor != null && pending == null) relock("Locked. Only saved changes were kept.");
        super.onPause();
    }

    @Override protected void onResume() {
        super.onResume();
        resumed = true;
        revealWhenForeground();
    }

    @Override public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        focused = hasFocus;
        if (editor == null) return;
        if (!focused && authorized && pending == null) {
            relock("Locked. Only saved changes were kept.");
        } else {
            revealWhenForeground();
        }
    }

    private void revealWhenForeground() {
        if (!resumed || !focused || deferredUnlock == null || isFinishing()) return;
        Runnable next = deferredUnlock;
        deferredUnlock = null;
        open.setEnabled(true);
        next.run();
    }

    @Override protected void onDestroy() {
        ui.removeCallbacksAndMessages(null);
        if (editor != null) relock("Locked.");
        super.onDestroy();
    }
}
