package app.dot;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import com.googlecode.tesseract.android.TessBaseAPI;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;

public final class TabletOCR {
    private static final Object lock = new Object();
    private static TessBaseAPI active;

    private static void installModel(Context context, File data, String lang, long size) throws Exception {
        File model = new File(data, lang + ".traineddata");
        if (model.length() == size) return;
        File stage = File.createTempFile(lang, ".part", data);
        try {
            try (InputStream in = context.getAssets().open("ocr/" + lang + ".traineddata");
                 FileOutputStream out = new FileOutputStream(stage)) {
                byte[] buffer = new byte[32768];
                int count;
                while ((count = in.read(buffer)) != -1) out.write(buffer, 0, count);
            }
            if (stage.length() != size || !stage.renameTo(model))
                throw new IllegalStateException("Cannot install local OCR model");
        } finally {
            stage.delete();
        }
    }

    public static String recognise(Context context, byte[] crop) throws Exception {
        File root = new File(context.getFilesDir(), "ocr-tessdata-fast-4.1.0");
        File data = new File(root, "tessdata");
        if (!data.isDirectory() && !data.mkdirs())
            throw new IllegalStateException("Cannot create local OCR directory");
        installModel(context, data, "eng", 4113088);
        installModel(context, data, "hin", 1122751);
        TessBaseAPI api = new TessBaseAPI();
        Bitmap bitmap = null;
        try {
            if (!api.init(root.getPath(), "hin+eng", TessBaseAPI.OEM_LSTM_ONLY))
                throw new IllegalStateException("Cannot load local OCR models");
            api.setPageSegMode(TessBaseAPI.PageSegMode.PSM_AUTO);
            bitmap = BitmapFactory.decodeByteArray(crop, 0, crop.length);
            if (bitmap == null) throw new IllegalArgumentException("OCR image is unreadable");
            api.setImage(bitmap);
            synchronized (lock) { active = api; }
            return api.getUTF8Text();
        } finally {
            synchronized (lock) { active = null; }
            api.recycle();
            if (bitmap != null) bitmap.recycle();
        }
    }

    public static void cancel() {
        synchronized (lock) {
            if (active != null) active.stop();
        }
    }
}
