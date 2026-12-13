package app.dot;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.ImageButton;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.lang.ref.WeakReference;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;

// Local, read-only document surface. The imported page cannot navigate away,
// contact a server, read other files, execute script or reach an app API.
public final class TabletHTML {
    private static final int LIMIT = 8 << 20;
    private static final String DOCUMENT = "https://dot-notes.invalid/preview";
    private static final String POLICY = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; "
            + "base-uri 'none'; form-action 'none'; frame-src 'none'; object-src 'none'";
    // Important styles in the first CSS layer outrank ordinary document rules.
    // This is a motion/performance preference, not a security boundary.
    private static final String REDUCE_MOTION =
            "<style>@layer dot-reader-no-motion{*,*::before,*::after{animation:none!important;"
            + "transition:none!important;scroll-behavior:auto!important}}</style>";
    private static volatile WeakReference<Activity> owner = new WeakReference<>(null);
    private static final AtomicInteger generation = new AtomicInteger();
    private static final ThreadPoolExecutor worker = new ThreadPoolExecutor(
            0, 1, 10, TimeUnit.SECONDS, new ArrayBlockingQueue<>(1),
            new ThreadPoolExecutor.DiscardOldestPolicy());
    // Android main looper only. Never keep a WebView allocated while closed.
    private static final ThreadPoolExecutor renamer = new ThreadPoolExecutor(
            0, 1, 10, TimeUnit.SECONDS, new ArrayBlockingQueue<>(1));
    private static native String renameLocal(String path, String newTitle);

    private static Dialog dialog;
    private static WebView viewer;
    private static ReaderScroll autoScroll;

    public static void attach(Activity activity) {
        owner = new WeakReference<>(activity);
    }

    public static void detach(Activity activity) {
        if (owner.get() == activity) {
            generation.incrementAndGet();
            close();
            owner.clear();
        }
    }

    public static void pause(Activity activity, boolean paused) {
        if (owner.get() == activity && viewer != null) {
            if (paused) {
                if (autoScroll != null) autoScroll.stop();
                viewer.onPause();
            }
            else viewer.onResume();
        }
    }

    // Called through JNI; keep WebView creation and window commands on
    // the Android UI thread and do not read the HTML on that thread.
    public static boolean open(String path, boolean light) {
        Activity activity = owner.get();
        if (activity == null || path == null || path.length() > 4096) return false;
        int token = generation.incrementAndGet();
        worker.execute(() -> {
            if (token != generation.get()) return;
            try {
                File appDir = new File(activity.getApplicationInfo().dataDir).getCanonicalFile();
                File source = new File(path).getCanonicalFile();
                long size = source.length();
                if (!source.getPath().startsWith(appDir.getPath() + File.separator)
                        || !source.isFile() || size <= 0 || size > LIMIT) {
                    throw new IOException("Invalid local document");
                }
                byte[] data = new byte[(int) size];
                try (FileInputStream in = new FileInputStream(source)) {
                    for (int n = 0; n < data.length;) {
                        int len = in.read(data, n, data.length - n);
                        if (len < 0) throw new IOException("Local document changed");
                        n += len;
                    }
                    if (in.read() != -1) throw new IOException("Local document changed");
                }
                // Setting a CSP here also protects a local .html added by
                // notebook-restore utilities, outside the import sanitizer.
                String html = "<!doctype html><meta http-equiv=\"Content-Security-Policy\" content=\""
                        + POLICY + "\">" + REDUCE_MOTION + new String(data, StandardCharsets.UTF_8);
                new Handler(Looper.getMainLooper()).post(() -> {
                    if (token != generation.get() || owner.get() != activity ||
                            activity.isFinishing() || activity.isDestroyed()) return;
                    try {
                        show(activity, source, html, light);
                    } catch (Exception | LinkageError unavailable) {
                        close();
                        readError(activity);
                    }
                });
            } catch (IOException | RuntimeException unreadable) {
                new Handler(Looper.getMainLooper()).post(() -> {
                    if (token == generation.get() && owner.get() == activity) readError(activity);
                });
            }
        });
        return true;
    }

    private static void readError(Activity activity) {
        Toast.makeText(activity, "Couldn't open the formatted HTML reader.", Toast.LENGTH_LONG).show();
    }

    private static void show(Activity activity, File source, String html, boolean light) {
        close();
        final int surface = light ? Color.rgb(249, 248, 252) : Color.rgb(25, 26, 31);
        final int ink = light ? Color.rgb(30, 30, 38) : Color.rgb(244, 242, 250);
        final Dialog next = new Dialog(activity,
                light ? android.R.style.Theme_Material_Light_NoActionBar : android.R.style.Theme_Material_NoActionBar);
        dialog = next;
        next.requestWindowFeature(Window.FEATURE_NO_TITLE);
        next.setCancelable(true);

        LinearLayout body = new LinearLayout(activity);
        body.setBackgroundColor(surface);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setFitsSystemWindows(true);
        LinearLayout bar = new LinearLayout(activity);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        ImageButton back = new ImageButton(activity);
        back.setImageResource(android.R.drawable.ic_menu_revert);
        back.setColorFilter(ink);
        back.setContentDescription("Back to Dot");
        back.setOnClickListener(v -> next.dismiss());
        back.setBackgroundResource(android.R.drawable.list_selector_background);
        bar.addView(back, new LinearLayout.LayoutParams(dp(activity, 56), dp(activity, 52)));
        final File[] current = {source};
        TextView title = new TextView(activity);
        title.setText(displayName(source));
        title.setContentDescription("Rename " + displayName(source));
        title.setOnClickListener(v -> {
            if (autoScroll != null) autoScroll.stop();
            renameDialog(activity, current, next, title);
        });
        title.setBackgroundResource(android.R.drawable.list_selector_background);
        title.setTextSize(16);
        title.setTextColor(ink);
        title.setSingleLine(true);
        title.setEllipsize(android.text.TextUtils.TruncateAt.END);
        title.setPadding(0, 0, dp(activity, 16), 0);
        bar.addView(title, new LinearLayout.LayoutParams(0, dp(activity, 48), 1));
        title.setGravity(Gravity.CENTER_VERTICAL);
        TextView type = new TextView(activity);
        type.setText("HTML");
        type.setTextSize(11);
        type.setTextColor(ink);
        type.setPadding(dp(activity, 8), dp(activity, 3), dp(activity, 16), dp(activity, 3));
        bar.addView(type, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
        body.addView(bar, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(activity, 52)));

        final WebView web = new WebView(activity) {
            @Override public void onWindowFocusChanged(boolean focused) {
                super.onWindowFocusChanged(focused);
                ReaderScroll scroller = autoScroll;
                if (scroller != null && scroller.web == this) {
                    if (focused) scroller.startWhenFocused();
                    else if (scroller.running) scroller.stop();
                }
            }
        };
        viewer = web;
        ImageButton auto = new ImageButton(activity);
        auto.setColorFilter(ink);
        auto.setBackgroundResource(android.R.drawable.list_selector_background);
        bar.addView(auto, new LinearLayout.LayoutParams(dp(activity, 48), dp(activity, 52)));
        ReaderScroll scrolling = new ReaderScroll(activity, next, web, auto);
        autoScroll = scrolling;
        auto.setOnClickListener(v -> scrolling.toggle());
        web.setOnTouchListener((v, event) -> {
            scrolling.stop();
            return false; // leave all normal selection, pinch and scroll handling intact
        });
        web.setOnGenericMotionListener((v, event) -> {
            if (event.getActionMasked() == android.view.MotionEvent.ACTION_SCROLL) scrolling.stop();
            return false;
        });
        web.setBackgroundColor(Color.WHITE);
        web.setOverScrollMode(WebView.OVER_SCROLL_IF_CONTENT_SCROLLS);
        WebSettings config = web.getSettings();
        config.setJavaScriptEnabled(false);
        config.setDomStorageEnabled(false);
        config.setDatabaseEnabled(false);
        config.setAllowFileAccess(false);
        config.setAllowContentAccess(false);
        config.setAllowFileAccessFromFileURLs(false);
        config.setAllowUniversalAccessFromFileURLs(false);
        config.setJavaScriptCanOpenWindowsAutomatically(false);
        config.setSupportMultipleWindows(false);
        config.setBlockNetworkLoads(true);
        config.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        config.setCacheMode(WebSettings.LOAD_NO_CACHE);
        config.setGeolocationEnabled(false);
        config.setSupportZoom(true);
        config.setBuiltInZoomControls(true);
        config.setDisplayZoomControls(false);
        config.setLoadWithOverviewMode(true);
        config.setUseWideViewPort(true);
        web.setNetworkAvailable(false);
        web.setWebChromeClient(new WebChromeClient() {
            @Override public void onPermissionRequest(android.webkit.PermissionRequest request) { request.deny(); }
        });
        web.setDownloadListener((url, agent, disposition, mime, length) -> {});
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                // Same-page heading anchors are the only navigation.
                return !request.isForMainFrame() || !localAnchor(request.getUrl());
            }

            @Override public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                Uri url = request.getUrl();
                String raw = url.toString();
                // Data URI images are local content. CSP on the main
                // document permits img-src data: only, not an HTML frame.
                if (!request.isForMainFrame() && "data".equals(url.getScheme()) && raw.startsWith("data:image/"))
                    return null;
                return denied();
            }

            @Override public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
                if (viewer == view) close();
                Toast.makeText(activity, "The HTML renderer closed. Open the file again to retry.", Toast.LENGTH_LONG).show();
                return true;
            }
        });
        body.addView(web, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
        next.setContentView(body);
        next.setOnDismissListener(d -> {
            scrolling.stop();
            if (viewer == web) {
                viewer = null;
                autoScroll = null;
                dialog = null;
            }
            // Dismiss callbacks are queued. An incoming second document
            // may already own the reader by the time the old one arrives.
            body.removeView(web);
            web.destroy();
        });
        next.show();
        Window window = next.getWindow();
        if (window != null) {
            window.setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT);
            window.clearFlags(WindowManager.LayoutParams.FLAG_TRANSLUCENT_STATUS);
            window.addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS);
            View decor = window.getDecorView();
            int flags = decor.getSystemUiVisibility() | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_STABLE;
            if (light) flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
            else flags &= ~View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
            decor.setSystemUiVisibility(flags);
            window.setStatusBarColor(Color.TRANSPARENT);
            if (Build.VERSION.SDK_INT >= 29) window.setStatusBarContrastEnforced(false);
            if (Build.VERSION.SDK_INT >= 30 && window.getInsetsController() != null) {
                int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS;
                window.getInsetsController().setSystemBarsAppearance(light ? mask : 0, mask);
            }
        }
        // The document is injected directly; it does not depend on an
        // intercepted HTTPS request, which blockNetworkLoads can reject
        // before the interception callback even runs.
        web.loadDataWithBaseURL(DOCUMENT, html, "text/html", "UTF-8", null);
    }

    private static final class ReaderScroll implements Runnable {
        private static final int[] SPEEDS_DP_PER_SECOND = {18, 32, 54};
        private final Activity activity;
        private final Dialog reading;
        private final WebView web;
        private final ImageButton button;
        private final ReaderScrollClock clock = new ReaderScrollClock();
        private boolean running;
        private boolean pending;
        private int speed = 1;

        ReaderScroll(Activity activity, Dialog reading, WebView web, ImageButton button) {
            this.activity = activity;
            this.reading = reading;
            this.web = web;
            this.button = button;
            showState();
        }

        void toggle() {
            if (running) {
                stop();
                return;
            }
            int[] chosen = {speed};
            AlertDialog prompt = new AlertDialog.Builder(reading.getContext())
                    .setTitle("Auto-scroll")
                    .setSingleChoiceItems(new String[]{"Slow", "Normal", "Fast"}, speed,
                            (dialog, position) -> chosen[0] = position)
                    .setNegativeButton("Cancel", null)
                    .setPositiveButton("Start", (dialog, which) -> {
                        speed = chosen[0];
                        pending = true;
                    }).create();
            prompt.setOnDismissListener(d -> startWhenFocused());
            prompt.show();
        }

        void startWhenFocused() {
            if (!pending || running || autoScroll != this || !reading.isShowing() || !web.hasWindowFocus()) return;
            pending = false;
            if (!web.canScrollVertically(1)) {
                Toast.makeText(activity, "No more content to scroll.", Toast.LENGTH_SHORT).show();
                return;
            }
            running = true;
            showState();
            clock.reset(android.os.SystemClock.uptimeMillis());
            web.postOnAnimation(this);
        }

        void stop() {
            pending = false;
            if (!running) return;
            running = false;
            web.removeCallbacks(this);
            showState();
        }

        private void showState() {
            button.setImageResource(running ? android.R.drawable.ic_media_pause : android.R.drawable.ic_media_play);
            String label = running ? "Stop auto-scroll" : "Auto-scroll";
            button.setContentDescription(label);
            if (Build.VERSION.SDK_INT >= 26) button.setTooltipText(label);
        }

        @Override public void run() {
            if (!running) return;
            if (autoScroll != this || !reading.isShowing() || !web.hasWindowFocus() || !web.canScrollVertically(1)) {
                stop();
                return;
            }
            int amount = clock.step(android.os.SystemClock.uptimeMillis(),
                    SPEEDS_DP_PER_SECOND[speed] * activity.getResources().getDisplayMetrics().density);
            if (amount > 0) web.scrollBy(0, amount);
            web.postOnAnimation(this);
        }
    }

    private static boolean isDocument(Uri url) {
        return url != null && DOCUMENT.equals(url.buildUpon().fragment(null).build().toString());
    }

    private static boolean localAnchor(Uri url) {
        return isDocument(url) && url.getFragment() != null && !url.getFragment().isEmpty();
    }

    private static WebResourceResponse denied() {
        return new WebResourceResponse("text/plain", "UTF-8",
                new ByteArrayInputStream(new byte[0]));
    }

    private static int dp(Activity activity, int size) {
        return Math.round(size * activity.getResources().getDisplayMetrics().density);
    }

    private static String displayName(File file) {
        String name = file.getName();
        int dot = name.lastIndexOf('.');
        return dot > 0 ? name.substring(0, dot) : name;
    }

    private static void renameDialog(Activity activity, File[] current, Dialog reading, TextView title) {
        final EditText field = new EditText(activity);
        field.setSingleLine(true);
        field.setText(displayName(current[0]));
        field.selectAll();
        LinearLayout content = new LinearLayout(activity);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(activity, 24), dp(activity, 8), dp(activity, 24), 0);
        content.addView(field);
        AlertDialog prompt = new AlertDialog.Builder(reading.getContext())
                .setTitle("Rename in Dot")
                .setMessage("This won’t rename your original download.")
                .setView(content)
                .setNegativeButton("Cancel", null)
                .setPositiveButton("Rename", null).create();
        prompt.setOnShowListener(v -> {
            field.requestFocus();
            if (prompt.getWindow() != null) {
                prompt.getWindow().setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE);
            }
            prompt.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(button -> {
                final File old = current[0];
                final String requested = field.getText().toString();
                button.setEnabled(false);
                try {
                    renamer.execute(() -> {
                        String response;
                        try {
                            response = renameLocal(old.getPath(), requested);
                        } catch (RuntimeException | LinkageError failed) {
                            response = null;
                        }
                        final String result = response;
                        activity.runOnUiThread(() -> {
                            if (result != null && result.startsWith("/")) {
                                current[0] = new File(result);
                                title.setText(displayName(current[0]));
                                title.setContentDescription("Rename " + displayName(current[0]));
                                if (prompt.isShowing()) prompt.dismiss();
                            } else if (prompt.isShowing()) {
                                button.setEnabled(true);
                                field.setError(result != null && result.startsWith(":") ?
                                        result.substring(1) : "Could not rename the saved HTML copy.");
                            }
                        });
                    });
                } catch (RejectedExecutionException busy) {
                    button.setEnabled(true);
                    field.setError("Try again after the current rename.");
                }
            });
        });
        prompt.show();
    }

    private static void close() {
        if (autoScroll != null) autoScroll.stop();
        if (dialog != null) dialog.dismiss();
    }

    private TabletHTML() {}
}
