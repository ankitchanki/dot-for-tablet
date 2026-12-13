package android.view;

/** Minimal event fixture for running the native stylus observer on the JVM. */
public final class MotionEvent {
    public static final int ACTION_DOWN = 0, ACTION_UP = 1, ACTION_CANCEL = 3, ACTION_POINTER_DOWN = 5;
    public static final int ACTION_HOVER_MOVE = 7, ACTION_HOVER_ENTER = 9, ACTION_HOVER_EXIT = 10;
    public static final int ACTION_BUTTON_PRESS = 11, ACTION_BUTTON_RELEASE = 12;
    public static final int TOOL_TYPE_FINGER = 1, TOOL_TYPE_STYLUS = 2, TOOL_TYPE_MOUSE = 3, TOOL_TYPE_ERASER = 4;
    public static final int BUTTON_STYLUS_PRIMARY = 32, BUTTON_STYLUS_SECONDARY = 64;

    private final int action, button, state, device;
    private final long time;
    private final int index;
    private final int[] tools;
    public MotionEvent(int action, int button, int state, int device, long time, int index, int... tools) {
        this.action = action; this.button = button; this.state = state; this.device = device;
        this.time = time; this.index = index; this.tools = tools.clone();
    }
    public int getActionMasked() { return action; }
    public int getActionIndex() { return index; }
    public int getPointerCount() { return tools.length; }
    public int getToolType(int i) { return tools[i]; }
    public int getDeviceId() { return device; }
    public int getActionButton() { return button; }
    public int getButtonState() { return state; }
    public long getEventTime() { return time; }
    public float getX(int i) { return 212f + i; }
    public float getY(int i) { return 368f + i; }
}
