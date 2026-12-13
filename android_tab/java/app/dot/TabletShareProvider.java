package app.dot;

import android.content.ClipData;
import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.Handler;
import android.os.Looper;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;

import java.io.File;
import java.io.FileNotFoundException;
import java.io.IOException;
import java.util.List;
import java.util.regex.Pattern;

/** An exported=false, URI-grant-only, read-only provider for rendered PDF copies. */
public final class TabletShareProvider extends ContentProvider {
    private static final String FOLDER = "dot-share-pdf-v1";
    private static final String MIME = "application/pdf";
    private static final long TTL = 30 * 60 * 1000L;
    private static final long MAX_BYTES = 96 * 1024 * 1024L;
    private static final Pattern TOKEN = Pattern.compile("[0-9a-f]{32}\\.pdf");

    private static File dir(Context ctx) throws IOException {
        final File base = ctx.getCacheDir().getCanonicalFile();
        final File cache = new File(base, FOLDER).getCanonicalFile();
        if (!base.equals(cache.getParentFile()) || !FOLDER.equals(cache.getName()))
            throw new IOException("invalid share cache");
        if (!cache.isDirectory() && !cache.mkdir() && !cache.isDirectory())
            throw new IOException("share cache unavailable");
        return cache;
    }

    private static boolean live(File file, long now) {
        final long modified = file.lastModified();
        return modified > 0L && modified <= now + TTL && now - modified < TTL;
    }

    private static void clean(File cache) {
        final File[] files = cache.listFiles();
        if (files == null) return;
        final long now = System.currentTimeMillis();
        for (File f : files)
            if (TOKEN.matcher(f.getName()).matches() && !live(f, now)) f.delete();
    }

    // Called by Go on the export worker, only after the explicit Share button.
    public static String directory(Context ctx) {
        try {
            final File cache = dir(ctx);
            clean(cache);
            return cache.getPath();
        } catch (IOException | RuntimeException ex) {
            return null;
        }
    }

    private static String authority(Context ctx) { return ctx.getPackageName() + ".share"; }

    // Only the locally rendered copy gets a grant; no original path leaves Dot.
    public static boolean present(Context ctx, String path, String title) {
        try {
            final File cache = dir(ctx);
            final File f = new File(path).getCanonicalFile();
            if (!cache.equals(f.getParentFile()) || !TOKEN.matcher(f.getName()).matches()
                    || !f.isFile() || f.length() < 1 || f.length() > MAX_BYTES
                    || !live(f, System.currentTimeMillis())) return false;
            final Uri uri = new Uri.Builder().scheme("content").authority(authority(ctx))
                    .appendPath(f.getName()).appendPath(displayName(title)).build();
            final ClipData clip = ClipData.newUri(ctx.getContentResolver(), "Dot PDF", uri);
            final Intent send = new Intent(Intent.ACTION_SEND)
                    .setType(MIME)
                    .putExtra(Intent.EXTRA_STREAM, uri)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            send.setClipData(clip);
            final Intent chooser = Intent.createChooser(send, null)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION);
            chooser.setClipData(clip);
            ctx.startActivity(chooser);
            new Handler(Looper.getMainLooper()).postDelayed(() -> {
                try {
                    ctx.revokeUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION);
                } catch (RuntimeException ignored) { }
                f.delete();
            }, TTL);
            return true;
        } catch (IOException | RuntimeException ex) {
            return false;
        }
    }

    private static String displayName(String s) {
        if (s == null || s.length() > 200 || !s.endsWith(".pdf")) return "Dot notebook.pdf";
        for (int i = 0; i < s.length(); i++) {
            final char c = s.charAt(i);
            if (c == '/' || c == '\\' || c == ':' || Character.isISOControl(c))
                return "Dot notebook.pdf";
        }
        return s;
    }

    private File file(Uri uri) throws FileNotFoundException {
        final Context ctx = getContext();
        final List<String> segments = uri.getPathSegments();
        if (ctx == null || !"content".equals(uri.getScheme())
                || !authority(ctx).equals(uri.getAuthority())
                || segments.size() != 2 || !TOKEN.matcher(segments.get(0)).matches())
            throw new FileNotFoundException("Share not found.");
        try {
            final File base = dir(ctx);
            final File f = new File(base, segments.get(0)).getCanonicalFile();
            if (!base.equals(f.getParentFile()) || !segments.get(0).equals(f.getName()) || !f.isFile()
                    || f.length() < 1 || f.length() > MAX_BYTES
                    || !live(f, System.currentTimeMillis()))
                throw new FileNotFoundException("Share expired or invalid.");
            return f;
        } catch (IOException | RuntimeException ex) {
            throw new FileNotFoundException("Share expired or invalid.");
        }
    }

    @Override public boolean onCreate() { return true; }

    @Override public String getType(Uri uri) {
        try {
            file(uri);
            return MIME;
        } catch (FileNotFoundException ex) {
            return null;
        }
    }

    @Override public Cursor query(Uri uri, String[] projection, String selection,
                                  String[] args, String sortOrder) {
        if (projection == null) projection = new String[] {
            OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE
        };
        if (projection.length > 16) throw new IllegalArgumentException("Too many columns");
        final MatrixCursor cursor = new MatrixCursor(projection, 1);
        try {
            final File f = file(uri);
            final Object[] values = new Object[projection.length];
            for (int i = 0; i < projection.length; i++) {
                if (OpenableColumns.DISPLAY_NAME.equals(projection[i]))
                    values[i] = displayName(uri.getPathSegments().get(1));
                if (OpenableColumns.SIZE.equals(projection[i]))
                    values[i] = f.length();
            }
            cursor.addRow(values);
        } catch (FileNotFoundException ex) { /* Empty results for an expired grant. */ }
        return cursor;
    }

    @Override public ParcelFileDescriptor openFile(Uri uri, String mode)
            throws FileNotFoundException {
        if (!"r".equals(mode)) throw new FileNotFoundException("Share is read only");
        return ParcelFileDescriptor.open(file(uri), ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override public Uri insert(Uri uri, ContentValues values) {
        throw new UnsupportedOperationException("Share is read only");
    }
    @Override public int delete(Uri uri, String selection, String[] args) {
        throw new UnsupportedOperationException("Share is read only");
    }
    @Override public int update(Uri uri, ContentValues values, String selection, String[] args) {
        throw new UnsupportedOperationException("Share is read only");
    }
}
