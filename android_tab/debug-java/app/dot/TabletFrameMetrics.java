package app.dot;

import android.app.Activity;
import android.content.Context;
import android.content.ContextWrapper;
import android.hardware.display.DisplayManager;
import android.os.Build;
import android.os.Handler;
import android.os.HandlerThread;
import android.view.Display;
import android.view.FrameMetrics;
import android.view.View;
import android.view.Window;
import java.lang.ref.WeakReference;

/** Local-only preview measurements; never retain an Activity outside a recording. */
public final class TabletFrameMetrics {
    private static WeakReference<View> view = new WeakReference<>(null);
    private static Session current;

    private TabletFrameMetrics() {}

    public static synchronized void attach(View v) {
        view = new WeakReference<>(v);
        // Arm-next-launch can begin before Gio emits the AndroidViewEvent.
        if (current != null) current.connect(v);
    }

    public static synchronized void start() {
        if (current != null) return;
        current = new Session();
        current.connect(view.get());
    }

    public static synchronized void phase(int p) {
        if (current == null || p < 0 || p >= 4) return;
        current.changePhase(p);
    }

    public static synchronized String stop() {
        Session s = current;
        if (s == null) return "";
        current = null;
        s.detach();
        StringBuilder b = new StringBuilder();
        for (long[] row : s.rows) {
            for (int i = 0; i < row.length; ++i) {
                if (i > 0) b.append('\t');
                b.append(row[i]);
            }
            b.append('\n');
        }
        return b.toString();
    }

    private static Activity activity(Context ctx) {
        while (ctx instanceof ContextWrapper) {
            if (ctx instanceof Activity) return (Activity)ctx;
            Context next = ((ContextWrapper)ctx).getBaseContext();
            if (next == ctx) break;
            ctx = next;
        }
        return null;
    }

    private static final class Session implements Window.OnFrameMetricsAvailableListener, DisplayManager.DisplayListener {
        private final long[][] rows = new long[4][7];
        private final long[] changeAt = new long[128];
        private final int[] phaseAt = new int[128];
        private int n = 1, phase;
        private final long start = System.nanoTime();
        private Activity host;
        private Window window;
        private View surface;
        private DisplayManager displayManager;
        private HandlerThread thread;
        private boolean installed;

        Session() { changeAt[0] = start; }

        void connect(View v) {
            if (v == null || host != null) return;
            Activity a = activity(v.getContext());
            if (a == null) return;
            host = a;
            surface = v;
            window = a.getWindow();
            displayManager = v.getContext().getSystemService(DisplayManager.class);
            // Post even from the main thread: start/stop can happen in
            // different callers. Installation checks session identity.
            new Handler(a.getMainLooper()).post(this::install);
        }

        private void install() {
            synchronized (TabletFrameMetrics.class) {
                if (current != this) return;
                thread = new HandlerThread("DotPreviewFrameMetrics");
                thread.start();
                Handler callbacks = new Handler(thread.getLooper());
                try {
                    window.addOnFrameMetricsAvailableListener(this, callbacks);
                    installed = true;
                } catch (RuntimeException ignored) {
                    // A detached/hardware-ineligible window can have no callbacks.
                }
                if (displayManager != null) {
                    try { displayManager.registerDisplayListener(this, callbacks); }
                    catch (RuntimeException ignored) {}
                }
                measureMode(phase);
            }
        }

        void detach() {
            if (thread == null) return;
            if (displayManager != null) {
                try { displayManager.unregisterDisplayListener(this); }
                catch (RuntimeException ignored) {}
            }
            if (installed) {
                new Handler(host.getMainLooper()).post(() -> {
                    try { window.removeOnFrameMetricsAvailableListener(this); }
                    catch (RuntimeException ignored) {}
                });
            }
            thread.quitSafely();
        }

        void changePhase(int p) {
            if (p == phase) return;
            int i = n++ % changeAt.length;
            changeAt[i] = System.nanoTime();
            phaseAt[i] = p;
            phase = p;
            measureMode(p);
        }

        int phaseFor(long intendedVsync) {
            int min = Math.max(0, n - changeAt.length);
            for (int i = n - 1; i >= min; --i) {
                int index = i % changeAt.length;
                if (intendedVsync >= changeAt[index]) return phaseAt[index];
            }
            return 0;
        }

        private void measureMode(int bucket) {
            if (surface == null) return;
            Display display = surface.getDisplay();
            if (display == null && displayManager != null) {
                display = displayManager.getDisplay(Display.DEFAULT_DISPLAY);
            }
            int rate = display == null ? 0 : Math.round(1000f * display.getMode().getRefreshRate());
            if (rate < 1000 || rate > 500000) return;
            long[] row = rows[bucket];
            if (row[5] == 0 || rate < row[5]) row[5] = rate;
            row[6] = Math.max(row[6], rate);
        }

        @Override public void onDisplayAdded(int id) {}
        @Override public void onDisplayRemoved(int id) {}
        @Override public void onDisplayChanged(int id) {
            synchronized (TabletFrameMetrics.class) {
                if (current == this) measureMode(phase);
            }
        }

        @Override public void onFrameMetricsAvailable(Window ignored, FrameMetrics m, int dropped) {
            synchronized (TabletFrameMetrics.class) {
                if (current != this) return;
                long vsync = m.getMetric(FrameMetrics.INTENDED_VSYNC_TIMESTAMP);
                if (vsync > 0 && vsync < start) return;
                // Callback drop counts aren't attributable to a single phase.
                rows[0][4] += Math.max(0, dropped);
                long total = m.getMetric(FrameMetrics.TOTAL_DURATION);
                if (total <= 0) return;
                long[] row = rows[phaseFor(vsync)];
                ++row[0];
                row[3] = Math.max(row[3], total / 1000);
                if (Build.VERSION.SDK_INT >= 31) {
                    long deadline = m.getMetric(FrameMetrics.DEADLINE);
                    if (deadline > 0) {
                        ++row[1];
                        if (total > deadline) ++row[2];
                    }
                }
            }
        }
    }
}
