package warm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeServer is a stand-in whisper-server: it records its PID and a
// grandchild's PID, then serves /<token>/health until it is killed.
const fakeServer = `#!/usr/bin/env python3
import http.server, os, signal, subprocess, sys
args = sys.argv[1:]
port, prefix = int(args[args.index("--port") + 1]), args[args.index("--request-path") + 1]
if os.environ["FAKE_MODE"] == "exit":
    sys.exit(3)
if os.environ["FAKE_MODE"] == "stubborn":
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
# In "orphan" mode only the grandchild ignores SIGTERM and outlives the leader.
ignore = (lambda: signal.signal(signal.SIGTERM, signal.SIG_IGN)) if os.environ["FAKE_MODE"] == "orphan" else None
grandchild = subprocess.Popen(["sleep", "1000"], preexec_fn=ignore)
with open(os.environ["FAKE_PIDS"], "w") as f:
    f.write("%d %d" % (os.getpid(), grandchild.pid))
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200 if self.path == prefix + "/health" else 404)
        self.end_headers()
    def log_message(self, *args):
        pass
http.server.HTTPServer(("127.0.0.1", port), Handler).serve_forever()
`

func fakeConfig(t *testing.T, mode string) (Config, string) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is required for the fake whisper-server")
	}
	bin := t.TempDir()
	server := filepath.Join(bin, "whisper-server")
	if err := os.WriteFile(server, []byte(fakeServer), 0o700); err != nil {
		t.Fatal(err)
	}
	pids := filepath.Join(bin, "pids")
	t.Setenv("FAKE_MODE", mode)
	t.Setenv("FAKE_PIDS", pids)
	return Config{Dir: t.TempDir(), WhisperServer: server, Language: "en", Idle: time.Hour}, pids
}

// gone reports whether pid has exited (a zombie awaiting its new parent counts).
func gone(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	return len(fields) > 0 && fields[0] == "Z"
}

func serveUntilReadyThenCancel(t *testing.T, config Config, pids string) []int {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- Serve(ctx, config) }()
	// Ready returns at once until the supervisor has written its state.
	var state State
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var ok bool
		if state, ok = Ready(context.Background(), config.Dir, time.Second); ok {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("supervisor never became ready: %v", <-result)
		}
	}
	if state.WhisperURL() != "http://127.0.0.1:"+strconv.Itoa(state.Port)+"/"+state.Token || state.LLMSocket != "" {
		t.Fatalf("state = %+v", state)
	}
	data, err := os.ReadFile(pids)
	if err != nil {
		t.Fatal(err)
	}
	var children []int
	for _, field := range strings.Fields(string(data)) {
		pid, _ := strconv.Atoi(field)
		children = append(children, pid)
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("Serve: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Serve did not return after cancellation")
	}
	return children
}

func assertStopped(t *testing.T, config Config, pids []int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for _, pid := range pids {
		for !gone(pid) {
			if time.Now().After(deadline) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("process %d survived the supervisor", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if _, err := os.Lstat(statePath(config.Dir)); err == nil {
		t.Error("warm.json must be removed on exit")
	}
}

func TestServeStopsServerGroupOnCancel(t *testing.T) {
	config, pids := fakeConfig(t, "serve")
	// A manual "vox warm" that loads clears an earlier failure.
	recordFailure(config.Dir, errors.New("earlier failure"), true)
	assertStopped(t, config, serveUntilReadyThenCancel(t, config, pids))
	if _, err := os.Lstat(failedPath(config.Dir)); err == nil {
		t.Error("loading and cancelling must leave no warm.failed")
	}
}

// fakeLlama is a llama-server that exits at once or never answers.
const fakeLlama = `#!/bin/sh
echo $$ > "$FAKE_LLAMA_PID"
if [ "$FAKE_LLAMA" = exit ]; then exit 1; fi
exec sleep 1000
`

func TestServeGoesOnWithoutLlamaServerThatFails(t *testing.T) {
	// loadTimeout stays far beyond serveUntilReadyThenCancel's 20-second
	// deadline: a hung llama-server must cost only llamaGrace once
	// whisper-server answers, or clients give up first and run the CLI.
	previous, previousGrace := loadTimeout, llamaGrace
	loadTimeout, llamaGrace = time.Minute, time.Second
	defer func() { loadTimeout, llamaGrace = previous, previousGrace }()
	for _, mode := range []string{"exit", "hang"} {
		t.Run(mode, func(t *testing.T) {
			config, pids := fakeConfig(t, "serve")
			config.LlamaServer = filepath.Join(t.TempDir(), "llama-server")
			config.LLMModel = "model.gguf"
			if err := os.WriteFile(config.LlamaServer, []byte(fakeLlama), 0o700); err != nil {
				t.Fatal(err)
			}
			llamaPID := filepath.Join(t.TempDir(), "llama.pid")
			t.Setenv("FAKE_LLAMA", mode)
			signals := recordSignals(t)
			t.Setenv("FAKE_LLAMA_PID", llamaPID)
			// serveUntilReadyThenCancel requires a ready state without llm_socket.
			children := serveUntilReadyThenCancel(t, config, pids)
			data, err := os.ReadFile(llamaPID)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			assertStopped(t, config, append(children, pid))
			// llama-server exited long before the supervisor stopped; only
			// its reaper may signal its group, right after reaping it.
			if got := signals(pid); mode == "exit" && !slices.Equal(got, []syscall.Signal{syscall.SIGKILL}) {
				t.Errorf("signals to the exited llama-server group = %v, want only the reaper's SIGKILL", got)
			}
			if log, _ := os.ReadFile(logPath(config.Dir)); !strings.Contains(string(log), "continuing without it") {
				t.Errorf("warm.log = %q", log)
			}
		})
	}
}

func TestServeKillsServerThatIgnoresSIGTERM(t *testing.T) {
	config, pids := fakeConfig(t, "stubborn")
	previous := killGrace
	killGrace = 300 * time.Millisecond
	defer func() { killGrace = previous }()
	started := time.Now()
	assertStopped(t, config, serveUntilReadyThenCancel(t, config, pids))
	if time.Since(started) > 15*time.Second {
		t.Fatal("SIGKILL escalation took too long")
	}
}

func TestServeKillsGroupAfterLeaderExits(t *testing.T) {
	config, pids := fakeConfig(t, "orphan")
	previous := killGrace
	killGrace = 300 * time.Millisecond
	defer func() { killGrace = previous }()
	assertStopped(t, config, serveUntilReadyThenCancel(t, config, pids))
}

func TestServeNeverSendsTokenToAPortHijacker(t *testing.T) {
	config, _ := fakeConfig(t, "serve")
	hijacker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	requests := make(chan string, 16)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Path
	})}
	go func() { _ = server.Serve(hijacker) }()
	defer server.Close()
	previous := choosePort
	choosePort = func() (int, error) { return hijacker.Addr().(*net.TCPAddr).Port, nil }
	defer func() { choosePort = previous }()
	if err := Serve(context.Background(), config); err == nil {
		t.Fatal("Serve must fail when another process holds the port")
	}
	select {
	case path := <-requests:
		t.Fatalf("the hijacker received %q", path)
	default:
	}
}

func TestServeReportsServerThatExitsWhileLoading(t *testing.T) {
	config, _ := fakeConfig(t, "exit")
	// The marker must exist before the lock is free, or a dictation in
	// between would start a new supervisor at once.
	lockHeld := make(chan bool, 1)
	previous := failure
	failure = func(dir string, err error, backOff bool) {
		lockHeld <- alive(dir)
		previous(dir, err, backOff)
	}
	defer func() { failure = previous }()
	result := make(chan error, 1)
	go func() { result <- Serve(context.Background(), config) }()
	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "exited while loading") {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Serve hung after its server exited")
	}
	if _, err := os.Lstat(statePath(config.Dir)); err == nil {
		t.Error("warm.json must be removed on exit")
	}
	if !<-lockHeld {
		t.Error("warm.failed must be written while the supervisor still holds warm.lock")
	}
	// Start runs the supervisor without a terminal: the error goes to warm.log.
	if log, _ := os.ReadFile(logPath(config.Dir)); !strings.Contains(string(log), "exited while loading") {
		t.Errorf("warm.log = %q", log)
	}
	// Later dictations neither relaunch the supervisor nor wait for it.
	if err := Start(config.Dir, "/nonexistent/vox"); err == nil || !strings.Contains(err.Error(), "retried after") {
		t.Fatalf("Start during backoff = %v", err)
	}
	holdLock(t, config.Dir)
	if err := writeState(config.Dir, State{PID: os.Getpid(), Port: 1, Token: testToken}); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, ok := Ready(context.Background(), config.Dir, 5*time.Second); ok || time.Since(started) > time.Second {
		t.Fatal("Ready must not wait during backoff")
	}
	old := time.Now().Add(-failBackoff - time.Minute)
	if err := os.Chtimes(failedPath(config.Dir), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(statePath(config.Dir)); err != nil {
		t.Fatal(err)
	}
	if err := Start(config.Dir, "/nonexistent/vox"); err == nil || strings.Contains(err.Error(), "retried after") {
		t.Fatalf("Start after backoff must relaunch, got %v", err)
	}
}

// recordSignals records every group signal, still sending it, until the test
// ends, and returns the signals sent to a group so far.
func recordSignals(t *testing.T) func(pgid int) []syscall.Signal {
	t.Helper()
	var mu sync.Mutex
	sent := map[int][]syscall.Signal{}
	previous := killGroup
	killGroup = func(pgid int, signal syscall.Signal) {
		mu.Lock()
		sent[pgid] = append(sent[pgid], signal)
		mu.Unlock()
		previous(pgid, signal)
	}
	t.Cleanup(func() { killGroup = previous })
	return func(pgid int) []syscall.Signal {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(sent[pgid])
	}
}

func TestReaperKillsGroupOnceAndStopLeavesItAlone(t *testing.T) {
	signals := recordSignals(t)
	pidFile := filepath.Join(t.TempDir(), "grandchild")
	// The leader exits at once and leaves a grandchild that ignores SIGTERM.
	c, err := startChild("server", nil, "sh", "-c", `trap "" TERM; sleep 1000 & echo $! > "$0"; exit 0`, pidFile)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the child was never reaped")
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); !gone(grandchild); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(grandchild, syscall.SIGKILL)
			t.Fatal("the grandchild outlived its reaped leader")
		}
	}
	pid := c.cmd.Process.Pid
	if got := signals(pid); !slices.Equal(got, []syscall.Signal{syscall.SIGKILL}) {
		t.Fatalf("signals after reaping = %v, want one SIGKILL", got)
	}
	stopChildren([]*child{c})
	if got := signals(pid); len(got) != 1 {
		t.Fatalf("stopChildren signalled the group of a reaped child: %v", got)
	}
}
