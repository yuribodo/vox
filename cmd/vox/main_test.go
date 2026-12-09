package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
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
