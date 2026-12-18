//go:build gtk3

package main

/*
#cgo pkg-config: gtk+-3.0 x11
void vox_grab_esc(int on);
*/
import "C"

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// escGrab makes Esc cancel a dictation while one records, as the overlay's
// "Cancel Esc" says: the overlay never takes focus, so Esc is grabbed on the
// X root window, only while recording, and let go right after.
type escGrab struct {
	mu sync.Mutex
	on bool
}

var escPressed func()

//export voxEscPressed
func voxEscPressed() {
	if escPressed != nil {
		go escPressed() // off the GTK thread: the cancel runs the controller
	}
}

func (g *escGrab) set(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if on == g.on {
		return
	}
	g.on = on
	flag := C.int(0)
	if on {
		flag = 1
	}
	application.InvokeSync(func() { C.vox_grab_esc(flag) })
}
