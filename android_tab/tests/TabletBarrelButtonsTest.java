package app.dot;

import android.view.MotionEvent;
import java.util.ArrayList;
import java.util.List;
import static android.view.MotionEvent.*;

final class TabletBarrelButtonsTest {
    private static final int primary = BUTTON_STYLUS_PRIMARY, secondary = BUTTON_STYLUS_SECONDARY;
    private final List<String> output = new ArrayList<>();
    private final TabletBarrelButtons observer = new TabletBarrelButtons(
            (kind, button, device, time, x, y) -> output.add(kind + ":" + button + ":" + device + ":" + time + ":" + x));
    private void expect(String... want) {
        if (!output.equals(List.of(want))) throw new AssertionError("got " + output + ", want " + List.of(want));
        output.clear();
    }
    private void stylus(int action, int button, int state, long now) {
        observer.generic(new MotionEvent(action, button, state, 9, now, 0, TOOL_TYPE_STYLUS));
    }
    private void contact(int action, int kind, long now) {
        observer.contact(new MotionEvent(action, 0, 0, 9, now, 0, kind));
    }
    private static String edge(int kind, int button, long when) {
        return kind + ":" + button + ":9:" + when + ":212.0";
    }
    private void verifiesSnapshotsWithoutExplicitEvents() {
        stylus(ACTION_HOVER_ENTER, 0, 0, 100);
        stylus(ACTION_HOVER_MOVE, 0, 0, 110);
        expect();
        stylus(ACTION_HOVER_MOVE, 0, primary, 120);
        stylus(ACTION_HOVER_MOVE, 0, primary, 125);
        stylus(ACTION_HOVER_MOVE, 0, 0, 158);
        stylus(ACTION_HOVER_MOVE, 0, primary, 250);
        stylus(ACTION_HOVER_MOVE, 0, 0, 283);
        expect(edge(1, primary, 120), edge(2, primary, 158), edge(1, primary, 250), edge(2, primary, 283));
    }
    private void verifiesExplicitEventsWithoutHoverAndDedupesMixedReporting() {
        stylus(ACTION_BUTTON_PRESS, secondary, 0, 200);
        stylus(ACTION_BUTTON_PRESS, secondary, secondary, 201);
        stylus(ACTION_HOVER_MOVE, 0, secondary, 202);
        stylus(ACTION_HOVER_MOVE, 0, 0, 254);
        stylus(ACTION_BUTTON_RELEASE, secondary, 0, 255);
        stylus(ACTION_BUTTON_PRESS, secondary, secondary, 302);
        stylus(ACTION_HOVER_MOVE, 0, 0, 302); // stale opposite snapshot at identical time
        stylus(ACTION_HOVER_MOVE, 0, secondary, 303);
        stylus(ACTION_BUTTON_RELEASE, secondary, 0, 339);
        stylus(ACTION_HOVER_MOVE, 0, secondary, 338); // out of order
        stylus(ACTION_HOVER_MOVE, 0, secondary, 339); // stale opposite snapshot at identical time
        stylus(ACTION_HOVER_MOVE, 0, 0, 340);
        expect(edge(1, secondary, 200), edge(2, secondary, 254), edge(1, secondary, 302), edge(2, secondary, 339));
    }
    private void verifiesNoTipMouseEraserOrPreheldActivation() {
        stylus(ACTION_HOVER_ENTER, 0, primary, 100);
        stylus(ACTION_HOVER_MOVE, 0, 0, 130); // button entered the viewport already held
        expect();
        for (int tool : new int[]{TOOL_TYPE_FINGER, TOOL_TYPE_MOUSE, TOOL_TYPE_ERASER}) {
            observer.generic(new MotionEvent(ACTION_BUTTON_PRESS, primary, primary, 9, 145, 0, tool));
            observer.generic(new MotionEvent(ACTION_BUTTON_RELEASE, primary, 0, 9, 153, 0, tool));
        }
        contact(ACTION_DOWN, TOOL_TYPE_STYLUS, 160);
        expect("0:0:9:0:0.0");
        stylus(ACTION_BUTTON_PRESS, primary, primary, 165);
        stylus(ACTION_HOVER_MOVE, 0, 0, 170);
        stylus(ACTION_BUTTON_RELEASE, primary, 0, 173);
        contact(ACTION_UP, TOOL_TYPE_STYLUS, 175);
        stylus(ACTION_HOVER_MOVE, 0, 0, 180);
        expect();
        stylus(ACTION_BUTTON_PRESS, MotionEvent.TOOL_TYPE_MOUSE, 0, 181); // not a stylus button mask
        expect();
    }
    private void verifiesCancellationAndDeviceIsolation() {
        stylus(ACTION_BUTTON_PRESS, primary, primary, 100);
        stylus(ACTION_HOVER_EXIT, 0, 0, 124);
        stylus(ACTION_BUTTON_RELEASE, primary, 0, 129);
        observer.generic(new MotionEvent(ACTION_BUTTON_PRESS, secondary, secondary, 10, 140, 1,
                TOOL_TYPE_STYLUS, TOOL_TYPE_FINGER));
        observer.cancel();
        expect(edge(1, primary, 100), "0:0:9:0:0.0", "0:0:9:0:0.0", "1:64:10:140:212.0", "0:0:10:0:0.0");
    }
    public static void main(String[] args) {
        new TabletBarrelButtonsTest().verifiesSnapshotsWithoutExplicitEvents();
        new TabletBarrelButtonsTest().verifiesExplicitEventsWithoutHoverAndDedupesMixedReporting();
        new TabletBarrelButtonsTest().verifiesNoTipMouseEraserOrPreheldActivation();
        new TabletBarrelButtonsTest().verifiesCancellationAndDeviceIsolation();
    }
}
