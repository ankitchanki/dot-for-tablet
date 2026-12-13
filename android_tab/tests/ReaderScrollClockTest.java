package app.dot;
final class ReaderScrollClockTest {
    public static void main(String[] args) {
        ReaderScrollClock c = new ReaderScrollClock();
        c.reset(0);
        if (c.step(10, 32) != 0 || c.step(20, 32) != 0 || c.step(40, 32) != 1) throw new AssertionError("fractional accumulation");
        if (c.step(2000, 32) != 1) throw new AssertionError("clamped long pause");
        c.reset(2000);
        if (c.step(2001, 32) != 0) throw new AssertionError("stop/start reset");
        c.reset(0);
        int total = 0;
        for (int t = 10; t <= 1000; t+=10) total += c.step(t, 54);
        if (total < 53 || total > 54) throw new AssertionError("speed: "+total);
    }
}
