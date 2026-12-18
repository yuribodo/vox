//go:build gtk3

package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuribodo/vox/desktop/bridge"
)

func TestOverlayHidesAfterExitUnlessADictationStarts(t *testing.T) {
	var shown, hidden atomic.Int32
	o := &overlay{show: func() { shown.Add(1) }, hide: func() { hidden.Add(1) }, exit: 20 * time.Millisecond}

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
