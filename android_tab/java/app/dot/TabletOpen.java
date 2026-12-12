package app.dot;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ContentResolver;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.view.DragAndDropPermissions;
import android.view.DragEvent;
import android.view.View;
import android.widget.Toast;
import java.io.IOException;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;

// Entry point for GioActivity's singleInstance cold/warm VIEW intents.
// No persisted grant, storage permission or original file path.
public final class TabletOpen {
    private static final ThreadPoolExecutor worker = new ThreadPoolExecutor(
        0, 1, 15, TimeUnit.SECONDS, new ArrayBlockingQueue<>(3));
    private static native int enqueue(int fd, String name, String mime, boolean drop);

    // Activity owns only the transient grant for this one accepted URI. No
    // provider query, decode or file I/O takes place in the drag callback.
    public static void attachDrop(Activity activity, View view) {
        view.setOnDragListener((v, event) -> {
            switch (event.getAction()) {
                case DragEvent.ACTION_DRAG_STARTED:
                    return supportsDrop(event.getClipDescription());
                case DragEvent.ACTION_DROP:
                    return acceptDrop(activity, event);
                default:
                    return true;
            }
        });
    }

    private static boolean supportsDrop(ClipDescription description) {
        if (description == null) return false;
        if (description.hasMimeType("application/pdf") || description.hasMimeType("image/png") ||
                description.hasMimeType("image/jpeg") || description.hasMimeType("image/gif") ||
                description.hasMimeType("image/webp")) return true;
        // Gallery apps may advertise the image family before exposing the
        // exact item type. Inspect that type on the worker after the grant.
        for (int i = 0; i < description.getMimeTypeCount(); i++) {
            if ("image/*".equals(description.getMimeType(i))) return true;
        }
        return false;
    }

    private static boolean validURI(Uri uri) {
        return uri != null && "content".equals(uri.getScheme()) &&
                uri.getAuthority() != null && !uri.getAuthority().isEmpty();
    }

    private static boolean acceptDrop(Activity activity, DragEvent event) {
        ClipData clip = event.getClipData();
        Context app = activity.getApplicationContext();
        if (clip == null || clip.getItemCount() != 1 || !validURI(clip.getItemAt(0).getUri())) {
            error(app, "Drop one PDF or a JPEG, PNG, GIF or WebP image at a time.");
            return false;
        }
        Uri uri = clip.getItemAt(0).getUri();
        ClipDescription description = clip.getDescription();
        String fallbackType = description.getMimeTypeCount() == 1 ? description.getMimeType(0) : null;
        DragAndDropPermissions grant;
        try {
            grant = activity.requestDragAndDropPermissions(event);
        } catch (RuntimeException denied) {
            grant = null;
        }
        if (grant == null) {
            error(app, "The source app did not share read access to this file.");
            return false;
        }
        final DragAndDropPermissions access = grant;
        try {
            worker.execute(() -> {
                try {
                    open(app, uri, fallbackType, true);
                } finally {
                    access.release();
                }
            });
            return true;
        } catch (java.util.concurrent.RejectedExecutionException busy) {
            access.release();
            error(app, "Too many files. Try again after the current import.");
            return false;
        }
    }

    public static boolean handle(Activity activity, Intent intent) {
        if (intent == null || !Intent.ACTION_VIEW.equals(intent.getAction())) return false;
        if ((intent.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return true;
        Context app = activity.getApplicationContext();
        Uri uri = intent.getData();
        if (!validURI(uri) || (intent.getFlags() & Intent.FLAG_GRANT_READ_URI_PERMISSION) == 0) {
            error(app, "Open this file from Files with read access.");
            return true;
        }
        String type = intent.getType();
        try {
            worker.execute(() -> open(app, uri, type, false));
        } catch (java.util.concurrent.RejectedExecutionException busy) {
            error(app, "Too many files. Try again after the current import.");
        }
        return true;
    }

    private static void open(Context app, Uri uri, String type, boolean drop) {
        ContentResolver resolver = app.getContentResolver();
        try {
            if (drop || type == null) {
                String resolved = resolver.getType(uri);
                if (resolved != null && (!drop || !"application/octet-stream".equals(resolved))) {
                    type = resolved;
                }
            }
            if (type == null || type.length() > 256) {
                error(app, drop ? "Drop a PDF or a supported image." : "Choose HTML, Markdown, text or PDF.");
                return;
            }
            String name = "";
            try (Cursor cursor = resolver.query(uri, new String[]{OpenableColumns.DISPLAY_NAME},
                    null, null, null)) {
                if (cursor != null && cursor.moveToFirst()) {
                    int col = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                    if (col >= 0 && !cursor.isNull(col)) name = cursor.getString(col);
                }
            } catch (RuntimeException unavailable) {
                // Providers need not expose a display name; use the MIME.
            }
            if (name == null || name.length() > 1024) {
                error(app, "This filename is too long. Rename the file and try again.");
                return;
            }
            try (ParcelFileDescriptor pfd = resolver.openFileDescriptor(uri, "r")) {
                // Go owns (and always closes) the detached read-only descriptor.
                if (pfd == null) throw new IOException();
                int status = enqueue(pfd.detachFd(), name, type, drop);
                if (status < 0) throw new IOException();
                if (status == 0) {
                    error(app, "Too many files. Try again after the current import.");
                }
            }
        } catch (IOException | RuntimeException failed) {
            error(app, "Can't read this file. Try opening it again from Files.");
        }
    }

    private static void error(Context app, String message) {
        new Handler(Looper.getMainLooper()).post(() -> Toast.makeText(app, message, Toast.LENGTH_LONG).show());
    }

    private TabletOpen() {}
}
