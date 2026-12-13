package app.dot;

import android.app.ActivityManager;
import android.app.ApplicationExitInfo;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.hardware.display.DisplayManager;
import android.os.BatteryManager;
import android.os.Debug;
import android.os.Process;
import android.os.SystemClock;
import android.os.Build;
import android.view.Display;
import android.view.View;

// Preview-only coarse device facts. No serial, account or Android ID.
public final class TabletDiagnostics {
    private TabletDiagnostics() {}

    public static String metadata(View view) {
        TabletFrameMetrics.attach(view);
        Display display = view.getDisplay();
        if (display == null) {
            // The native ViewEvent can arrive before the SurfaceView attaches.
            DisplayManager manager = view.getContext().getSystemService(DisplayManager.class);
            if (manager != null) display = manager.getDisplay(Display.DEFAULT_DISPLAY);
        }
        float refreshHz = display == null ? 0 : display.getRefreshRate();
        return String.valueOf(Build.MODEL) + "\t" + Build.VERSION.SDK_INT + "\t" + refreshHz;
    }

    // On demand only (Export); never reads a crash trace, description or PID.
    public static String previousExit(Context context) {
        if (Build.VERSION.SDK_INT < 30) return "";
        try {
            ActivityManager manager = context.getSystemService(ActivityManager.class);
            if (manager == null) return "";
            for (ApplicationExitInfo info : manager.getHistoricalProcessExitReasons(context.getPackageName(), 0, 4)) {
                if (!context.getPackageName().equals(info.getProcessName())) continue;
                long age = System.currentTimeMillis() - info.getTimestamp();
                if (age < 0 || age > 30 * 60 * 1000) return "";
                switch (info.getReason()) {
                    case ApplicationExitInfo.REASON_ANR: return "not_responding";
                    case ApplicationExitInfo.REASON_CRASH: return "java_crash";
                    case ApplicationExitInfo.REASON_CRASH_NATIVE: return "native_crash";
                    case ApplicationExitInfo.REASON_LOW_MEMORY: return "low_memory";
                    case ApplicationExitInfo.REASON_USER_REQUESTED: return "user_requested";
                    case ApplicationExitInfo.REASON_SIGNALED: return "signal";
                    default: return "other";
                }
            }
        } catch (RuntimeException unavailable) {
            // The OS may keep no history, particularly on managed devices.
        }
        return "";
    }

    private static boolean visible;
    private static boolean known;
    private static long sinceWall, sinceCPU, hiddenWall, hiddenCPU, visibilityChanges;

    // The app is visible between Activity.onStart/onStop, including
    // multi-window visibility. Inactive focus is not background.
    public static synchronized void lifecycle(boolean next) {
        long wall = SystemClock.elapsedRealtime();
        long cpu = Process.getElapsedCpuTime();
        if (known && visible == next) return;
        if (known && !visible) {
            hiddenWall += Math.max(0, wall - sinceWall);
            hiddenCPU += Math.max(0, cpu - sinceCPU);
        }
        if (known) visibilityChanges++;
        visible = next;
        known = true;
        sinceWall = wall;
        sinceCPU = cpu;
    }

    // Called only by a user-started diagnostics session. No receiver is
    // retained, background service started, or wakelock acquired.
    public static String resources(Context context) {
        long cpu, bgWall, bgCPU, changes, state;
        synchronized (TabletDiagnostics.class) {
            cpu = Process.getElapsedCpuTime();
            state = known ? (visible ? 1 : 0) : -1;
            bgWall = known ? hiddenWall + (visible ? 0 : Math.max(0, SystemClock.elapsedRealtime() - sinceWall)) : -1;
            bgCPU = known ? hiddenCPU + (visible ? 0 : Math.max(0, cpu - sinceCPU)) : -1;
            changes = known ? visibilityChanges : -1;
        }
        // Reading /proc/smaps can be costly. Never do it while invisible.
        long pss = state == 1 ? Debug.getPss() : -1;
        if (pss == 0) pss = -1;
        int pct = -1, plugged = -1;
        long charge = -1;
        try {
            Intent battery = context.registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (battery != null) {
                int level = battery.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                int scale = battery.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
                if (level >= 0 && scale > 0 && level <= scale) pct = (int) (100L * level / scale);
                int plug = battery.getIntExtra(BatteryManager.EXTRA_PLUGGED, -1);
                plugged = plug < 0 ? -1 : (plug > 0 ? 1 : 0);
            }
            BatteryManager manager = context.getSystemService(BatteryManager.class);
            if (manager != null) {
                long raw = manager.getLongProperty(BatteryManager.BATTERY_PROPERTY_CHARGE_COUNTER);
                if (raw > 0) charge = raw;
            }
        } catch (RuntimeException unavailable) {
            // Unsupported battery sensors are unknown, not zero drain.
        }
        return state + "\t" + pss + "\t" + cpu + "\t" + bgWall + "\t" + bgCPU + "\t"
                + changes + "\t" + pct + "\t" + plugged + "\t" + charge;
    }
}
