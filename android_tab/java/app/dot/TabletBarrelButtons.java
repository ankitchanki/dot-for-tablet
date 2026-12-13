package app.dot;

import android.view.MotionEvent;

/** Observes native stylus button transitions without consuming Android input.
 *  Only hover/explicit side-button events count; touching the page cancels them. */
public final class TabletBarrelButtons {
    private static final int mask = MotionEvent.BUTTON_STYLUS_PRIMARY | MotionEvent.BUTTON_STYLUS_SECONDARY;
    private static final int[] buttons = {MotionEvent.BUTTON_STYLUS_PRIMARY, MotionEvent.BUTTON_STYLUS_SECONDARY};

    interface Sink {
        void send(int kind, int button, int device, long time, float x, float y);
    }

    private final Sink sink;
    private boolean known, contact, haveAnchor;
    private float anchorX, anchorY;
    private int device, state, reported;
    private long lastTime;
    private final long[] explicitAt = {-1, -1};

    private static native void sample(int kind, int button, int device, long time, float x, float y);

    public TabletBarrelButtons() { this(TabletBarrelButtons::sample); }
    TabletBarrelButtons(Sink sink) { this.sink = sink; }

    public void generic(MotionEvent event) {
        final int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_CANCEL) {
            cancel();
            return;
        }
        if (contact || !(action == MotionEvent.ACTION_HOVER_ENTER || action == MotionEvent.ACTION_HOVER_MOVE
                || action == MotionEvent.ACTION_HOVER_EXIT || action == MotionEvent.ACTION_BUTTON_PRESS
                || action == MotionEvent.ACTION_BUTTON_RELEASE)) return;
        // Hover/button events may use a different pointer ID at the same
        // physical cursor. Match the input device and a real stylus tool.
        int i = event.getActionIndex();
        if (i < 0 || i >= event.getPointerCount() || event.getToolType(i) != MotionEvent.TOOL_TYPE_STYLUS) {
            i = -1;
            for (int j = 0; j < event.getPointerCount(); j++) {
                if (event.getToolType(j) == MotionEvent.TOOL_TYPE_STYLUS) { i = j; break; }
            }
        }
        if (i < 0) return;
        final int nextDevice = event.getDeviceId();
        if (action == MotionEvent.ACTION_HOVER_EXIT) {
            if (known && device == nextDevice) cancel();
            return;
        }

        final int snapshot = event.getButtonState() & mask;
        final long now = event.getEventTime();
        final boolean explicit = action == MotionEvent.ACTION_BUTTON_PRESS || action == MotionEvent.ACTION_BUTTON_RELEASE;
        final int actionButton = explicit ? event.getActionButton() : 0;
        if (explicit && actionButton != buttons[0] && actionButton != buttons[1]) return;
        if (!known || nextDevice != device) {
            cancel();
            known = true;
            device = nextDevice;
            // Seeing an already held button as the pen enters is not a press.
            if (!explicit) {
                lastTime = now;
                state = snapshot;
                remember(event.getX(i), event.getY(i));
                return;
            }
        }
        if (now < lastTime) return; // delayed duplicate from the framework
        lastTime = now;

        final float x = event.getX(i), y = event.getY(i);
        if (explicit) {
            explicitAt[actionButton == buttons[0] ? 0 : 1] = now;
            final boolean down = action == MotionEvent.ACTION_BUTTON_PRESS;
            if (down) state |= actionButton;
            else state &= ~actionButton;
            boolean fallback = haveAnchor && (!Float.isFinite(x) || !Float.isFinite(y) || x == 0f && y == 0f);
            transition(actionButton, down, now, fallback ? anchorX : x, fallback ? anchorY : y);
            return;
        }

        remember(x, y);
        for (int j = 0; j < buttons.length; j++) {
            final int b = buttons[j];
            // Prefer the explicit edge over a conflicting snapshot with the
            // same Android event time. The usual same-state echoes are no-ops.
            if (now == explicitAt[j] || (snapshot & b) == (state & b)) continue;
            final boolean down = (snapshot & b) != 0;
            state ^= b;
            transition(b, down, now, x, y);
        }
    }

    private void remember(float x, float y) {
        if (!Float.isFinite(x) || !Float.isFinite(y)) return;
        anchorX = x;
        anchorY = y;
        haveAnchor = true;
    }

    private void transition(int button, boolean down, long now, float x, float y) {
        if (down == ((reported & button) != 0)) return;
        reported ^= button;
        sink.send(down ? 1 : 2, button, device, now, x, y);
    }

    public void contact(MotionEvent event) {
        final int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN || action == MotionEvent.ACTION_POINTER_DOWN) {
            cancel();
            contact = true;
        } else if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) {
            cancel();
        }
    }

    public void cancel() {
        if (known) sink.send(0, 0, device, 0, 0, 0);
        known = contact = haveAnchor = false;
        state = reported = 0;
        lastTime = 0;
        explicitAt[0] = explicitAt[1] = -1;
    }
}
