package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/yuribodo/vox/internal/polish"
)

func TestVersionCommandDoesNotRequireRuntimeDependencies(t *testing.T) {
	if err := run(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
}

func TestNewTranscriberWarnsAboutBrokenReplacements(t *testing.T) {
	files := t.TempDir()
	for _, name := range []string{"whisper-cli", "model.bin", "vad.bin"} {
		if err := os.WriteFile(filepath.Join(files, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("VOX_WHISPER_BIN", filepath.Join(files, "whisper-cli"))
	t.Setenv("VOX_WHISPER_MODEL", filepath.Join(files, "model.bin"))
	t.Setenv("VOX_WHISPER_VAD_MODEL", filepath.Join(files, "vad.bin"))
	t.Setenv("VOX_POLISH", "0")
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(filepath.Join(config, "vox"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "vox", "replacements.txt"), []byte("no arrow here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = writer
	transcriber, err := newTranscriber(t.TempDir())
	os.Stderr = stderr
	writer.Close()
	warning, _ := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("a broken replacements.txt must not block recording: %v", err)
	}
	if !strings.Contains(string(warning), "replacements.txt") {
		t.Errorf("warning = %q", warning)
	}
	if rules := transcriber.(polish.Transcriber).Rules; len(rules) != len(polish.DefaultRules) {
		t.Errorf("got %d rules, want the %d defaults", len(rules), len(polish.DefaultRules))
	}
}

func TestWarmServersHonourVOXWARM0(t *testing.T) {
	// A live, ready supervisor: its lock is held and warm.json says ready.
	dir := filepath.Join(t.TempDir(), "vox")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(dir, "warm.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "llm.sock")
	state := `{"pid":1,"ready":true,"port":1,"token":"0123456789abcdef0123456789abcdef","llm_socket":"` + socket + `"}`
	if err := os.WriteFile(filepath.Join(dir, "warm.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	used := filepath.Join(dir, "warm.used")
	ctx := context.Background()

	t.Setenv("VOX_WARM", "0")
	whisper, llm := warmServers(dir)
	if url, client := whisper(ctx), llm(ctx); url != "" || client != nil {
		t.Fatalf("VOX_WARM=0 used the running supervisor: url=%q client=%v", url, client)
	}
	if _, err := os.Lstat(used); err == nil {
		t.Fatal("VOX_WARM=0 must not keep the supervisor alive through warm.used")
	}

	t.Setenv("VOX_WARM", "")
	whisper, llm = warmServers(dir)
	if url, client := whisper(ctx), llm(ctx); url == "" || client == nil {
		t.Fatalf("the running supervisor was not used: url=%q client=%v", url, client)
	}
	if _, err := os.Lstat(used); err != nil {
		t.Fatal("using the supervisor must record use")
	}
}

func TestWarmConfigUsesVOXTHREADS(t *testing.T) {
	t.Setenv("VOX_THREADS", "3")
	if got := warmConfig(t.TempDir()).Threads; got != 3 {
		t.Fatalf("warm whisper-server threads = %d, want VOX_THREADS=3", got)
	}
}
