package app.dot;

import android.content.Context;
import android.hardware.input.InputManager;
import android.os.Handler;
import android.os.Looper;
import android.view.InputDevice;

/** Observes actual input devices, not Bluetooth pairing or soft keyboard state. */
public final class TabletInputDevices implements InputManager.InputDeviceListener {
    // Keep these bits in sync with internal/ui/tablet_input_presence.go.
    static final int KEYBOARD = 1;
    static final int MOUSE = 2;

    private InputManager manager;
    private int lastMask = -1;

    public void start(Context context) {
        if (manager == null) {
            manager = (InputManager) context.getSystemService(Context.INPUT_SERVICE);
            if (manager != null) {
                manager.registerInputDeviceListener(this, new Handler(Looper.getMainLooper()));
            }
        }
        lastMask = -1;
        refresh();
    }

    public void stop() {
        if (manager != null) {
            manager.unregisterInputDeviceListener(this);
            manager = null;
        }
    }

    @Override public void onInputDeviceAdded(int id) { refreshIfStarted(); }
    @Override public void onInputDeviceRemoved(int id) { refreshIfStarted(); }
    @Override public void onInputDeviceChanged(int id) { refreshIfStarted(); }

    private void refreshIfStarted() {
        if (manager != null) refresh();
    }

    private void refresh() {
        int mask = 0;
        if (manager != null) {
            for (int id : manager.getInputDeviceIds()) {
                InputDevice device = manager.getInputDevice(id);
                // A device may disappear before the next listener notification.
                if (device == null) continue;
                mask |= capabilities(device.isVirtual(), device.getSources(), device.getKeyboardType());
                if (mask == (KEYBOARD | MOUSE)) break;
            }
        }
        if (mask != lastMask) {
            lastMask = mask;
            updateNative(mask);
        }
    }

    static int capabilities(boolean virtual, int sources, int keyboardType) {
        if (virtual) return 0;

        int mask = 0;
        if (supports(sources, InputDevice.SOURCE_KEYBOARD)
                && keyboardType == InputDevice.KEYBOARD_TYPE_ALPHABETIC) {
            mask |= KEYBOARD;
        }
        boolean stylus = supports(sources, InputDevice.SOURCE_STYLUS)
                || supports(sources, InputDevice.SOURCE_BLUETOOTH_STYLUS);
        if (!stylus && (supports(sources, InputDevice.SOURCE_MOUSE)
                || supports(sources, InputDevice.SOURCE_MOUSE_RELATIVE)
                || supports(sources, InputDevice.SOURCE_TOUCHPAD))) {
            mask |= MOUSE;
        }
        return mask;
    }

    private static boolean supports(int sources, int source) {
        return (sources & source) == source;
    }

    private static native void updateNative(int mask);
}
