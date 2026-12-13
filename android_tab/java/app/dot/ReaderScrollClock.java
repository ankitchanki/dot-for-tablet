package app.dot;

// UI-independent fractional-pixel timing. Clamp long gaps instead of jumping.
final class ReaderScrollClock {
    private long previous;
    private double remainder;

    void reset(long now) {
        previous = now;
        remainder = 0;
    }

    int step(long now, double pixelsPerSecond) {
        long elapsed = Math.max(0, Math.min(50, now - previous));
        previous = now;
        remainder += elapsed * pixelsPerSecond / 1000;
        int pixels = (int) remainder;
        remainder -= pixels;
        return pixels;
    }
}
