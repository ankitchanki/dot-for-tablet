package app.dot;

import android.os.Build;
import android.view.View;
import android.window.BackEvent;
import android.window.OnBackAnimationCallback;
import android.window.OnBackInvokedDispatcher;

// Go binds a callback only while it owns a valid Back destination. Android
// previews the launcher or previous task when no callback is registered.
public final class TabletBack {
    private static native void change(int token, float progress, boolean commit);

    public static void bind(View view, int token) {
        if (Build.VERSION.SDK_INT >= 34) {
            view.post(() -> Api34.bind(view, token));
        }
    }

    // Keep API 34 symbols out of class verification on older tablets.
    private static final class Api34 implements OnBackAnimationCallback, View.OnAttachStateChangeListener {
        private static Api34 active;
        private final OnBackInvokedDispatcher dispatcher;
        private final View view;
        private final int token;

        private Api34(View v, OnBackInvokedDispatcher d, int id) {
            dispatcher = d;
            view = v;
            token = id;
        }

        static void bind(View view, int token) {
            if (!view.isAttachedToWindow()) return;
            if (active != null) active.remove();
            OnBackInvokedDispatcher d = view.findOnBackInvokedDispatcher();
            if (token == 0 || d == null) return;
            active = new Api34(view, d, token);
            view.addOnAttachStateChangeListener(active);
            d.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, active);
        }

        private void remove() {
            dispatcher.unregisterOnBackInvokedCallback(this);
            view.removeOnAttachStateChangeListener(this);
            if (active == this) active = null;
        }

        @Override public void onViewDetachedFromWindow(View v) { remove(); }
        @Override public void onViewAttachedToWindow(View v) {}
        @Override public void onBackStarted(BackEvent e) { onBackProgressed(e); }
        @Override public void onBackProgressed(BackEvent e) {
            change(token, e.getSwipeEdge() == BackEvent.EDGE_RIGHT ? -e.getProgress() : e.getProgress(), false);
        }
        @Override public void onBackCancelled() { change(token, 0, false); }
        @Override public void onBackInvoked() { change(token, 0, true); }
    }
}
