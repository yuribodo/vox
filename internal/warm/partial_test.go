package warm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuribodo/vox/internal/audio"
	"github.com/yuribodo/vox/internal/toggle"
)

// writeGrowingWAV writes a WAV as pw-record leaves it mid-recording: the
// header still declares no data, and a LIST chunk precedes the samples.
func writeGrowingWAV(t *testing.T, path string, duration time.Duration) {
	t.Helper()
	header := wavHeader(16000, 0)
	list := append([]byte("LIST\x04\x00\x00\x00"), "INFO"...)
	data := append(append(header[:36], list...), header[36:]...)
	samples := make([]byte, int(duration.Seconds()*16000)*2)
	for i := range samples {
		samples[i] = byte(i / 2) // a sample's position, to check which ones were kept
	}
	if err := os.WriteFile(path, append(data, samples...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTailWAVKeepsOnlyTheLastWindow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recording-1.wav")
	writeGrowingWAV(t, path, 20*time.Second)
	wav, err := tailWAV(path, partialWindow)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "tail.wav")
	if err := os.WriteFile(out, wav, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := audio.InspectWAV(out)
	if err != nil || info.Duration != partialWindow {
		t.Fatalf("tail = %+v, %v; want a valid %s WAV", info, err, partialWindow)
	}
	// The first kept sample is the one 5 seconds into the recording.
	if first, want := wav[44], byte(5*16000%256); first != want {
		t.Fatalf("first kept sample byte = %d, want %d", first, want)
	}

	writeGrowingWAV(t, path, 300*time.Millisecond)
	if _, err := tailWAV(path, partialWindow); err == nil {
		t.Fatal("tailWAV accepted less audio than partialMinimum")
	}
}

func TestPublishPartialsWhileRecordingOnly(t *testing.T) {
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "recording-1.wav")
	writeGrowingWAV(t, audioPath, 2*time.Second)

	var inFlight, overlapped, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inFlight.Add(1) > 1 {
			overlapped.Store(1)
		}
		defer inFlight.Add(-1)
		requests.Add(1)
		file, _, err := r.FormFile("file")
		if r.URL.Path != "/token/inference" || err != nil || r.FormValue("beam_size") != "" || r.FormValue("temperature_inc") != "0" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		data, _ := io.ReadAll(file)
		if len(data) != 44+2*16000*2 {
			http.Error(w, "unexpected audio", http.StatusBadRequest)
			return
		}
		time.Sleep(30 * time.Millisecond) // longer than a tick: passes must not overlap
		_, _ = w.Write([]byte(`{"text":" hello\nworld "}`))
	}))
	defer server.Close()

	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var mu sync.Mutex
	recording := true
	active := func(string) (toggle.State, bool) {
		mu.Lock()
		defer mu.Unlock()
		return toggle.State{AudioPath: audioPath, StartedAt: started}, recording
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		publishPartials(ctx, dir, server.URL+"/token", 10*time.Millisecond, active)
	}()
	defer func() { cancel(); <-done }()

	waitFor(t, func() bool { _, err := os.Stat(partialPath(dir)); return err == nil })
	info, err := os.Stat(partialPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("partial file = %v, %v; want mode 0600", info, err)
	}
	data, err := os.ReadFile(partialPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	var partial Partial
	if err := json.Unmarshal(data, &partial); err != nil || partial.Text != "hello world" || !partial.StartedAt.Equal(started) {
		t.Fatalf("partial = %+v, %v", partial, err)
	}

	mu.Lock()
	recording = false
	mu.Unlock()
	waitFor(t, func() bool { _, err := os.Stat(partialPath(dir)); return os.IsNotExist(err) })
	before := requests.Load()
	time.Sleep(60 * time.Millisecond)
	if requests.Load() > before+1 {
		t.Fatal("partials kept running after the recording stopped")
	}
	if overlapped.Load() != 0 {
		t.Fatal("two partial passes ran at once")
	}
}

func TestPublishPartialsRemovesFileOnExit(t *testing.T) {
	dir := t.TempDir()
	if err := writePrivate(partialPath(dir), Partial{Text: "left over"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	publishPartials(ctx, dir, "http://127.0.0.1:1/token", time.Hour, func(string) (toggle.State, bool) { return toggle.State{}, false })
	if _, err := os.Stat(partialPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("partial file survived the publisher: %v", err)
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 5 seconds")
		}
	}
}
