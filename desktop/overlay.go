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
	overlayWidth  = 520 // the 440 px card plus 40 px each side
	overlayHeight = 320 // the most the card may take; the window fits the card (fit)
	overlayMargin = 48  // between the window and the bottom of the work area
	overlayFirst  = 124 // the listening card, until the page measures it
	// In the app the card leaves without an exit animation (src/overlay/overlay.tsx); a
	// short wait still lets a take that starts right away keep the window up.
	overlayExit = 150 * time.Millisecond
)

// overlay shows the overlay window while a dictation is under way and
// hides it once the state is idle again.
//
// The window is always the card's size (fit): WebKitGTK never clears what
// becomes transparent in it, so a card that shrank or changed left the old
// one on screen around the new one.
type overlay struct {
	show   func(height int)
	resize func(height int)
	hide   func()
	exit   time.Duration

	mu     sync.Mutex
	hiding *time.Timer
	height int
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
		Hidden:                     true,
		BackgroundType:             application.BackgroundTypeTransparent,
		DefaultContextMenuDisabled: true,
	})
	passive := false
	place := func(height int) {
		if s := app.Screen.GetPrimary(); s != nil {
			a := s.WorkArea
			w.SetSize(overlayWidth, height)
			w.SetPosition(a.X+(a.Width-overlayWidth)/2, a.Y+a.Height-height-overlayMargin)
		}
	}
	show := func(height int) {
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
		place(height)
		w.Show()
	}
	return &overlay{show: show, resize: place, hide: func() { w.Hide() }, exit: overlayExit, height: overlayFirst}
}

// fit sizes the window to the card, as the page measured it.
func (o *overlay) fit(height int) {
	height = min(max(height, 1), overlayHeight)
	o.mu.Lock()
	defer o.mu.Unlock()
	if height != o.height {
		o.height = height
		o.resize(height)
	}
}

func (o *overlay) update(state bridge.State) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.hiding != nil {
		o.hiding.Stop()
		o.hiding = nil
	}
	if state != bridge.Idle {
		o.show(o.height)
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
