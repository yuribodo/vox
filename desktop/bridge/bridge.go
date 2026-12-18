// Package bridge exposes the Vox engine to the desktop UI.
//
// It changes no engine behaviour: it reads the files the desktop controller
// already writes and acts through the same scripts the shortcuts run, so the
// safety invariants in docs/architecture.md (controller lock, captured
// destination, no automatic Enter, clipboard restore, 0600 files) still hold.
//
// Use it as:
//
//	b := bridge.New(scriptsDir) // scriptsDir holds vox-desktop-toggle.sh and its helpers
//	snap := b.Snapshot()        // the full state, for the first render
//	go b.Run(ctx, emit)         // then every change, about 30 times a second
//	b.Toggle()                  // actions; their effect arrives as events
//
// Event payloads mirror desktop/frontend/src/vox/types.ts where the engine
// has the data; see the type comments for where it does not.
//
// Nothing here logs: errors carry no transcript text.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// State is the UI dictation state (DictationState in types.ts).
type State string

const (
	Idle         State = "idle"
	Listening    State = "listening"
	Transcribing State = "transcribing"
	Pasted       State = "pasted"
	Error        State = "error"
)

// Event names passed to Run's emit.
const (
	EventState   = "state"   // Data: StateEvent
	EventLevel   = "level"   // Data: float64, microphone level 0..1 while listening, then one 0
	EventHistory = "history" // Data: []Transcript, newest first
	EventConfig  = "config"  // Data: map[string]string, the VOX_* keys of ~/.config/vox/env
	EventMic     = "mic"     // Data: MicEvent
	// Data: Dictionary, the vocabulary and replacements files
	EventDictionary = "dictionary"
	// Data: string, what the warm whisper-server has heard of this take so
	// far (desktop-partial.json); kept while transcribing, "" otherwise
	EventLive = "live"
)

type Event struct {
	Name string
	Data any
}

type StateEvent struct {
	State     State  `json:"state"`
	StartedAt int64  `json:"startedAt"` // epoch ms when the state began; 0 for idle
	Error     string `json:"error,omitempty"`
}

type Mic struct {
	ID   string `json:"id"` // PipeWire node ID
	Name string `json:"name"`
}

type MicEvent struct {
	MicID string `json:"micId"` // the default source, which the next dictation records from
	Mics  []Mic  `json:"mics"`
}

type Segment struct {
	K string `json:"k"`
	T string `json:"t"`
}

// Transcript has the shape of Transcript in types.ts. vox_history.py stores
// only id, timestamp and text, so App, Mic and Seconds are empty and
// Segments is the whole text kept.
type Transcript struct {
	ID       string    `json:"id"`
	At       string    `json:"at"`
	App      string    `json:"app"`
	Mic      string    `json:"mic"`
	Seconds  int       `json:"seconds"`
	Segments []Segment `json:"segments"`
}

// Snapshot is the part of VoxSnapshot the engine owns. Settings are the raw
// VOX_* keys (Config) rather than the UI's Settings object.
type Snapshot struct {
	StateEvent
	MicEvent
	Dictionary
	History []Transcript      `json:"history"`
	Config  map[string]string `json:"config"`
	Live    string            `json:"live"`
}

// A done or error status is shown this long, then the UI is idle again.
const settle = 5 * time.Second

type Bridge struct {
	scripts    string
	runtimeDir string
	now        func() time.Time

	mu    sync.Mutex
	snap  Snapshot
	level float64

	writeMu sync.Mutex // serializes writes to the env and dictionary files

	envStamp, historyStamp, sourceStamp, vocabularyStamp, replacementsStamp stamp

	appLock *os.File // kept open: closing it releases the lock

	// The process owning the active X11 window: 0 if the window names none,
	// -1 if no window is active.
	activeWindowPID func() int
}

// New reads the current engine state. scriptsDir is the repository's scripts
// directory.
func New(scriptsDir string) *Bridge {
	b := &Bridge{scripts: scriptsDir, runtimeDir: runtimeDir(), now: time.Now, activeWindowPID: activeWindowPID}
	b.poll(context.Background(), func(Event) {}) // the first poll only fills the snapshot; nobody listens yet
	return b
}

// AppLock is held by the running app. With VOX_UI=app the controller skips
// the GTK Flow Bar only while this lock is taken, so a crashed or closed app
// never leaves a dictation without feedback.
const AppLock = "desktop-app.lock"

// Announce takes AppLock for the life of the process. It blocks while another
// holder (the controller's brief check, or another app) has it.
func (b *Bridge) Announce() error {
	if err := os.MkdirAll(b.runtimeDir, 0o700); err != nil {
		return err
	}
	// The same checks the controller makes before it trusts the directory.
	info, err := os.Lstat(b.runtimeDir)
	if err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || int(st.Uid) != os.Getuid() {
		return errors.New("runtime path is not a directory of the current user")
	}
	f, err := os.OpenFile(filepath.Join(b.runtimeDir, AppLock), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return err
	}
	b.mu.Lock()
	b.appLock = f
	b.mu.Unlock()
	return nil
}

func (b *Bridge) Snapshot() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snap
}

// Run calls emit, on Run's goroutine, for every change until ctx ends.
func (b *Bridge) Run(ctx context.Context, emit func(Event)) {
	ticker := time.NewTicker(time.Second / 30)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.poll(ctx, emit)
		}
	}
}

// Toggle starts or finishes a dictation, as the Super+V shortcut does. The
// controller pastes into the window that is active when recording starts.
func (b *Bridge) Toggle() error { return b.controller() }

// ToggleAway is Toggle for a press inside the app. A dictation started
// while one of the app's own windows is active would paste into it, so
// hide (the main window) goes first and the take starts only once another
// window is active, which then receives the text.
func (b *Bridge) ToggleAway(hide func()) error {
	if s := b.Snapshot().State; s != Listening && s != Transcribing {
		if err := b.leaveApp(hide); err != nil {
			return err
		}
	}
	return b.controller()
}

// PasteAgain pastes the history entry with this id into the window that is
// active once the app's own window is out of the way, as ToggleAway does.
func (b *Bridge) PasteAgain(id string, hide func()) error {
	if !historyID.MatchString(id) {
		return errors.New("invalid history id")
	}
	if err := b.leaveApp(hide); err != nil {
		return err
	}
	return b.controller("--paste-last", id)
}

// leaveApp hides the app's window when it is the active one and waits for
// another window to become active. Right after the hide the window manager
// may have no active window yet, so that waits too.
func (b *Bridge) leaveApp(hide func()) error {
	if b.activeWindowPID() != os.Getpid() {
		return nil
	}
	hide()
	for deadline := time.Now().Add(time.Second); ; time.Sleep(20 * time.Millisecond) {
		if pid := b.activeWindowPID(); pid != os.Getpid() && pid != -1 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("no other window to paste into")
		}
	}
}

// activeWindowPID asks xdotool, which the controller already uses to capture
// the destination, for the process of the active window.
func activeWindowPID() int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// Like capture_desktop_target in vox-desktop-toggle.sh: no window id, no destination.
	xdotool, err := systemTool("xdotool")
	if err != nil {
		return -1
	}
	window, err := exec.CommandContext(ctx, xdotool, "getactivewindow").Output()
	id := strings.TrimSpace(string(window))
	if _, convErr := strconv.ParseUint(id, 10, 64); err != nil || convErr != nil {
		return -1
	}
	out, err := exec.CommandContext(ctx, xdotool, "getwindowpid", id).Output()
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return pid
}

// PasteLast pastes the newest history entry into the active window.
func (b *Bridge) PasteLast() error { return b.controller("--paste-last") }

// Cancel discards the current recording without transcribing it.
func (b *Bridge) Cancel() error { return b.controller("--cancel") }

var micID = regexp.MustCompile(`^[0-9]+$`)

// SetMic makes the source the default; a recording in progress restarts on it.
func (b *Bridge) SetMic(id string) error {
	if !micID.MatchString(id) {
		return errors.New("invalid microphone id")
	}
	return b.controller("--select-source", id)
}

var historyID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (b *Bridge) DeleteHistory(ctx context.Context, id string) error {
	if !historyID.MatchString(id) {
		return errors.New("invalid history id")
	}
	path := historyFile(b.Snapshot().Config)
	if path == "" {
		return errors.New("history is disabled")
	}
	return deleteHistoryEntry(path, id)
}

func (b *Bridge) ClearHistory(ctx context.Context) error {
	path := historyFile(b.Snapshot().Config)
	if path == "" {
		return nil
	}
	return clearHistoryFile(path)
}

// SetConfig writes key=value to ~/.config/vox/env, keeping every other line.
// The controller reads it on the next press.
func (b *Bridge) SetConfig(key, value string) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return writeEnv(envFile(), key, &value)
}

// UnsetConfig removes key from ~/.config/vox/env.
func (b *Bridge) UnsetConfig(key string) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return writeEnv(envFile(), key, nil)
}

func (b *Bridge) poll(ctx context.Context, emit func(Event)) {
	if b.envStamp.update(envFile()) {
		config := readEnv(envFile())
		b.set(func(s *Snapshot) { s.Config = config })
		emit(Event{EventConfig, config})
		b.historyStamp = stamp{} // VOX_HISTORY may have changed
	}
	historyPath := historyFile(b.Snapshot().Config)
	if b.historyStamp.update(historyPath) {
		if history, err := b.readHistory(ctx, historyPath); err == nil {
			b.set(func(s *Snapshot) { s.History = history })
			emit(Event{EventHistory, history})
		}
	}
	if b.sourceStamp.update(filepath.Join(b.runtimeDir, "desktop-source.json")) {
		if mics, err := b.readMics(ctx); err == nil {
			b.set(func(s *Snapshot) { s.MicEvent = mics })
			emit(Event{EventMic, mics})
		}
	}

	vocabulary := b.vocabularyStamp.update(vocabularyFile())
	if b.replacementsStamp.update(replacementsFile()) || vocabulary {
		d := readDictionary()
		b.set(func(s *Snapshot) { s.Dictionary = d })
		emit(Event{EventDictionary, d})
	}

	state, rec := b.readState()
	if state != b.Snapshot().StateEvent {
		b.set(func(s *Snapshot) { s.StateEvent = state })
		emit(Event{EventState, state})
	}
	live := ""
	switch state.State {
	case Listening:
		live = b.readLive(rec.StartedAt)
	case Transcribing:
		live = b.Snapshot().Live // the partial is gone once the recorder stops
	}
	if live != b.Snapshot().Live {
		b.set(func(s *Snapshot) { s.Live = live })
		emit(Event{EventLive, live})
	}
	level := 0.0
	if state.State == Listening {
		level = wavLevel(b.runtimeDir, rec.AudioPath)
	}
	b.mu.Lock()
	changed := level != 0 || b.level != 0
	b.level = level
	b.mu.Unlock()
	if changed {
		emit(Event{EventLevel, level})
	}
}

func (b *Bridge) set(change func(*Snapshot)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.snap)
}

type status struct {
	State     string `json:"state"`
	Message   string `json:"message"`
	UpdatedAt string `json:"updated_at"`
}

type recording struct {
	AudioPath string    `json:"audio_path"`
	StartedAt time.Time `json:"started_at"`
}

// readState maps desktop-status.json and recording.json to the UI state and
// returns the recording, if any.
func (b *Bridge) readState() (StateEvent, recording) {
	var st status
	readJSON(filepath.Join(b.runtimeDir, "desktop-status.json"), &st)
	var rec recording
	recorded := readJSON(filepath.Join(b.runtimeDir, "recording.json"), &rec) == nil
	at, _ := time.Parse(time.RFC3339, st.UpdatedAt)
	fresh := b.now().Sub(at) < settle

	switch {
	case st.State == "processing":
		return StateEvent{State: Transcribing, StartedAt: at.UnixMilli()}, rec
	case recorded:
		// recording.json also covers tmux dictations, which write no status.
		if !rec.StartedAt.IsZero() {
			at = rec.StartedAt
		}
		return StateEvent{State: Listening, StartedAt: at.UnixMilli()}, rec
	case st.State == "starting":
		return StateEvent{State: Listening, StartedAt: at.UnixMilli()}, rec
	case st.State == "done" && fresh:
		return StateEvent{State: Pasted, StartedAt: at.UnixMilli()}, rec
	case st.State == "error" && fresh:
		return StateEvent{State: Error, StartedAt: at.UnixMilli(), Error: english(st.Message)}, rec
	}
	return StateEvent{State: Idle}, rec
}

// controllerErrors are vox-desktop-toggle.sh's error texts, written in
// Portuguese for the GTK Flow Bar; the app's UI is in English.
var controllerErrors = map[string]string{
	"Nenhuma fala detectada":                          "No speech detected. Nothing was pasted.",
	"Falha ao transcrever — áudio preservado":         "Transcription failed. The audio was kept.",
	"Não consegui usar a gravação":                    "The recording could not be used.",
	"Não consegui preparar o texto":                   "The text could not be prepared.",
	"Compile o Vox primeiro: make build":              "Build Vox first: make build",
	"Foque um campo de texto e tente de novo":         "Focus a text field and try again.",
	"Histórico desativado":                            "History is off.",
	"Histórico ilegível":                              "History could not be read.",
	"Microfone não está mais disponível":              "That microphone is no longer available.",
	"Não consegui cancelar a gravação":                "The recording could not be cancelled.",
	"Não consegui colar":                              "Could not paste.",
	"Não consegui iniciar o novo microfone":           "Could not start the new microphone.",
	"Não consegui trocar o microfone":                 "Could not switch the microphone.",
	"Nenhum microfone disponível":                     "No microphone available.",
	"Nenhum texto salvo":                              "Nothing saved to paste.",
	"Texto preservado: destino da janela foi perdido": "Text kept: the window it was for is gone.",
	"Texto preservado: não foi possível colar":        "Text kept: it could not be pasted.",
}

func english(message string) string {
	if en, ok := controllerErrors[message]; ok {
		return en
	}
	return message
}

// readLive returns the text of desktop-partial.json, which the warm
// supervisor writes 0600 as {"started_at", "text"}, only when it belongs to
// the take that started at started.
func (b *Bridge) readLive(started time.Time) string {
	data, err := readPrivate(filepath.Join(b.runtimeDir, "desktop-partial.json"), 64*1024)
	var partial struct {
		StartedAt time.Time `json:"started_at"`
		Text      string    `json:"text"`
	}
	if err != nil || started.IsZero() || json.Unmarshal(data, &partial) != nil || !partial.StartedAt.Equal(started) {
		return ""
	}
	return partial.Text
}

func (b *Bridge) readHistory(ctx context.Context, path string) ([]Transcript, error) {
	history := []Transcript{}
	if path == "" {
		return history, nil // disabled by VOX_HISTORY=0
	}
	if info, err := os.Lstat(filepath.Dir(path)); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("refusing symlink history directory")
	}
	entries, err := readHistoryFile(path)
	if err != nil {
		return nil, err
	}
	for i := len(entries) - 1; i >= 0; i-- { // newest first, like vox_history.py list
		e := entries[i]
		history = append(history, Transcript{ID: e.ID, At: e.Timestamp, Segments: []Segment{{K: "keep", T: e.Text}}})
	}
	return history, nil
}

func (b *Bridge) readMics(ctx context.Context) (MicEvent, error) {
	out, err := b.python(ctx, "vox_audio_sources.py", "list")
	if err != nil {
		return MicEvent{}, err
	}
	var list struct {
		Sources []struct {
			ID          int    `json:"id"`
			Description string `json:"description"`
			Default     bool   `json:"default"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return MicEvent{}, errors.New("vox_audio_sources.py list: unexpected output")
	}
	mics := MicEvent{Mics: []Mic{}}
	for _, s := range list.Sources {
		id := strconv.Itoa(s.ID)
		mics.Mics = append(mics.Mics, Mic{ID: id, Name: s.Description})
		if s.Default {
			mics.MicID = id
		}
	}
	return mics, nil
}

// controller runs vox-desktop-toggle.sh. It exits 0 without acting when
// another press holds the controller lock. It is not tied to a context: a
// kill mid-dictation would skip the paste and leave the status "processing".
// It reads ~/.config/vox/env itself, so it gets no copy of Config, which
// could be a poll older than the file.
func (b *Bridge) controller(args ...string) error {
	cmd := exec.Command(filepath.Join(b.scripts, "vox-desktop-toggle.sh"), args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("vox-desktop-toggle.sh %v: %w", args, err)
	}
	return nil
}

// python runs a helper script with a python3 from a fixed, root-owned system
// directory, never one found through PATH, where a writable directory such
// as ~/.local/bin could put another program in its place.
func (b *Bridge) python(ctx context.Context, script string, args ...string) ([]byte, error) {
	interpreter, err := systemTool("python3")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, interpreter, append([]string{filepath.Join(b.scripts, script)}, args...)...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", script, args[0], err)
	}
	return out, nil
}

// systemTool returns name from /usr/bin or /usr/local/bin when the file (after
// symlinks) and its directory are root-owned and not writable by group or
// others; never a copy found through PATH.
func systemTool(name string) (string, error) {
	for _, dir := range []string{"/usr/bin", "/usr/local/bin"} {
		real, err := filepath.EvalSymlinks(filepath.Join(dir, name))
		if err == nil && rootOnly(real) && rootOnly(filepath.Dir(real)) {
			return real, nil
		}
	}
	return "", fmt.Errorf("no trusted %s in /usr/bin or /usr/local/bin", name)
}

func rootOnly(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && info.Mode().Perm()&0o022 == 0
}
