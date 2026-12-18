//go:build gtk3

#include <gdk/gdkx.h>
#include <X11/Xlib.h>
#include <X11/keysym.h>
#include "_cgo_export.h"

// A key grabbed on the root window comes to the root window, whatever has focus.
static GdkFilterReturn vox_esc_filter(GdkXEvent *xev, GdkEvent *ev, gpointer keycode) {
	XEvent *e = (XEvent *)xev;
	if (e->type == KeyPress && e->xkey.keycode == GPOINTER_TO_UINT(keycode)) {
		voxEscPressed();
		return GDK_FILTER_REMOVE;
	}
	return GDK_FILTER_CONTINUE;
}

void vox_grab_esc(int on) {
	GdkDisplay *gd = gdk_display_get_default();
	if (gd == NULL || !GDK_IS_X11_DISPLAY(gd)) return;
	Display *d = GDK_DISPLAY_XDISPLAY(gd);
	Window root = DefaultRootWindow(d);
	KeyCode k = XKeysymToKeycode(d, XK_Escape);
	// Esc with and without Num Lock and Caps Lock, which X counts as modifiers.
	unsigned int mods[] = {0, Mod2Mask, LockMask, Mod2Mask | LockMask};
	gdk_x11_display_error_trap_push(gd); // another client may hold the grab
	for (int i = 0; i < 4; i++) {
		if (on) XGrabKey(d, k, mods[i], root, True, GrabModeAsync, GrabModeAsync);
		else XUngrabKey(d, k, mods[i], root);
	}
	XFlush(d);
	gdk_x11_display_error_trap_pop_ignored(gd);
	GdkWindow *groot = gdk_get_default_root_window();
	if (on) gdk_window_add_filter(groot, vox_esc_filter, GUINT_TO_POINTER(k));
	else gdk_window_remove_filter(groot, vox_esc_filter, GUINT_TO_POINTER(k));
}
