package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>

extern void wmBannerRun(void);
extern void wmBannerClick(int);

static gboolean wm_idle(gpointer p) { wmBannerRun(); return G_SOURCE_REMOVE; }
static void wm_schedule(void) { g_idle_add(wm_idle, NULL); }

static GtkWidget *wm_win, *wm_label, *wm_btn[3];

static void wm_clicked(GtkWidget *w, gpointer p) { wmBannerClick(GPOINTER_TO_INT(p)); }

static void wm_build(void) {
	if (wm_win) return;
	wm_win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	GtkWindow *w = GTK_WINDOW(wm_win);
	gtk_window_set_title(w, "Waymark Remote");
	gtk_window_set_decorated(w, FALSE);
	gtk_window_set_keep_above(w, TRUE);
	gtk_window_set_skip_taskbar_hint(w, TRUE);
	gtk_window_set_skip_pager_hint(w, TRUE);
	gtk_window_set_accept_focus(w, FALSE);
	gtk_window_set_focus_on_map(w, FALSE);
	gtk_window_set_type_hint(w, GDK_WINDOW_TYPE_HINT_UTILITY);
	gtk_widget_set_name(wm_win, "wmnotice");
	GtkWidget *box = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
	gtk_container_set_border_width(GTK_CONTAINER(box), 6);
	wm_label = gtk_label_new("");
	gtk_label_set_ellipsize(GTK_LABEL(wm_label), PANGO_ELLIPSIZE_END);
	gtk_label_set_xalign(GTK_LABEL(wm_label), 0);
	gtk_widget_set_hexpand(wm_label, TRUE);
	gtk_box_pack_start(GTK_BOX(box), wm_label, TRUE, TRUE, 4);
	for (int i = 0; i < 3; i++) {
		wm_btn[i] = gtk_button_new_with_label("");
		g_signal_connect(wm_btn[i], "clicked", G_CALLBACK(wm_clicked), GINT_TO_POINTER(i));
		gtk_box_pack_start(GTK_BOX(box), wm_btn[i], FALSE, FALSE, 0);
	}
	gtk_container_add(GTK_CONTAINER(wm_win), box);
	GtkCssProvider *css = gtk_css_provider_new();
	gtk_css_provider_load_from_data(css,
		"#wmnotice { background-color: #1a2120; border: 1px solid #5ca89e; }"
		"#wmnotice label { color: #f3f6f5; }", -1, NULL);
	gtk_style_context_add_provider_for_screen(gdk_screen_get_default(),
		GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
}

static void wm_show(const char *text, int n, const char *l0, const char *l1, const char *l2, int compact) {
	wm_build();
	const char *ls[3] = { l0, l1, l2 };
	gtk_label_set_text(GTK_LABEL(wm_label), text);
	for (int i = 0; i < 3; i++) gtk_button_set_label(GTK_BUTTON(wm_btn[i]), ls[i]);
	int width = compact ? 300 : (n == 1 ? 470 : 640);
	gtk_widget_set_size_request(wm_win, width, -1);
	gtk_window_resize(GTK_WINDOW(wm_win), width, 1);
	GdkDisplay *d = gdk_display_get_default();
	GdkMonitor *m = gdk_display_get_primary_monitor(d);
	if (!m) m = gdk_display_get_monitor(d, 0);
	if (m) {
		GdkRectangle wa;
		gdk_monitor_get_workarea(m, &wa);
		int x = compact ? wa.x + wa.width - width - 6 : wa.x + (wa.width - width) / 2;
		gtk_window_move(GTK_WINDOW(wm_win), x, wa.y + 6);
	}
	gtk_widget_show_all(wm_win);
	for (int i = n; i < 3; i++) gtk_widget_hide(wm_btn[i]);
	gtk_window_set_keep_above(GTK_WINDOW(wm_win), TRUE);
}

static void wm_set_text(const char *t) { if (wm_label) gtk_label_set_text(GTK_LABEL(wm_label), t); }
static void wm_hide(void) { if (wm_win) gtk_widget_hide(wm_win); }
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/koulaxizis/waymark/app/internal/remote"
)

// The notice on Linux: a small GTK window kept above the others, run on
// the GTK main loop that the app's window already uses. Ctrl+Alt+Q is a key
// grab on the X root window; Wayland has no global keys, so there only the
// Stop button works.

type gtkBanner struct {
	mu    sync.Mutex
	queue []func()
	click func(int)

	hk    sync.Mutex
	xc    *xgb.Conn
	root  xproto.Window
	kc    xproto.Keycode
	fire  func()
	grabd bool
}

var theBanner = &gtkBanner{}

func nativeBanner() bannerUI { return theBanner }

//export wmBannerRun
func wmBannerRun() {
	theBanner.mu.Lock()
	q := theBanner.queue
	theBanner.queue = nil
	theBanner.mu.Unlock()
	for _, f := range q {
		f()
	}
}

//export wmBannerClick
func wmBannerClick(i C.int) {
	theBanner.mu.Lock()
	click := theBanner.click
	theBanner.mu.Unlock()
	if click != nil {
		go click(int(i))
	}
}

func (b *gtkBanner) run(f func()) {
	b.mu.Lock()
	b.queue = append(b.queue, f)
	b.mu.Unlock()
	C.wm_schedule()
}

func (b *gtkBanner) show(text string, labels []string, compact bool, click func(int)) error {
	b.mu.Lock()
	b.click = click
	b.mu.Unlock()
	var ls [3]string
	copy(ls[:], labels)
	n := len(labels)
	b.run(func() {
		cs := []*C.char{C.CString(text), C.CString(ls[0]), C.CString(ls[1]), C.CString(ls[2])}
		defer func() {
			for _, c := range cs {
				C.free(unsafe.Pointer(c))
			}
		}()
		cp := C.int(0)
		if compact {
			cp = 1
		}
		C.wm_show(cs[0], C.int(n), cs[1], cs[2], cs[3], cp)
	})
	return nil
}

func (b *gtkBanner) setText(text string) {
	b.run(func() {
		c := C.CString(text)
		defer C.free(unsafe.Pointer(c))
		C.wm_set_text(c)
	})
}

func (b *gtkBanner) hide() {
	b.mu.Lock()
	b.click = nil
	b.mu.Unlock()
	b.run(func() { C.wm_hide() })
}

// Modifier masks of X11.
const (
	xLock    = 1 << 1
	xControl = 1 << 2
	xMod1    = 1 << 3 // Alt
	xMod2    = 1 << 4 // Num Lock
)

func (b *gtkBanner) hotkey(on bool, fire func()) error {
	b.hk.Lock()
	defer b.hk.Unlock()
	b.fire = fire
	if remote.Wayland() {
		return errors.New("Wayland has no global keys")
	}
	if b.xc == nil {
		c, err := xgb.NewConn()
		if err != nil {
			return err
		}
		setup := xproto.Setup(c)
		n := int(setup.MaxKeycode) - int(setup.MinKeycode) + 1
		m, err := xproto.GetKeyboardMapping(c, setup.MinKeycode, byte(n)).Reply()
		if err != nil {
			c.Close()
			return err
		}
		for i := 0; i < n; i++ {
			if m.Keysyms[i*int(m.KeysymsPerKeycode)] == 'q' {
				b.kc = xproto.Keycode(int(setup.MinKeycode) + i)
				break
			}
		}
		if b.kc == 0 {
			c.Close()
			return errors.New("no Q key in this layout")
		}
		b.xc, b.root = c, setup.DefaultScreen(c).Root
		go b.listen(c)
	}
	mods := []uint16{0, xLock, xMod2, xLock | xMod2}
	switch {
	case on && !b.grabd:
		for _, m := range mods {
			if err := xproto.GrabKeyChecked(b.xc, true, b.root, xControl|xMod1|m, b.kc,
				xproto.GrabModeAsync, xproto.GrabModeAsync).Check(); err != nil {
				return err
			}
		}
		b.grabd = true
	case !on && b.grabd:
		for _, m := range mods {
			xproto.UngrabKey(b.xc, b.kc, b.root, xControl|xMod1|m)
		}
		xproto.GetInputFocus(b.xc).Reply()
		b.grabd = false
	}
	return nil
}

func (b *gtkBanner) listen(c *xgb.Conn) {
	for {
		ev, err := c.WaitForEvent()
		if ev == nil && err == nil {
			return // closed
		}
		if _, ok := ev.(xproto.KeyPressEvent); ok {
			b.hk.Lock()
			fire := b.fire
			b.hk.Unlock()
			if fire != nil {
				go fire()
			}
		}
	}
}
