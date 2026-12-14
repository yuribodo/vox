package asr

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseWhisperJSONJoinsSegments(t *testing.T) {
	output := []byte(`{"result":{"language":"pt"},"transcription":[{"text":" First line."},{"text":" Second line."}]}`)
	got, language, err := parseWhisperJSON(output)
	if err != nil {
		t.Fatal(err)
	}
	if got != "First line. Second line." || language != "pt" {
		t.Fatalf("got %q in %q", got, language)
	}
}

func TestParseWhisperJSONAcceptsEmptyTranscription(t *testing.T) {
	got, _, err := parseWhisperJSON([]byte(`{"transcription":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestParseWhisperJSONRejectsMissingTranscription(t *testing.T) {
	if _, _, err := parseWhisperJSON([]byte(`{"result":{"language":"en"}}`)); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseWhisperTimings(t *testing.T) {
	output := "whisper_print_timings:     load time =   284.12 ms\n" +
		"whisper_print_timings:    total time =   690.04 ms\n"
	load, total := parseWhisperTimings(output)
	if load != 284120*time.Microsecond || total != 690040*time.Microsecond {
		t.Fatalf("load=%s total=%s", load, total)
	}
}

func TestWhisperPromptNormalizesWhitespaceAndEnforcesLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(path, []byte("React Hook Form\nZod\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := whisperPrompt("", path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Vocabulary: React Hook Form, Zod." {
		t.Fatalf("got %q", got)
	}
	got, err = whisperPrompt("Fix the  code.", path)
	if err != nil || got != "Fix the code. Vocabulary: React Hook Form, Zod." {
		t.Fatalf("got %q, %v", got, err)
	}

	tooLarge := filepath.Join(dir, "too-large.txt")
	if err := os.WriteFile(tooLarge, make([]byte, 16*1024+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := whisperPrompt("", tooLarge); err == nil {
		t.Fatal("expected size error")
	}
}

func TestLimitedBufferCapsDiagnosticOutput(t *testing.T) {
	buffer := limitedBuffer{limit: 4}
	data := []byte("abcdef")
	written, err := buffer.Write(data)
	if err != nil || written != len(data) {
		t.Fatalf("write returned %d, %v", written, err)
	}
	if got := buffer.String(); got != "abcd" || !buffer.exceeded {
		t.Fatalf("buffer=%q exceeded=%v", got, buffer.exceeded)
	}
}

func TestSingleLineRemovesLineBreaksAndControls(t *testing.T) {
	got := SingleLine(" First.\n Second\r\nthird fourth\x00\x1b[0m\tend \n")
	if got != "First. Second third fourth [0m end" {
		t.Fatalf("got %q", got)
	}
}

func TestTranscribeServerReturnsSingleLine(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// whisper-server ends every json segment with a newline.
		_, _ = io.WriteString(w, `{"text":" Run the tests.\n Then push it.\r\n"}`)
	}))
	defer server.Close()
	audio := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(audio, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := (&WhisperCPP{}).transcribeServer(context.Background(), server.URL, audio, "", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Run the tests. Then push it." || strings.ContainsAny(result.Text, "\r\n") {
		t.Fatalf("got %q", result.Text)
	}
}

func TestTranscribeServerTimesOutAndRedactsToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	previous := serverBaseTimeout
	serverBaseTimeout = 100 * time.Millisecond
	defer func() { serverBaseTimeout = previous }()
	audio := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(audio, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err := (&WhisperCPP{}).transcribeServer(context.Background(), server.URL+"/"+token, audio, "", 0)
	if err == nil || time.Since(started) > 5*time.Second {
		t.Fatalf("expected a prompt timeout, got %v after %s", err, time.Since(started))
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("error leaks the token: %v", err)
	}

	close(release)
	server.Close()
	_, err = (&WhisperCPP{}).transcribeServer(context.Background(), server.URL+"/"+token, audio, "", 0)
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("connection error must not leak the token: %v", err)
	}
}
