package warm

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testToken = "0123456789abcdef0123456789abcdef"

// holdLock stands in for a live supervisor until the test ends.
func holdLock(t *testing.T, dir string) {
	t.Helper()
	lock, err := os.OpenFile(lockPath(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
}

// TestHelperSupervisor is a stand-in supervisor process: it holds warm.lock
// until it is killed. It runs only when started by TestStopEndsSupervisor.
func TestHelperSupervisor(t *testing.T) {
	dir := os.Getenv("VOX_TEST_SUPERVISOR_DIR")
	if dir == "" {
		t.Skip("helper process")
	}
	lock, err := os.OpenFile(lockPath(dir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		os.Exit(1)
	}
	_ = writeState(dir, State{PID: os.Getpid(), Ready: true, Port: 1, Token: testToken})
	time.Sleep(time.Minute)
	os.Exit(0)
}

func TestStopEndsSupervisor(t *testing.T) {
	dir := t.TempDir()
	Stop(context.Background(), dir, time.Second) // nothing running: a no-op
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSupervisor$")
	cmd.Env = append(os.Environ(), "VOX_TEST_SUPERVISOR_DIR="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-exited })
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, ok := read(dir); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper supervisor did not start")
		}
	}
	Stop(context.Background(), dir, 5*time.Second)
	if alive(dir) {
		t.Fatal("Stop must wait until the supervisor has exited")
	}
}

func TestReadyIgnoresMissingAndDeadSupervisors(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Ready(context.Background(), dir, time.Second); ok {
		t.Fatal("no state must not be ready")
	}
	// A crashed supervisor's PID may now belong to any live process, such as
	// this test; only the lock it held shows that it still runs.
	if err := writeState(dir, State{PID: os.Getpid(), Ready: true, Port: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, ok := Ready(context.Background(), dir, time.Second); ok || time.Since(started) > 500*time.Millisecond {
		t.Fatal("a dead supervisor must be rejected without waiting")
	}
	if err := os.WriteFile(lockPath(dir), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Ready(context.Background(), dir, 0); ok {
		t.Fatal("an unlocked warm.lock must not count as a live supervisor")
	}
	holdLock(t, dir)
	if _, ok := Ready(context.Background(), dir, 0); !ok {
		t.Fatal("a locked supervisor must be ready")
	}
}

func TestReadyWaitsForLoadingSupervisorAndTouches(t *testing.T) {
	dir := t.TempDir()
	holdLock(t, dir)
	if err := writeState(dir, State{PID: os.Getpid(), Port: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = writeState(dir, State{PID: os.Getpid(), Ready: true, Port: 1, Token: testToken})
	}()
	state, ok := Ready(context.Background(), dir, 2*time.Second)
	if !ok || state.WhisperURL() != "http://127.0.0.1:1/"+testToken {
		t.Fatalf("state=%+v ok=%v", state, ok)
	}
	if _, err := os.Stat(usedPath(dir)); err != nil {
		t.Fatal("Ready must record use for the idle timer")
	}
	if err := writeState(dir, State{PID: os.Getpid(), Port: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Ready(context.Background(), dir, 0); ok {
		t.Fatal("a loading supervisor with no wait must fall back")
	}
}

func TestReadyRejectsTamperedState(t *testing.T) {
	dir := t.TempDir()
	holdLock(t, dir)
	valid := State{PID: os.Getpid(), Ready: true, Port: 8080, Token: testToken, LLMSocket: filepath.Join(dir, "llm.sock")}
	if err := writeState(dir, valid); err != nil {
		t.Fatal(err)
	}
	if state, ok := Ready(context.Background(), dir, 0); !ok || state.LLMSocket != valid.LLMSocket {
		t.Fatalf("valid state rejected: %+v", state)
	}
	tampered := map[string]string{
		"old whisper_url": `{"pid":%d,"ready":true,"whisper_url":"http://evil.example/x"}`,
		"token path":      `{"pid":%d,"ready":true,"port":8080,"token":"../../load?x=0123456789abcdef0"}`,
		"short token":     `{"pid":%d,"ready":true,"port":8080,"token":"abc"}`,
		"port":            `{"pid":%d,"ready":true,"port":70000,"token":"` + testToken + `"}`,
		"socket":          `{"pid":%d,"ready":true,"port":8080,"token":"` + testToken + `","llm_socket":"/tmp/other.sock"}`,
	}
	for name, format := range tampered {
		data := strings.Replace(format, "%d", strconv.Itoa(os.Getpid()), 1)
		if err := os.WriteFile(statePath(dir), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := Ready(context.Background(), dir, 0); ok {
			t.Errorf("%s: tampered state accepted", name)
		}
	}
	if err := writeState(dir, valid); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(statePath(dir), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := Ready(context.Background(), dir, 0); ok {
		t.Error("a non-private warm.json must be rejected")
	}
	if err := os.Remove(statePath(dir)); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "warm.json")
	if err := writeState(filepath.Dir(other), valid); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, statePath(dir)); err != nil {
		t.Fatal(err)
	}
	if _, ok := Ready(context.Background(), dir, 0); ok {
		t.Error("a symlinked warm.json must be rejected")
	}
}

func TestRuntimeDirMustBePrivate(t *testing.T) {
	real := t.TempDir()
	if err := writeState(real, State{PID: os.Getpid(), Ready: true, Port: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "vox")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, ok := Ready(context.Background(), link, 0); ok {
		t.Error("Ready must reject a symlinked runtime directory")
	}
	if err := Start(link, "/nonexistent/vox"); err == nil {
		t.Error("Start must reject a symlinked runtime directory")
	}
	if err := Serve(context.Background(), Config{Dir: link}); err == nil {
		t.Error("Serve must reject a symlinked runtime directory")
	}
	// A directory owned by another user is never accepted.
	foreign := "/"
	if os.Getuid() == 0 {
		foreign = filepath.Join(t.TempDir(), "vox")
		if err := os.Mkdir(foreign, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(foreign, 65534, 65534); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := Ready(context.Background(), foreign, 0); ok {
		t.Error("Ready must reject a foreign runtime directory")
	}
	if err := Start(foreign, "/nonexistent/vox"); err == nil {
		t.Error("Start must reject a foreign runtime directory")
	}
	if err := Serve(context.Background(), Config{Dir: foreign}); err == nil {
		t.Error("Serve must reject a foreign runtime directory")
	}
}

func TestServeRequiresWhisperServer(t *testing.T) {
	config := Config{Dir: t.TempDir(), WhisperServer: filepath.Join(t.TempDir(), "whisper-server")}
	err := config.Check()
	if err == nil || !strings.Contains(err.Error(), "make fetch-whisper") {
		t.Fatalf("Check = %v", err)
	}
	if err := Serve(context.Background(), config); err == nil || !strings.Contains(err.Error(), "make fetch-whisper") {
		t.Fatalf("Serve = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(config.Dir, "warm.lock")); err == nil {
		t.Error("Serve must not start a supervisor without whisper-server")
	}
}

func TestWhisperArgsPassThreads(t *testing.T) {
	cfg := Config{WhisperModel: "m.bin", VADModel: "vad.bin", Language: "en", Threads: 6}
	got := strings.Join(whisperArgs(cfg, 4242, "/tok", "/pub"), " ")
	want := "-m m.bin --vad -vm vad.bin -l en -t 6 --host 127.0.0.1 --port 4242 --request-path /tok --public /pub"
	if got != want {
		t.Fatalf("argv = %q, want %q", got, want)
	}
	cfg.Threads = 0
	if got := whisperArgs(cfg, 4242, "/tok", "/pub"); slices.Contains(got, "-t") {
		t.Fatalf("argv with no thread count = %q", got)
	}
}
