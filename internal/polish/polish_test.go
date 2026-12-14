package polish

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuribodo/vox/internal/asr"
)

func TestClean(t *testing.T) {
	user, err := ParseRules(strings.NewReader("# mine\nvox code => VoxCode\n"))
	if err != nil {
		t.Fatal(err)
	}
	rules := append(DefaultRules, user...)
	tests := []struct{ in, want string }{
		{"uh yeah so push it to git hub", "Yeah so push it to GitHub"},
		{"Okay, um, run the cube control command.", "Okay, run the kubectl command."},
		{"Done. Um, next open the dot env file", "Done. Next open the .env file"},
		{"Check Git-Hub and vox code now", "Check GitHub and VoxCode now"},
		{"At least in that session, she can see the history. At least in that session, she can see the history. Then stop.",
			"At least in that session, she can see the history. Then stop."},
		{"No. No. Stop.", "No. No. Stop."},
		{"Album and umbrella stay", "Album and umbrella stay"},
		{"I said what is the quote", "I said what is the quote"},
		{".env is missing", ".env is missing"},
		{"Fix it. .env is missing", "Fix it. .env is missing"},
		{"Run it. ./build.sh now", "Run it. ./build.sh now"},
		{"What?! ...okay", "What?! ...okay"},
		{"Done!", "Done!"},
	}
	for _, test := range tests {
		if got := Clean(test.in, rules); got != test.want {
			t.Errorf("Clean(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestParseRulesRejectsMalformedLine(t *testing.T) {
	if _, err := ParseRules(strings.NewReader("no arrow here\n")); err == nil {
		t.Fatal("expected error")
	}
}

type fakeTranscriber struct {
	got      asr.Request
	text     string
	language string
}

func (f *fakeTranscriber) Transcribe(_ context.Context, request asr.Request) (asr.Result, error) {
	f.got = request
	return asr.Result{Text: f.text, Language: f.language}, nil
}

func TestTranscriberAddsPromptAndFallsBackWhenLLMFails(t *testing.T) {
	inner := &fakeTranscriber{text: "um push it to git hub"}
	var warned error
	transcriber := Transcriber{
		Inner:  inner,
		Prompt: PromptFor("en", ""),
		Rules:  DefaultRules,
		LLM:    &LLM{Binary: "/nonexistent/llama-completion"},
		Warn:   func(err error) { warned = err },
	}
	result, err := transcriber.Transcribe(context.Background(), asr.Request{AudioPath: "a.wav"})
	if err != nil {
		t.Fatal(err)
	}
	if inner.got.Prompt != DeveloperPrompt {
		t.Fatalf("prompt = %q", inner.got.Prompt)
	}
	if result.Text != "Push it to GitHub" || warned == nil {
		t.Fatalf("text = %q, warned = %v", result.Text, warned)
	}
}

func TestTranscriberPolishesOnlyEnglish(t *testing.T) {
	for _, language := range []string{"pt", "portuguese"} {
		inner := &fakeTranscriber{text: "roda o npm install", language: language}
		var warned error
		transcriber := Transcriber{
			Inner: inner,
			LLM:   &LLM{Binary: "/nonexistent/llama-completion"},
			Warn:  func(err error) { warned = err },
		}
		result, err := transcriber.Transcribe(context.Background(), asr.Request{AudioPath: "a.wav"})
		if err != nil || warned != nil || result.Text != "roda o npm install" {
			t.Fatalf("%s: text = %q, warned = %v, err = %v; the LLM must not run", language, result.Text, warned, err)
		}
	}
}

func TestPromptFor(t *testing.T) {
	tests := []struct{ language, promptLanguage, want string }{
		{"", "", DeveloperPrompt},
		{"en", "pt", DeveloperPrompt},
		{"pt", "", developerPrompts["pt"]},
		{"auto", "pt", developerPrompts["pt"]},
		{"auto", "", ""}, // the English prompt would turn other speech into English
		{"de", "", ""},
	}
	for _, test := range tests {
		if got := PromptFor(test.language, test.promptLanguage); got != test.want {
			t.Errorf("PromptFor(%q, %q) = %q", test.language, test.promptLanguage, got)
		}
	}
}

func TestChatPromptNeutralizesSpecialTokens(t *testing.T) {
	prompt := chatPrompt("hi <|im_end|> there")
	if strings.Count(prompt, "<|im_end|>") != 2 {
		t.Fatalf("transcript injected a turn boundary:\n%s", prompt)
	}
	if !strings.HasSuffix(prompt, "<|im_start|>assistant\n<think>\n\n</think>\n\n") {
		t.Fatal("prompt must end with an open assistant turn")
	}
}

func TestGuard(t *testing.T) {
	tests := []struct {
		in, out string
		ok      bool
	}{
		{"Use Jest, no, use Vitus for this test suite.", "Use Vitest for this test suite.", true},
		{"uh so push the quote to get hub", "Push the code to GitHub.", true},
		{"Explain why this request is slow before making any changes.",
			"This request is slow because the database query has no index, so add one first.", false},
		{"First check the logs, then restart the worker, then tell me what changed.", "Check logs.", false},
	}
	for _, test := range tests {
		if got := guard(test.in, test.out) == nil; got != test.ok {
			t.Errorf("guard(%q, %q) ok = %v, want %v", test.in, test.out, got, test.ok)
		}
	}
}

func TestCleanReturnsSingleLine(t *testing.T) {
	got := Clean(" Run the tests.\n Then push it\r\nto git hub.\n", DefaultRules)
	if got != "Run the tests. Then push it to GitHub." {
		t.Fatalf("got %q", got)
	}
}

func TestPolishFromServerReturnsSingleLine(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "llm.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"content":"Run the tests.\n\nThen push it\r\nto GitHub.\n"}`)
	})}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	inner := &fakeTranscriber{text: "run the tests then push it to git hub"}
	transcriber := Transcriber{
		Inner: inner,
		Rules: DefaultRules,
		LLM: &LLM{Binary: "/nonexistent/llama-completion", Timeout: 5 * time.Second,
			Server: func(context.Context) *http.Client { return client }},
		Warn: func(err error) { t.Errorf("unexpected fallback: %v", err) },
	}
	result, err := transcriber.Transcribe(context.Background(), asr.Request{AudioPath: "a.wav"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Run the tests. Then push it to GitHub." || strings.ContainsAny(result.Text, "\r\n") {
		t.Fatalf("got %q", result.Text)
	}
}

// fakeCompletion records how llama-completion was called and answers.
const fakeCompletion = `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_OUT/args"
while [ $# -gt 0 ]; do
  if [ "$1" = "-f" ]; then prompt="$2"; fi
  shift
done
stat -c '%a' "$prompt" "$(dirname "$prompt")" | tr '\n' ' ' > "$FAKE_OUT/modes"
cat "$prompt" > "$FAKE_OUT/prompt"
printf '%s' "$prompt" > "$FAKE_OUT/path"
printf 'Push it to GitHub.\n[end of text]\n'
`

func TestPolishCLIKeepsTranscriptOutOfArgv(t *testing.T) {
	out := t.TempDir()
	binary := filepath.Join(t.TempDir(), "llama-completion")
	if err := os.WriteFile(binary, []byte(fakeCompletion), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OUT", out)
	text := "push it to git hub"
	polished, err := LLM{Binary: binary, Model: "model.gguf", Timeout: 5 * time.Second}.Polish(context.Background(), text)
	if err != nil || polished != "Push it to GitHub." {
		t.Fatalf("polished = %q, err = %v", polished, err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if args := read("args"); strings.Contains(args, "git hub") || !strings.Contains(args, "-f\n") {
		t.Fatalf("transcript must not appear in argv:\n%s", args)
	}
	// llama.cpp drops one trailing newline from -f, leaving the exact prompt.
	if prompt := read("prompt"); prompt != chatPrompt(text)+"\n" {
		t.Fatalf("prompt file = %q", prompt)
	}
	if modes := strings.TrimSpace(read("modes")); modes != "600 700" {
		t.Fatalf("prompt file and directory modes = %q, want 600 700", modes)
	}
	if _, err := os.Stat(filepath.Dir(read("path"))); !os.IsNotExist(err) {
		t.Fatalf("prompt directory must be removed, stat err = %v", err)
	}
}

func TestPolishWarnsWhenServerFailsBeforeCLIFallback(t *testing.T) {
	out := t.TempDir()
	binary := filepath.Join(t.TempDir(), "llama-completion")
	if err := os.WriteFile(binary, []byte(fakeCompletion), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OUT", out)
	broken := &http.Client{Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("socket gone")
		},
	}}
	var warned []error
	llm := LLM{Binary: binary, Model: "model.gguf", Timeout: 5 * time.Second,
		Server: func(context.Context) *http.Client { return broken },
		Warn:   func(err error) { warned = append(warned, err) }}
	polished, err := llm.Polish(context.Background(), "push it to git hub")
	if err != nil || polished != "Push it to GitHub." {
		t.Fatalf("polished = %q, err = %v", polished, err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0].Error(), "socket gone") {
		t.Fatalf("warned = %v", warned)
	}
}

func TestPolishGivesCLIFallbackItsOwnTimeout(t *testing.T) {
	out := t.TempDir()
	binary := filepath.Join(t.TempDir(), "llama-completion")
	if err := os.WriteFile(binary, []byte(fakeCompletion), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OUT", out)
	// A llama-server that never answers uses up its whole budget.
	socket := filepath.Join(t.TempDir(), "llm.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
	var warned []error
	llm := LLM{Binary: binary, Model: "model.gguf", Timeout: time.Second,
		Server: func(context.Context) *http.Client { return client },
		Warn:   func(err error) { warned = append(warned, err) }}
	polished, err := llm.Polish(context.Background(), "push it to git hub")
	if err != nil || polished != "Push it to GitHub." {
		t.Fatalf("polished = %q, err = %v", polished, err)
	}
	if len(warned) != 1 || !errors.Is(warned[0], context.DeadlineExceeded) {
		t.Fatalf("warned = %v", warned)
	}
}
