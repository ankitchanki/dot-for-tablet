package app.dot;

import android.view.InputDevice;

public final class TabletInputDevicesTest {
    private static void check(String name, int expected, boolean virtual, int sources, int type) {
        int actual = TabletInputDevices.capabilities(virtual, sources, type);
        if (actual != expected) throw new AssertionError(name + ": expected " + expected + ", got " + actual);
    }

    public static void main(String[] args) {
        int none = InputDevice.KEYBOARD_TYPE_NONE;
        int alpha = InputDevice.KEYBOARD_TYPE_ALPHABETIC;
        int nonAlpha = InputDevice.KEYBOARD_TYPE_NON_ALPHABETIC;
        int keys = InputDevice.SOURCE_KEYBOARD;
        int mouse = InputDevice.SOURCE_MOUSE;
        int stylus = InputDevice.SOURCE_STYLUS;
        int keyboard = TabletInputDevices.KEYBOARD;
        int pointer = TabletInputDevices.MOUSE;
        check("touch only", 0, false, InputDevice.SOURCE_TOUCHSCREEN, none);
        check("virtual keyboard", 0, true, keys, alpha);
        check("virtual pointer", 0, true, mouse, none);
        check("media keys", 0, false, keys, nonAlpha);
        check("alphabetic keyboard", keyboard, false, keys, alpha);
        check("mouse", pointer, false, mouse, none);
        check("trackpad", pointer, false, InputDevice.SOURCE_TOUCHPAD, none);
        check("relative mouse", pointer, false, InputDevice.SOURCE_MOUSE_RELATIVE, none);
        check("combo", keyboard | pointer, false, keys | mouse, alpha);
        check("S Pen", 0, false, stylus, none);
        check("stylus with mouse compatibility source", 0, false, stylus | mouse, none);
        check("Bluetooth stylus", 0, false, InputDevice.SOURCE_BLUETOOTH_STYLUS | keys, nonAlpha);
        System.out.println("12 input-source classification checks passed");
    }
}
