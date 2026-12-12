package app.dot;

import android.app.Activity;
import android.app.AlertDialog;
import android.os.Build;
import android.text.InputFilter;
import android.text.InputType;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.text.Editable;
import android.view.Gravity;
import android.view.WindowManager;
import android.view.inputmethod.InputMethodManager;
import android.widget.EditText;
import android.widget.LinearLayout;

import java.lang.ref.WeakReference;

// An ordinary local Android editor: the active keyboard owns recognition.
// Dot receives only confirmed text, never raw handwriting.
public final class TabletPenText {
    private static volatile WeakReference<Activity> owner = new WeakReference<>(null);
    private static AlertDialog dialog; // Android main thread only

    public static void attach(Activity activity) { owner = new WeakReference<>(activity); }

    public static void detach(Activity activity) {
        if (owner.get() != activity) return;
        owner.clear();
        if (dialog != null) dialog.dismiss();
    }

    public static boolean open(int token, boolean light) {
        Activity activity = owner.get();
        if (activity == null) return false;
        activity.runOnUiThread(() -> {
            if (owner.get() != activity || activity.isFinishing() || activity.isDestroyed() || dialog != null) {
                complete(token, null);
                return;
            }
            try {
                show(activity, token, light);
            } catch (RuntimeException | LinkageError failure) {
                if (dialog != null) dialog.dismiss();
                dialog = null;
                complete(token, null);
            }
        });
        return true;
    }

    private static void show(Activity activity, int token, boolean light) {
        InputMethodManager ime = activity.getSystemService(InputMethodManager.class);
        boolean handwriting = Build.VERSION.SDK_INT >= 34 && ime != null && Handwriting.available(ime);
        AlertDialog.Builder builder = new AlertDialog.Builder(activity,
                light ? android.R.style.Theme_Material_Light_Dialog_Alert : android.R.style.Theme_Material_Dialog_Alert);
        LinearLayout content = new LinearLayout(builder.getContext());
        int pad = Math.round(24 * activity.getResources().getDisplayMetrics().density);
        content.setPadding(pad, 0, pad, 0);
        EditText edit = new EditText(builder.getContext());
        edit.setSingleLine(false);
        edit.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE
                | InputType.TYPE_TEXT_FLAG_CAP_SENTENCES);
        edit.setHint("Write or type here");
        edit.setMinLines(3);
        edit.setMaxLines(5);
        edit.setGravity(Gravity.TOP | Gravity.START);
        edit.setFilters(new InputFilter[]{new InputFilter.LengthFilter(8192)});
        if (handwriting) Handwriting.enable(edit);
        content.addView(edit, new LinearLayout.LayoutParams(-1, -2));
        String[] result = {null};
        AlertDialog opened = builder.setTitle("Pen to Text")
                .setMessage(handwriting
                        ? "Write with your stylus inside the box, or tap to type. Review the text before inserting."
                        : "Direct handwriting needs Android 14+ and a compatible keyboard. You can still type or paste here.")
                .setView(content).setNegativeButton("Cancel", null)
                .setPositiveButton("Insert", null).create();
        opened.setCanceledOnTouchOutside(false);
        opened.setOnDismissListener(unused -> {
            if (dialog == opened) dialog = null;
            complete(token, result[0]);
        });
        dialog = opened;
        opened.show();
        if (opened.getWindow() != null) {
            opened.getWindow().setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_HIDDEN
                    | WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE);
        }
        opened.getButton(AlertDialog.BUTTON_POSITIVE).setEnabled(false);
        edit.addTextChangedListener(new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s, int start, int count, int after) {}
            @Override public void onTextChanged(CharSequence s, int start, int before, int count) {
                opened.getButton(AlertDialog.BUTTON_POSITIVE).setEnabled(TextUtils.getTrimmedLength(s) > 0);
            }
            @Override public void afterTextChanged(Editable s) {}
        });
        opened.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(unused -> {
            if (TextUtils.getTrimmedLength(edit.getText()) == 0) return;
            result[0] = edit.getText().toString();
            opened.dismiss();
        });
        edit.requestFocus();
    }

    // Isolate API 34 references from the editor's Android 9–13 typing fallback.
    private static final class Handwriting {
        static boolean available(InputMethodManager imm) { return imm.isStylusHandwritingAvailable(); }
        static void enable(EditText view) { view.setAutoHandwritingEnabled(true); }
    }

    private static native void complete(int token, String text);
    private TabletPenText() {}
}
