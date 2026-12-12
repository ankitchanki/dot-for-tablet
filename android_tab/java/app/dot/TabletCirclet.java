package app.dot;

import android.content.Context;
import android.content.Intent;

// A normal launch of the user-installed companion app, not a system API
// invocation. Dot passes no screenshot, clipboard, document or extras.
public final class TabletCirclet {
    private static final String CIRCLET = "io.github.ankitchanki.circlet";

    public static boolean launch(Context context) {
        if (context == null) return false;
        try {
            Intent intent = context.getPackageManager().getLaunchIntentForPackage(CIRCLET);
            if (intent == null || intent.getComponent() == null ||
                !CIRCLET.equals(intent.getComponent().getPackageName())) return false;
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            context.startActivity(intent);
            return true;
        } catch (RuntimeException failure) {
            return false;
        }
    }

    private TabletCirclet() {}
}
