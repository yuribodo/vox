package bridge

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeEngine points every XDG directory at a temp dir and fills a scripts
// directory with the real vox_history.py and fake controller/sources helpers.
func fakeEngine(t *testing.T) (scripts, runtime string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	os.Unsetenv("VOX_HISTORY")
	os.Unsetenv("VOX_LANGUAGE")

	scripts = filepath.Join(root, "scripts")
	runtime = filepath.Join(root, "vox")
	must(t, os.MkdirAll(scripts, 0o700))
	must(t, os.MkdirAll(runtime, 0o700))
	history, err := filepath.Abs("../../scripts/vox_history.py")
	must(t, err)
	must(t, os.Symlink(history, filepath.Join(scripts, "vox_history.py")))
	write(t, filepath.Join(scripts, "vox_audio_sources.py"),
		`print('{"default":"b","sources":[{"id":41,"name":"a","description":"Built-in","default":false},{"id":42,"name":"b","description":"USB mic","default":true}]}')`)
	controller := filepath.Join(scripts, "vox-desktop-toggle.sh")
	write(t, controller, "#!/bin/sh\necho \"$@\" >> \"$XDG_RUNTIME_DIR/controller-args\"\n")
	must(t, os.Chmod(controller, 0o700))
	return scripts, runtime
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(content), 0o600))
}

func needPython(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
}

func collect(b *Bridge) map[string][]any {
	events := map[string][]any{}
	b.poll(context.Background(), func(e Event) { events[e.Name] = append(events[e.Name], e.Data) })
	return events
}

func TestStateFollowsRuntimeFiles(t *testing.T) {
	needPython(t)
	scripts, runtime := fakeEngine(t)
	now := time.Date(2026, 12, 17, 10, 0, 10, 0, time.UTC)
	b := New(scripts)
	b.now = func() time.Time { return now }

	statusAt := func(state, message string, at time.Time) {
		write(t, filepath.Join(runtime, "desktop-status.json"),
			`{"state":"`+state+`","message":"`+message+`","updated_at":"`+at.Format(time.RFC3339)+`"}`)
	}
	started := now.Add(-3 * time.Second)
	cases := []struct {
		name  string
		setup func()
		want  StateEvent
	}{
		{"connecting", func() { statusAt("starting", "", now) }, StateEvent{State: Listening, StartedAt: now.UnixMilli()}},
		{"recording", func() {
			statusAt("recording", "", now)
			write(t, filepath.Join(runtime, "recording.json"), `{"audio_path":"`+runtime+`/r.wav","started_at":"`+started.Format(time.RFC3339Nano)+`"}`)
		}, StateEvent{State: Listening, StartedAt: started.UnixMilli()}},
		{"processing", func() { statusAt("processing", "", now) }, StateEvent{State: Transcribing, StartedAt: now.UnixMilli()}},
		{"pasted", func() {
			os.Remove(filepath.Join(runtime, "recording.json"))
			statusAt("done", "", now.Add(-time.Second))
		}, StateEvent{State: Pasted, StartedAt: now.Add(-time.Second).UnixMilli()}},
		{"pasted long ago", func() { statusAt("done", "", now.Add(-time.Minute)) }, StateEvent{State: Idle}},
		{"error", func() { statusAt("error", "Nenhuma fala detectada", now) }, StateEvent{State: Error, StartedAt: now.UnixMilli(), Error: "No speech detected. Nothing was pasted."}},
		{"recording crashed", func() { statusAt("recording", "", now) }, StateEvent{State: Idle}},
		{"cancelled", func() { statusAt("idle", "", now) }, StateEvent{State: Idle}},
	}
	for _, c := range cases {
		c.setup()
		events := collect(b)
		if got := b.Snapshot().StateEvent; got != c.want {
			t.Fatalf("%s: state = %+v, want %+v", c.name, got, c.want)
		}
		if c.name != "cancelled" && len(events[EventState]) != 1 {
			t.Fatalf("%s: state events = %v", c.name, events[EventState])
		}
	}
	if events := collect(b); len(events[EventState]) != 0 {
		t.Fatalf("unchanged state emitted %v", events[EventState])
	}
}

func wav(t *testing.T, path string, sample int16, count int) {
	t.Helper()
	data := make([]byte, 44+2*count)
	for i := range count {
		binary.LittleEndian.PutUint16(data[44+2*i:], uint16(sample))
	}
	write(t, path, string(data))
}

func TestLevelIsLoudnessOfTheWAVTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recording-1.wav")
	wav(t, path, -583, 8000) // -35 dBFS, ordinary speech
	if got := wavLevel(dir, path); math.Abs(got-0.5) > 1e-3 {
		t.Fatalf("level = %v, want 0.5", got)
	}
	wav(t, path, 10, 8000) // -70 dBFS, a quiet room
	if got := wavLevel(dir, path); got != 0 {
		t.Fatalf("quiet level = %v, want 0", got)
	}
	wav(t, path, 32767, 100)
	if got := wavLevel(dir, path); got != 1 {
		t.Fatalf("loud level = %v, want 1", got)
	}
	wav(t, path, 1000, 0)
	if got := wavLevel(dir, path); got != 0 {
		t.Fatalf("header-only level = %v", got)
	}
	if got := wavLevel(t.TempDir(), path); got != 0 {
		t.Fatalf("WAV outside the runtime dir was read: %v", got)
	}
}

func TestLevelEventsWhileListening(t *testing.T) {
	needPython(t)
	scripts, runtime := fakeEngine(t)
	b := New(scripts)
	audio := filepath.Join(runtime, "recording-1.wav")
	wav(t, audio, 583, 2000)
	write(t, filepath.Join(runtime, "recording.json"), `{"audio_path":"`+audio+`","started_at":"2026-12-17T10:00:00Z"}`)
	if got := collect(b)[EventLevel]; len(got) != 1 || math.Abs(got[0].(float64)-0.5) > 1e-3 {
		t.Fatalf("level events = %v", got)
	}
	os.Remove(filepath.Join(runtime, "recording.json"))
	if got := collect(b)[EventLevel]; len(got) != 1 || got[0].(float64) != 0 {
		t.Fatalf("stop level events = %v, want one 0", got)
	}
	if got := collect(b)[EventLevel]; len(got) != 0 {
		t.Fatalf("idle level events = %v", got)
	}
}

func TestSetConfigKeepsOtherLines(t *testing.T) {
	needPython(t)
	scripts, _ := fakeEngine(t)
	path := envFile()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	original := "# my settings\nexport VOX_LANGUAGE=en\nVOX_THREADS=4\nnot a setting\nVOX_LANGUAGE=fr\n"
	must(t, os.WriteFile(path, []byte(original), 0o644))
	b := New(scripts)
	if got := b.Snapshot().Config; got["VOX_LANGUAGE"] != "en" || got["VOX_THREADS"] != "4" || len(got) != 2 {
		t.Fatalf("config = %v", got)
	}

	must(t, b.SetConfig("VOX_LANGUAGE", "pt"))
	must(t, b.SetConfig("VOX_HISTORY", "0"))
	data, err := os.ReadFile(path)
	must(t, err)
	want := "# my settings\nVOX_LANGUAGE=pt\nVOX_THREADS=4\nnot a setting\nVOX_HISTORY=0\n"
	if string(data) != want {
		t.Fatalf("env file =\n%s\nwant\n%s", data, want)
	}
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	events := collect(b)
	if len(events[EventConfig]) != 1 || events[EventConfig][0].(map[string]string)["VOX_LANGUAGE"] != "pt" {
		t.Fatalf("config events = %v", events[EventConfig])
	}

	must(t, b.UnsetConfig("VOX_THREADS"))
	data, err = os.ReadFile(path)
	must(t, err)
	if strings.Contains(string(data), "VOX_THREADS") || !strings.Contains(string(data), "not a setting") {
		t.Fatalf("after unset: %s", data)
	}
	for _, bad := range [][2]string{{"PATH", "/x"}, {"VOX_A", "1\nVOX_B=2"}, {"vox_a", "1"}} {
		if err := b.SetConfig(bad[0], bad[1]); err == nil {
			t.Fatalf("SetConfig(%q, %q) accepted", bad[0], bad[1])
		}
	}
}

func TestReadEnvIgnoresUnsafeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "env")
	write(t, path, "VOX_LANGUAGE=en\n")
	must(t, os.Chmod(path, 0o666))
	if got := readEnv(path); len(got) != 0 {
		t.Fatalf("world-writable env file was read: %v", got)
	}
	if err := writeEnv(path, "VOX_THREADS", nil); err == nil {
		t.Fatal("world-writable env file was rewritten as a trusted one")
	}
}

const (
	oldID = "0123456789abcdef0123456789abcdef"
	newID = "fedcba9876543210fedcba9876543210"
)

func TestHistoryListAndDelete(t *testing.T) {
	needPython(t)
	scripts, _ := fakeEngine(t)
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "vox")
	must(t, os.MkdirAll(dir, 0o700))
	write(t, filepath.Join(dir, "history.jsonl"),
		`{"id":"`+oldID+`","timestamp":"2026-12-16T09:00:00-03:00","text":"first"}`+"\n"+
			`{"id":"`+newID+`","timestamp":"2026-12-17T09:00:00-03:00","text":"second"}`+"\n")
	b := New(scripts)
	history := b.Snapshot().History
	if len(history) != 2 || history[0].ID != newID || history[0].Segments[0].T != "second" || history[0].At != "2026-12-17T09:00:00-03:00" {
		t.Fatalf("history = %+v", history)
	}

	must(t, b.DeleteHistory(context.Background(), oldID))
	events := collect(b)
	if len(events[EventHistory]) != 1 {
		t.Fatalf("history events = %v", events[EventHistory])
	}
	if history := b.Snapshot().History; len(history) != 1 || history[0].ID != newID {
		t.Fatalf("after delete = %+v", history)
	}
	if err := b.DeleteHistory(context.Background(), "--help"); err == nil {
		t.Fatal("bad id accepted")
	}

	must(t, b.ClearHistory(context.Background()))
	collect(b)
	if history := b.Snapshot().History; len(history) != 0 {
		t.Fatalf("after clear = %+v", history)
	}

	// VOX_HISTORY=0 in the env file disables it, as for the controller.
	write(t, filepath.Join(dir, "history.jsonl"), `{"id":"`+newID+`","timestamp":"x","text":"kept"}`+"\n")
	must(t, b.SetConfig("VOX_HISTORY", "0"))
	collect(b)
	if history := b.Snapshot().History; len(history) != 0 {
		t.Fatalf("disabled history = %+v", history)
	}
}

func TestMicsAndActions(t *testing.T) {
	needPython(t)
	scripts, runtime := fakeEngine(t)
	b := New(scripts)
	mics := b.Snapshot().MicEvent
	if mics.MicID != "42" || len(mics.Mics) != 2 || mics.Mics[1] != (Mic{ID: "42", Name: "USB mic"}) {
		t.Fatalf("mics = %+v", mics)
	}

	must(t, b.Toggle())
	must(t, b.PasteLast())
	must(t, b.Cancel())
	must(t, b.PasteAgain("0123456789abcdef0123456789abcdef", func() { t.Error("hid with the app not active") }))
	if err := b.PasteAgain("../x", func() {}); err == nil {
		t.Fatal("bad history id accepted")
	}
	must(t, b.SetMic("41"))
	if err := b.SetMic("41; rm"); err == nil {
		t.Fatal("bad mic id accepted")
	}
	data, err := os.ReadFile(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "controller-args"))
	must(t, err)
	if want := "\n--paste-last\n--cancel\n--paste-last 0123456789abcdef0123456789abcdef\n--select-source 41\n"; string(data) != want {
		t.Fatalf("controller args = %q, want %q", data, want)
	}

	// A new desktop-source.json means the controller switched source.
	write(t, filepath.Join(runtime, "desktop-source.json"), `{}`)
	if got := collect(b)[EventMic]; len(got) != 1 {
		t.Fatalf("mic events = %v", got)
	}
}

func TestAnnounceHoldsAppLock(t *testing.T) {
	_, runtime := fakeEngine(t)
	os.RemoveAll(runtime) // the app may start before any dictation made it
	b := New(t.TempDir())
	must(t, b.Announce())

	info, err := os.Stat(runtime)
	must(t, err)
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("runtime dir mode = %v", info.Mode().Perm())
	}
	f, err := os.Open(filepath.Join(runtime, AppLock))
	must(t, err)
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != syscall.EWOULDBLOCK {
		t.Fatalf("lock not held: %v", err)
	}
}

func TestDictionaryEditsKeepOtherLines(t *testing.T) {
	needPython(t)
	scripts, _ := fakeEngine(t)
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "vox")
	must(t, os.MkdirAll(dir, 0o700))
	write(t, filepath.Join(dir, "vocabulary.txt"), "PipeWire\n\n  whisper.cpp  \n")
	write(t, filepath.Join(dir, "replacements.txt"), "# mine\nwire  plumber => WirePlumber\nbroken line\n")
	b := New(scripts)
	d := b.Snapshot().Dictionary
	if !slices.Equal(d.Vocabulary, []string{"PipeWire", "whisper.cpp"}) || !slices.Equal(d.Replacements, []Replacement{{"wire plumber", "WirePlumber"}}) {
		t.Fatalf("dictionary = %+v", d)
	}

	must(t, b.AddWord("  x  dotool "))
	must(t, b.RemoveWord("PipeWire"))
	must(t, b.AddReplacement(" way  land ", " Wayland "))
	must(t, b.AddReplacement("arrow", "=>"))
	must(t, b.RemoveReplacement("wire plumber"))
	for path, want := range map[string]string{
		"vocabulary.txt":   "\n  whisper.cpp  \nx dotool\n",
		"replacements.txt": "# mine\nbroken line\nway land => Wayland\narrow => =>\n",
	} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		must(t, err)
		if string(data) != want {
			t.Fatalf("%s =\n%q\nwant\n%q", path, data, want)
		}
		if info, err := os.Stat(filepath.Join(dir, path)); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode: %v %v", path, info.Mode(), err)
		}
	}
	events := collect(b)
	if len(events[EventDictionary]) != 1 {
		t.Fatalf("dictionary events = %v", events[EventDictionary])
	}
	d = b.Snapshot().Dictionary
	if !slices.Equal(d.Vocabulary, []string{"whisper.cpp", "x dotool"}) || !slices.Equal(d.Replacements, []Replacement{{"way land", "Wayland"}, {"arrow", "=>"}}) {
		t.Fatalf("dictionary after edits = %+v", d)
	}

	// The same refusals as replacementProblem and the Dictionary screen.
	for _, bad := range [][2]string{{"", "x"}, {"x", " "}, {"a => b", "c"}, {"#hash", "hash"}, {"Way Land", "x"}, {"x", "a\nb"}} {
		if err := b.AddReplacement(bad[0], bad[1]); err == nil {
			t.Fatalf("AddReplacement(%q, %q) accepted", bad[0], bad[1])
		}
	}
	for _, bad := range []string{" ", "WHISPER.CPP"} {
		if err := b.AddWord(bad); err == nil {
			t.Fatalf("AddWord(%q) accepted", bad)
		}
	}
	write(t, filepath.Join(dir, "vocabulary.txt"), strings.Repeat("x", vocabularyLimit))
	if err := b.AddWord("more"); err == nil {
		t.Fatal("vocabulary grew past what the engine reads")
	}
}

func TestDictionaryRefusesUnsafeFile(t *testing.T) {
	needPython(t)
	scripts, _ := fakeEngine(t)
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "vox")
	must(t, os.MkdirAll(dir, 0o700))
	path := filepath.Join(dir, "replacements.txt")
	write(t, path, "a => b\n")
	must(t, os.Chmod(path, 0o666))
	b := New(scripts)
	if got := b.Snapshot().Replacements; len(got) != 0 {
		t.Fatalf("world-writable replacements were read: %v", got)
	}
	if err := b.AddReplacement("c", "d"); err == nil {
		t.Fatal("world-writable replacements file was rewritten as a trusted one")
	}
	must(t, os.Symlink(path, filepath.Join(dir, "vocabulary.txt")))
	if err := b.AddWord("w"); err == nil {
		t.Fatal("symlinked vocabulary file was followed")
	}
}

func TestLiveWordsOnlyForThisTake(t *testing.T) {
	needPython(t)
	scripts, runtime := fakeEngine(t)
	b := New(scripts)
	write(t, filepath.Join(runtime, "recording.json"), `{"audio_path":"`+runtime+`/r.wav","started_at":"2026-12-17T10:00:00.5Z"}`)
	partial := filepath.Join(runtime, "desktop-partial.json")
	write(t, partial, `{"started_at":"2026-12-17T09:00:00Z","text":"an earlier take"}`)
	if got := collect(b)[EventLive]; len(got) != 0 {
		t.Fatalf("earlier take's words emitted: %v", got)
	}
	write(t, partial, `{"started_at":"2026-12-17T10:00:00.500000000Z","text":"hello there"}`)
	if got := collect(b)[EventLive]; len(got) != 1 || got[0] != "hello there" {
		t.Fatalf("live events = %v", got)
	}
	// Stopped: the supervisor removes the partial, the words stay while transcribing.
	os.Remove(partial)
	os.Remove(filepath.Join(runtime, "recording.json"))
	write(t, filepath.Join(runtime, "desktop-status.json"), `{"state":"processing","updated_at":"`+time.Now().Format(time.RFC3339)+`"}`)
	if got := collect(b)[EventLive]; len(got) != 0 || b.Snapshot().Live != "hello there" {
		t.Fatalf("transcribing live = %v %q", got, b.Snapshot().Live)
	}
	write(t, filepath.Join(runtime, "desktop-status.json"), `{"state":"done","updated_at":"`+time.Now().Format(time.RFC3339)+`"}`)
	if got := collect(b)[EventLive]; len(got) != 1 || got[0] != "" {
		t.Fatalf("pasted live events = %v", got)
	}
}

func TestToggleAwayHidesTheAppFirst(t *testing.T) {
	needPython(t)
	scripts, _ := fakeEngine(t)
	b := New(scripts)
	args := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "controller-args")
	active, between := os.Getpid(), 0
	b.activeWindowPID = func() int {
		if between > 0 { // no active window for a moment after the hide
			between--
			if _, err := os.Stat(args); err == nil {
				t.Error("controller ran with no window active")
			}
			return -1
		}
		return active
	}
	hidden := 0
	must(t, b.ToggleAway(func() { hidden++; active, between = 1, 3 }))
	if _, err := os.Stat(args); hidden != 1 || between != 0 || err != nil {
		t.Fatalf("hidden %d times, controller: %v", hidden, err)
	}

	// Another app active: nothing to hide.
	must(t, b.ToggleAway(func() { hidden++ }))
	if hidden != 1 {
		t.Fatal("hid the app while another window was active")
	}

	// Nothing else to activate: no take that would paste into the app.
	os.Remove(args)
	active = os.Getpid()
	if err := b.ToggleAway(func() {}); err == nil {
		t.Fatal("started a take with the app still active")
	}
	if _, err := os.Stat(args); err == nil {
		t.Fatal("controller ran")
	}
}
