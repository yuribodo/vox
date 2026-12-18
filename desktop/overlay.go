//go:build gtk3

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

// Like the GTK Flow Bar: never focused, not in the taskbar, and an empty
// input shape so every click goes to the window underneath.
static void vox_passive(void *p) {
	GtkWindow *w = GTK_WINDOW(p);
	gtk_window_set_accept_focus(w, FALSE);
	gtk_window_set_focus_on_map(w, FALSE);
	gtk_window_set_skip_taskbar_hint(w, TRUE);
	gtk_window_set_skip_pager_hint(w, TRUE);
	gtk_window_set_type_hint(w, GDK_WINDOW_TYPE_HINT_NOTIFICATION);
	gtk_widget_realize(GTK_WIDGET(w));
	cairo_region_t *none = cairo_region_create();
	gdk_window_input_shape_combine_region(gtk_widget_get_window(GTK_WIDGET(w)), none, 0, 0);
	cairo_region_destroy(none);
}
*/
import "C"

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/yuribodo/vox/desktop/bridge"
)

const (
	overlayWidth  = 520 // the 440 px card plus 40 px each side for its shadow
	overlayHeight = 320
	overlayMargin = 0 // the page already keeps the card 48 px above the window's bottom
	// Hiding waits for the card's exit animation (src/overlay/overlay.tsx).
	overlayExit = 700 * time.Millisecond
)

// overlay shows the overlay window while a dictation is under way and
// hides it once the state is idle again.
type overlay struct {
	show, hide func()
	exit       time.Duration

	mu     sync.Mutex
	hiding *time.Timer
}

func newOverlay(app *application.App) *overlay {
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "overlay",
		Title:                      "Vox overlay",
		URL:                        "/overlay.html",
		Width:                      overlayWidth,
		Height:                     overlayHeight,
		Frameless:                  true,
		AlwaysOnTop:                true,
		DisableResize:              true,
		Hidden:                     true,
		BackgroundType:             application.BackgroundTypeTransparent,
		DefaultContextMenuDisabled: true,
	})
	passive := false
	show := func() {
		if !passive {
			application.InvokeSync(func() {
				if p := w.NativeWindow(); p != nil {
					C.vox_passive(p)
					passive = true
				}
			})
			if !passive {
				return // not realized yet; shown unguarded it could take focus from the destination
			}
		}
		if s := app.Screen.GetPrimary(); s != nil {
			a := s.WorkArea
			w.SetPosition(a.X+(a.Width-overlayWidth)/2, a.Y+a.Height-overlayHeight-overlayMargin)
		}
		w.Show()
	}
	return &overlay{show: show, hide: func() { w.Hide() }, exit: overlayExit}
}

func (o *overlay) update(state bridge.State) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hiding != nil {
		o.hiding.Stop()
		o.hiding = nil
	}
	if state != bridge.Idle {
		o.show()
		return
	}
	var t *time.Timer
	t = time.AfterFunc(o.exit, func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.hiding == t { // not superseded by a newer state
			o.hiding = nil
			o.hide()
		}
	})
	o.hiding = t
}
