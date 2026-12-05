package site.waymarked.app;

import android.bluetooth.BluetoothAdapter;
import android.bluetooth.BluetoothDevice;
import android.bluetooth.BluetoothSocket;
import android.util.Base64;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.lang.reflect.Method;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * The page's last way to the Agent (Waymark 0.2, Proposal 14 point 2): an
 * RFCOMM stream to the laptop, when no network and no relay reach it.
 *
 * The stream only carries messages, each with a 4-byte big-endian length in
 * front. What goes in them (the handshake with the resume key, then AES-GCM
 * boxes) is the page's business, the same as over the relay, so nothing
 * readable passes through this class. One stream at a time.
 */
final class BtLink {
    /** Sends events to the page: open, data (base64), close. */
    interface Sink {
        void emit(int id, String event, String data);
    }

    private static final int MAX = 1 << 20;

    private final Sink sink;
    private final ExecutorService writer = Executors.newSingleThreadExecutor();
    private BluetoothSocket sock;
    private OutputStream out;
    private int id;

    BtLink(Sink sink) {
        this.sink = sink;
    }

    static boolean supported() {
        return BluetoothAdapter.getDefaultAdapter() != null;
    }

    /**
     * Dials "AA:BB:CC:DD:EE:FF/5" in the background and returns the stream's
     * id, or 0 when Bluetooth is off or the address is bad. The laptop must
     * be paired with the phone in Android's settings.
     */
    synchronized int open(String addr) {
        close(id);
        BluetoothAdapter a = BluetoothAdapter.getDefaultAdapter();
        if (a == null || !a.isEnabled()) return 0;
        String[] p = addr.split("/");
        if (p.length != 2 || !BluetoothAdapter.checkBluetoothAddress(p[0].toUpperCase())) return 0;
        int ch;
        try {
            ch = Integer.parseInt(p[1]);
        } catch (NumberFormatException e) {
            return 0;
        }
        if (ch < 1 || ch > 30) return 0;
        final int me = ++id;
        final BluetoothDevice dev = a.getRemoteDevice(p[0].toUpperCase());
        new Thread(() -> run(me, a, dev, ch), "waymark-bt").start();
        return me;
    }

    private void run(int me, BluetoothAdapter a, BluetoothDevice dev, int ch) {
        BluetoothSocket s = null;
        try {
            try {
                a.cancelDiscovery(); // discovery slows a connect down a lot
            } catch (SecurityException ignored) {
            }
            s = socketFor(dev, ch);
            s.connect();
            synchronized (this) {
                if (me != id) {
                    s.close();
                    return;
                }
                sock = s;
                out = s.getOutputStream();
            }
            sink.emit(me, "open", "");
            DataInputStream in = new DataInputStream(s.getInputStream());
            while (true) {
                int n = in.readInt();
                if (n < 0 || n > MAX) break;
                byte[] b = new byte[n];
                in.readFully(b);
                sink.emit(me, "data", Base64.encodeToString(b, Base64.NO_WRAP));
            }
        } catch (IOException | SecurityException | ReflectiveOperationException ignored) {
            // the laptop is out of range, not paired, or its door is closed
        }
        if (s != null) {
            try {
                s.close();
            } catch (IOException ignored) {
            }
        }
        synchronized (this) {
            if (me == id) {
                sock = null;
                out = null;
            }
        }
        sink.emit(me, "close", "");
    }

    /**
     * The laptop listens on a fixed RFCOMM channel and publishes no service
     * record, so the socket is made for the channel. Android has no public
     * call for that; this one has been there since Android 2 and apps use it.
     */
    private static BluetoothSocket socketFor(BluetoothDevice dev, int ch) throws ReflectiveOperationException {
        Method m = dev.getClass().getMethod("createRfcommSocket", int.class);
        return (BluetoothSocket) m.invoke(dev, ch);
    }

    /** Sends one message; false when the stream is not open. */
    synchronized boolean send(int me, String b64) {
        if (me != id || out == null) return false;
        final byte[] b;
        try {
            b = Base64.decode(b64, Base64.DEFAULT);
        } catch (IllegalArgumentException e) {
            return false;
        }
        if (b.length > MAX) return false;
        final OutputStream o = out;
        writer.execute(() -> {
            try {
                byte[] f = new byte[4 + b.length];
                f[0] = (byte) (b.length >>> 24);
                f[1] = (byte) (b.length >>> 16);
                f[2] = (byte) (b.length >>> 8);
                f[3] = (byte) b.length;
                System.arraycopy(b, 0, f, 4, b.length);
                o.write(f);
                o.flush();
            } catch (IOException e) {
                close(me);
            }
        });
        return true;
    }

    /** Ends the stream with this id. */
    synchronized void close(int me) {
        if (me != id) return;
        id++;
        if (sock != null) {
            try {
                sock.close();
            } catch (IOException ignored) {
            }
        }
        sock = null;
        out = null;
    }
}
