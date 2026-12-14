package polish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/telemetry"
)

// S1-mini by Superwhisper is trained on this exact system prompt and control
// line; its model card warns that other wording makes it hallucinate.
const (
	systemPrompt = "You are a text normalizer for speech-to-text transcripts. The input begins " +
		"with a control line specifying the styling, structure, and context settings; " +
		"clean the transcript to match those settings and output only the cleaned text."
	controlLine = "[Styling: semi-formal] [Structure: prose] [Context: general]"
)

// Cleaning mostly deletes (fillers, abandoned self-corrections) and fixes a
// few words. A model that answers or rewrites the text invents many words, and
// one that summarizes drops most of them; both are rejected.
const (
	maxNovel = 0.35 // share of output words absent from the transcript
	minKept  = 0.4  // output length relative to the transcript
)

// guard returns why polished is not a faithful cleanup of text, or "".
func guard(text, polished string) error {
	in, out := words(text), words(polished)
	if len(out) < int(minKept*float64(len(in))) {
		return rejection{errDroppedWords, fmt.Sprintf("model dropped %d of %d words", len(in)-len(out), len(in))}
	}
	seen := map[string]int{}
	for _, word := range in {
		seen[word]++
	}
	novel := 0
	for _, word := range out {
		if seen[word] > 0 {
			seen[word]--
		} else {
			novel++
		}
	}
	// Two fixed words are always fine: short dictations have little to compare.
	if novel > 2 && float64(novel) > maxNovel*float64(len(out)) {
		return rejection{errInventedWords, fmt.Sprintf("model invented %d of %d words", novel, len(out))}
	}
	return nil
}

// Why a polish was thrown away, for errors.Is: the span's error.type counts
// them apart.
var (
	errDroppedWords  = errors.New("model dropped words")
	errInventedWords = errors.New("model invented words")
	errEmptyOutput   = errors.New("model returned nothing")
)

// rejection keeps the guard's message with its counts and unwraps to its kind.
type rejection struct {
	kind   error
	reason string
}

func (r rejection) Error() string { return r.reason }
func (r rejection) Unwrap() error { return r.kind }

// LLM runs a one-shot llama.cpp completion to polish a transcript.
type LLM struct {
	Binary  string
	Model   string
	Timeout time.Duration
	// Server returns a ready llama-server HTTP client, or nil to run the CLI.
	Server func(context.Context) *http.Client
	// Warn receives llama-server failures before falling back to the CLI.
	Warn func(error)
}

// DefaultLLM returns the pinned runtime from scripts/fetch-llm.sh, or nil when
// it is not installed or VOX_POLISH=0.
func DefaultLLM(projectRoot string) *LLM {
	if os.Getenv("VOX_POLISH") == "0" {
		return nil
	}
	binary := os.Getenv("VOX_LLM_BIN")
	if binary == "" {
		binary = filepath.Join(projectRoot, ".local", "runtime", "llama.cpp-b11912-cuda", "bin", "llama-completion")
	}
	model := os.Getenv("VOX_LLM_MODEL")
	if model == "" {
		// Prefer the developer fine-tune from scripts/finetune/run.sh.
		model = filepath.Join(projectRoot, ".local", "models", "s1-mini-vox-q4_k_m", "s1-mini-vox-q4_k_m.gguf")
		if _, err := os.Stat(model); err != nil {
			model = filepath.Join(projectRoot, ".local", "models", "s1-mini-q4_k_m", "s1-mini-q4_k_m.gguf")
		}
	}
	for _, path := range []string{binary, model} {
		if _, err := os.Stat(path); err != nil {
			return nil
		}
	}
	return &LLM{Binary: binary, Model: model, Timeout: 10 * time.Second}
}

func (l LLM) Polish(ctx context.Context, text string) (string, error) {
	words := len(strings.Fields(text))
	output, err := l.complete(ctx, text, 2*words+64)
	if err != nil {
		return "", err
	}
	// The model may answer on several lines; inserted text must stay on one.
	polished := asr.SingleLine(strings.TrimSuffix(strings.TrimSpace(output), "[end of text]"))
	if polished == "" {
		return "", fmt.Errorf("polish: %w", errEmptyOutput)
	}
	if err := guard(text, polished); err != nil {
		return "", fmt.Errorf("polish: rejected, %w", err)
	}
	return polished, nil
}

// complete asks a warm llama-server, falling back to a one-shot process. Each
// attempt has its own Timeout, so a slow server leaves the CLI its full time.
func (l LLM) complete(ctx context.Context, text string, limit int) (string, error) {
	if l.Server != nil {
		if output, err := l.serverAttempt(ctx, text, limit); err == nil {
			return output, nil
		} else if !errors.Is(err, errNoServer) {
			telemetry.RecordWarmFallback(ctx)
			if l.Warn != nil {
				l.Warn(fmt.Errorf("polish: llama-server: %w", err))
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, l.Timeout)
	defer cancel()
	// Pass the transcript in a private file, not in argv, where any process
	// of any user could read it from /proc.
	dir, err := os.MkdirTemp("", "vox-polish-*")
	if err != nil {
		return "", fmt.Errorf("polish: create private prompt directory: %w", err)
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", fmt.Errorf("polish: protect prompt directory: %w", err)
	}
	promptPath := filepath.Join(dir, "prompt.txt")
	// llama.cpp's -f drops one trailing newline; add one so the prompt is exact.
	if err := writePrivateFile(promptPath, chatPrompt(text)+"\n"); err != nil {
		return "", fmt.Errorf("polish: write prompt: %w", err)
	}
	cmd := exec.CommandContext(ctx, l.Binary,
		"-m", l.Model,
		"-no-cnv", "--no-display-prompt", "--simple-io", "--no-warmup",
		// Small context and batches for a 4 GiB GPU; without -ngl, llama.cpp fits
		// as many layers as free VRAM allows instead of failing.
		"-fitt", "256", "-c", "2048", "-b", "512", "-ub", "256", "--temp", "0",
		"-n", strconv.Itoa(limit),
		"-f", promptPath,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			// Killed by the timeout: say so, so the span counts it as one.
			return "", fmt.Errorf("polish: llama.cpp stopped: %w", ctxErr)
		}
		return "", fmt.Errorf("polish: llama.cpp failed: %w: %s", err, tail(stderr.String(), 600))
	}
	return stdout.String(), nil
}

var errNoServer = errors.New("no warm llama-server")

func (l LLM) serverAttempt(ctx context.Context, text string, limit int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, l.Timeout)
	defer cancel()
	client := l.Server(ctx)
	if client == nil {
		return "", errNoServer
	}
	return serverComplete(ctx, client, chatPrompt(text), limit)
}

func writePrivateFile(path, content string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func serverComplete(ctx context.Context, client *http.Client, prompt string, limit int) (string, error) {
	payload, err := json.Marshal(map[string]any{"prompt": prompt, "n_predict": limit, "temperature": 0, "cache_prompt": true})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://unix/completion", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	var parsed struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4*1024*1024)).Decode(&parsed); err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llama-server: status %d", response.StatusCode)
	}
	return parsed.Content, nil
}

// chatPrompt builds the ChatML by hand so -no-cnv runs exactly one turn. The
// empty think block is the assistant prefix S1-mini was trained with.
func chatPrompt(text string) string {
	return "<|im_start|>system\n" + systemPrompt + "<|im_end|>\n" +
		"<|im_start|>user\n" + controlLine + "\n" + strings.ReplaceAll(text, "<|", "< |") + "<|im_end|>\n" +
		"<|im_start|>assistant\n<think>\n\n</think>\n\n"
}

func tail(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[len(value)-limit:]
}
