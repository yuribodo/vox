//go:build gtk3

package main

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuribodo/vox/desktop/bridge"
)

func TestOverlayHidesAfterExitUnlessADictationStarts(t *testing.T) {
	var shown, hidden atomic.Int32
	o := &overlay{show: func(int) { shown.Add(1) }, hide: func() { hidden.Add(1) }, exit: 20 * time.Millisecond}

	o.update(bridge.Listening)
	o.update(bridge.Idle)
	o.update(bridge.Listening) // a new take within the exit animation keeps it up
	time.Sleep(60 * time.Millisecond)
	if shown.Load() != 2 || hidden.Load() != 0 {
		t.Fatalf("shown %d, hidden %d; want 2, 0", shown.Load(), hidden.Load())
	}

	o.update(bridge.Idle)
	time.Sleep(60 * time.Millisecond)
	if hidden.Load() != 1 {
		t.Fatalf("hidden %d; want 1", hidden.Load())
	}
}

func TestOverlayFitsTheCard(t *testing.T) {
	var sizes []int
	o := &overlay{show: func(h int) { sizes = append(sizes, -h) }, resize: func(h int) { sizes = append(sizes, h) }, hide: func() {}, height: overlayFirst}
	o.fit(200)
	o.fit(200) // unchanged: no resize
	o.fit(5000)
	o.update(bridge.Listening)
	if want := []int{200, overlayHeight, -overlayHeight}; fmt.Sprint(sizes) != fmt.Sprint(want) {
		t.Fatalf("sizes %v, want %v", sizes, want)
	}
}

func TestOverlayOnlyWithVoxUIApp(t *testing.T) {
	snap := func(ui string) bridge.Snapshot {
		s := bridge.Snapshot{Config: map[string]string{}}
		s.State = bridge.Listening
		if ui != "" {
			s.Config["VOX_UI"] = ui
		}
		return s
	}
	if got := overlayState(snap("app")); got != bridge.Listening {
		t.Fatalf("VOX_UI=app in the env file: %v", got)
	}
	if got := overlayState(snap("")); got != bridge.Idle {
		t.Fatalf("no VOX_UI: the Flow Bar shows it, the overlay must stay idle, got %v", got)
	}
	t.Setenv("VOX_UI", "flowbar") // the environment wins over the file, like load_vox_env
	if got := overlayState(snap("app")); got != bridge.Idle {
		t.Fatalf("VOX_UI from the environment ignored: %v", got)
	}
}
