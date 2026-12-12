package app.dot;

import android.os.Build;
import android.view.MotionEvent;
import android.view.MotionPredictor;
import android.view.View;
import java.util.WeakHashMap;

// Experimental, opt-in preview. Does not send synthetic events to Gio.
public final class TabletMotionPrediction {
    private static final WeakHashMap<View, Session> sessions = new WeakHashMap<>();
    private static volatile boolean enabled;
    private static volatile int generation;
    public static boolean setEnabled(boolean requested) {
        boolean available = Build.VERSION.SDK_INT >= 34;
        boolean next = requested && available;
        if (next != enabled) {
            generation++;
            enabled = next;
            if (!next) latest(-1, 0, 0f, 0f);
        }
        return available;
    }

    private static final long LOOKAHEAD_NS = 8_000_000L;

    // Call on Android's view thread before dispatching the real event to Gio.
    public static void record(View view, MotionEvent event) {
        if (!enabled || Build.VERSION.SDK_INT < 34) return;
        Session s = sessions.get(view);
        if (s != null && s.generation != generation) {
            sessions.remove(view);
            s = null;
        }
        int action = event.getActionMasked();
        try {
            if (action == MotionEvent.ACTION_DOWN) {
                if (s != null) {
                    sessions.remove(view);
                    latest(-1, 0, 0f, 0f);
                }
                if (!ordinaryStylus(event)) return;
                s = new Session(view, event);
                if (!s.predictor.isPredictionAvailable(event.getDeviceId(), event.getSource())) return;
                s.predictor.record(event);
                sessions.put(view, s);
                return;
            }
            if (s == null) return;
            if (action != MotionEvent.ACTION_MOVE || !ordinaryStylus(event)
                    || event.getPointerId(0) != s.pointer || event.getDeviceId() != s.device) {
                sessions.remove(view);
                latest(-1, 0, 0f, 0f);
                return;
            }
            s.predictor.record(event);
            MotionEvent p = s.predictor.predict(event.getEventTime() * 1_000_000L + LOOKAHEAD_NS);
            if (p == null) {
                latest(-1, 0, 0f, 0f);
                return;
            }
            try {
                int i = p.findPointerIndex(s.pointer);
                if (i < 0 || p.getEventTime() <= event.getEventTime()
                        || p.getEventTime() > event.getEventTime() + LOOKAHEAD_NS / 1_000_000L) {
                    latest(-1, 0, 0f, 0f);
                    return;
                }
                // For an 8 ms overlay only its latest endpoint is used here.
                latest(s.pointer, event.getEventTime(),
                        p.getX(i) - event.getX(), p.getY(i) - event.getY());
            } finally {
                p.recycle();
            }
        } catch (RuntimeException | LinkageError unavailable) {
            sessions.remove(view);
            latest(-1, 0, 0f, 0f);
        }
    }

    private static boolean ordinaryStylus(MotionEvent e) {
        return e.getPointerCount() == 1 && e.getToolType(0) == MotionEvent.TOOL_TYPE_STYLUS
                && (e.getButtonState() & (MotionEvent.BUTTON_STYLUS_PRIMARY | MotionEvent.BUTTON_STYLUS_SECONDARY)) == 0;
    }

    private static final class Session {
        final MotionPredictor predictor;
        final int device, pointer, generation;
        Session(View view, MotionEvent start) {
            predictor = new MotionPredictor(view.getContext());
            generation = TabletMotionPrediction.generation;
            device = start.getDeviceId();
            pointer = start.getPointerId(0);
        }
    }

    private static native void latest(int pointer, long realEventMillis, float dx, float dy);
    private TabletMotionPrediction() {}
}
