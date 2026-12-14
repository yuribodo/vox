package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/benchmark"
	"github.com/yuribodo/vox/internal/polish"
	"github.com/yuribodo/vox/internal/record"
	"github.com/yuribodo/vox/internal/telemetry"
	voxtmux "github.com/yuribodo/vox/internal/tmux"
	"github.com/yuribodo/vox/internal/toggle"
	"github.com/yuribodo/vox/internal/warm"
)

const version = "0.1.0"

const usage = `vox: private local toggle-to-talk dictation

Usage:
  vox version
  vox doctor
  vox record --output <path> [--source <pipewire-node>]
  vox transcribe [--hotwords <path>] <audio-path>
  vox benchmark --manifest <path> [--report <path>]
  vox insert --target <tmux-pane> [--text <text> | --stdin]
  vox toggle (--target <tmux-pane> | --output <path>) [--source <pipewire-node>]
  vox cancel

Safety: insert and toggle paste text but never submit it.

Telemetry: off unless VOX_TELEMETRY=otlp or console; see docs/telemetry.md.`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ctx, shutdownTelemetry := setupTelemetry(ctx, os.Args[1:])
	err := run(ctx, os.Args[1:])
	// Flush before reporting: the desktop controller shows the last stderr
	// line, so the command's own error must come after any telemetry warning.
	if flushErr := shutdownTelemetry(); flushErr != nil {
		fmt.Fprintln(os.Stderr, "vox: telemetry:", flushErr)
	}
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vox:", err)
		os.Exit(1)
	}
}

// setupTelemetry enables OpenTelemetry tracing when the user opted in. It
// never stops a command: a bad configuration is reported and tracing stays off.
func setupTelemetry(ctx context.Context, args []string) (context.Context, func() error) {
	if len(args) > 0 && args[0] == "warm" {
		// The warm supervisor records no spans; it only keeps servers loaded.
		return ctx, func() error { return nil }
	}
	config, err := telemetry.ConfigFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vox: telemetry:", err)
	}
	shutdown, err := telemetry.Setup(ctx, config, version, os.Getenv, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vox: telemetry:", err)
	}
	if len(args) > 0 && telemetry.InheritsTraceContext(args[0], os.Getenv) {
		ctx = telemetry.ContextFromEnvironment(ctx, os.Getenv)
	}
	return telemetry.WithContentCapture(ctx, config.CaptureContent), shutdown
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return errors.New("a command is required")
	}
	switch args[0] {
	case "version", "--version":
		fmt.Println("vox", version)
		return nil
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	}
	root, err := projectRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "doctor":
		return doctor(root)
	case "record":
		return recordCommand(ctx, args[1:])
	case "transcribe":
		return transcribeCommand(ctx, root, args[1:])
	case "benchmark":
		return benchmarkCommand(ctx, root, args[1:])
	case "insert":
		return insertCommand(ctx, args[1:])
	case "toggle":
		return toggleCommand(ctx, root, args[1:])
	case "cancel":
		return cancelCommand(ctx, args[1:])
	case "warm":
		return warmCommand(ctx, root)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

type doctorCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Required bool   `json:"required"`
}

// writeDoctorReport preserves the JSON report even when a required check fails.
func writeDoctorReport(w io.Writer, checks []doctorCheck) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(checks); err != nil {
		return err
	}
	var failed []string
	for _, check := range checks {
		if check.Required && check.Status != "ok" {
			failed = append(failed, check.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("required checks failed: %s; resolve the report details before dictating", strings.Join(failed, ", "))
	}
	return nil
}

const nvidiaDriverCheckName = "NVIDIA driver"

func doctor(root string) error {
	checks := []doctorCheck{}
	for _, name := range []string{"pw-record", "pw-dump", "wpctl", "tmux"} {
		_, err := exec.LookPath(name)
		check := doctorCheck{Name: name, Status: "ok", Required: name != "tmux"}
		if err != nil {
			check.Status = "not installed"
			switch name {
			case "pw-record", "pw-dump":
				check.Detail = "Install PipeWire command-line tools; see README Requirements."
			case "wpctl":
				check.Detail = "Install WirePlumber command-line tools; see README Requirements."
			case "tmux":
				check.Detail = "Optional for desktop dictation; install tmux for terminal-target insertion commands."
			}
		}
		checks = append(checks, check)
	}
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		checks = append(checks, doctorCheck{Name: nvidiaDriverCheckName, Status: "not installed", Required: true, Detail: "Install the NVIDIA driver for the supported GPU; see README Requirements."})
	} else {
		output, runErr := exec.Command("nvidia-smi", "--query-gpu=name,driver_version", "--format=csv,noheader").CombinedOutput()
		if runErr != nil {
			detail := "Check the NVIDIA driver installation"
			if text := strings.TrimSpace(string(output)); text != "" {
				detail += ": " + text
			}
			checks = append(checks, doctorCheck{Name: nvidiaDriverCheckName, Status: "unavailable", Required: true, Detail: detail})
		} else {
			checks = append(checks, doctorCheck{Name: nvidiaDriverCheckName, Status: "ok", Required: true, Detail: strings.TrimSpace(string(output))})
		}
	}
	if _, err := asr.NewWhisperCPP(asr.DefaultWhisperCPPConfig(root)); err != nil {
		checks = append(checks, doctorCheck{Name: "whisper runtime/model", Status: "unavailable", Required: true, Detail: err.Error() + "; run make fetch-whisper after installing its prerequisites."})
	} else {
		checks = append(checks, doctorCheck{Name: "whisper runtime/model", Status: "ok", Required: true, Detail: "provider=cuda"})
	}
	cuda := doctorCheck{Name: "CUDA user-space libraries", Status: cudaLibraryStatus(), Required: false}
	if cuda.Status != "available" {
		cuda.Detail = "Advisory loader-cache check only: libraries may be available through runtime search paths. Verify GPU inference and see README Requirements."
	}
	checks = append(checks, cuda)
	telemetryConfig, telemetryErr := telemetry.ConfigFromEnv(os.Getenv)
	if telemetryErr != nil {
		checks = append(checks, doctorCheck{Name: "telemetry", Status: "invalid", Required: false, Detail: telemetryErr.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "telemetry", Status: telemetryConfig.Describe(os.Getenv), Required: false})
	}
	return writeDoctorReport(os.Stdout, checks)
}

func cudaLibraryStatus() string {
	output, err := exec.Command("ldconfig", "-p").Output()
	if err != nil {
		return "unknown (ldconfig unavailable)"
	}
	if !strings.Contains(string(output), "libcublasLt.so.13") {
		return "missing libcublasLt.so.13"
	}
	if !strings.Contains(string(output), "libcudnn.so.9") {
		return "missing libcudnn.so.9"
	}
	return "available"
}

func recordCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("record", flag.ContinueOnError)
	output := flags.String("output", "", "output WAV path")
	source := flags.String("source", "", "PipeWire source node")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *output == "" {
		return errors.New("record requires --output")
	}
	fmt.Fprintln(os.Stderr, "Recording… press Ctrl-C to stop.")
	err := (record.Recorder{Binary: "pw-record", Target: *source}).Record(ctx, *output)
	if err == nil {
		fmt.Fprintln(os.Stderr, "Recording saved.")
	}
	return err
}

func transcribeCommand(ctx context.Context, root string, args []string) error {
	flags := flag.NewFlagSet("transcribe", flag.ContinueOnError)
	hotwords := flags.String("hotwords", "", "one hotword phrase per line")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("transcribe requires exactly one audio path")
	}
	transcriber, err := newTranscriber(root)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Processing…")
	result, err := transcriber.Transcribe(ctx, asr.Request{AudioPath: flags.Arg(0), HotwordsPath: *hotwords})
	if err != nil {
		return err
	}
	fmt.Println(result.Text)
	fmt.Fprintf(os.Stderr, "Cold wall %.0f ms; model load %.0f ms; inference %.0f ms; RTF %.3f\n",
		float64(result.Latency.Microseconds())/1000,
		float64(result.ModelLoadLatency.Microseconds())/1000,
		float64(result.InferenceLatency.Microseconds())/1000,
		result.RealTimeFactor)
	return nil
}

func benchmarkCommand(ctx context.Context, root string, args []string) error {
	flags := flag.NewFlagSet("benchmark", flag.ContinueOnError)
	manifestPath := flags.String("manifest", "", "benchmark manifest")
	reportPath := flags.String("report", "", "Markdown report")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" {
		return errors.New("benchmark requires --manifest")
	}
	manifest, err := benchmark.LoadManifest(*manifestPath)
	if err != nil {
		return err
	}
	transcriber, err := newWhisper(root)
	if err != nil {
		return err
	}
	polished, err := newTranscriber(root)
	if err != nil {
		return err
	}
	report := benchmark.Run(ctx, transcriber, polished, manifest)
	outputPath := *reportPath
	if outputPath == "" {
		outputPath = filepath.Join(root, "artifacts", "whisper-benchmark-report.md")
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outputPath, []byte(report.Markdown()), 0o644); err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Report written to", outputPath)
	return nil
}

func insertCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("insert", flag.ContinueOnError)
	target := flags.String("target", "", "explicit tmux pane, e.g. %3")
	text := flags.String("text", "", "literal text to insert")
	stdin := flags.Bool("stdin", false, "read exact text from stdin")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *target == "" {
		return errors.New("insert requires --target")
	}
	if (*text == "") == !*stdin {
		return errors.New("choose exactly one of --text or --stdin")
	}
	value := *text
	if *stdin {
		const maximumInsertBytes = 1024 * 1024
		data, err := io.ReadAll(io.LimitReader(os.Stdin, maximumInsertBytes+1))
		if err != nil {
			return err
		}
		if len(data) > maximumInsertBytes {
			return errors.New("stdin exceeds the 1 MiB insertion limit")
		}
		value = string(data)
	}
	return (voxtmux.Inserter{}).Insert(ctx, *target, value)
}

func toggleCommand(ctx context.Context, root string, args []string) error {
	flags := flag.NewFlagSet("toggle", flag.ContinueOnError)
	target := flags.String("target", "", "explicit tmux pane")
	output := flags.String("output", "", "write exact transcript to a new file")
	source := flags.String("source", "", "explicit PipeWire source node for a new recording")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if (*target == "") == (*output == "") {
		return errors.New("toggle requires exactly one of --target or --output")
	}
	transcriber, err := newTranscriber(root)
	if err != nil {
		return err
	}
	toggler := toggle.Toggle{
		Recorder:       record.Recorder{Binary: "pw-record", Target: *source},
		Transcriber:    transcriber,
		SpanAttributes: destinationAttributes(ctx, os.Getenv),
	}
	var state string
	if *target != "" {
		state, err = toggler.Run(ctx, *target)
	} else {
		state, err = toggler.RunToFile(ctx, *output)
	}
	if err != nil {
		return err
	}
	if state == "recording" {
		fmt.Fprintln(os.Stderr, "Recording… invoke toggle again to stop.")
		// Load the models while the user speaks.
		if executable, err := os.Executable(); err == nil && warmEnabled() {
			if err := warmConfig(root).Check(); err != nil {
				fmt.Fprintln(os.Stderr, "vox: warm servers:", err)
			} else if err := warm.Start(toggle.DefaultStateDir(), executable); err != nil {
				fmt.Fprintln(os.Stderr, "vox: warm servers:", err)
			}
		}
	}
	if state == "inserted" {
		fmt.Fprintln(os.Stderr, "Transcription inserted without submitting.")
	}
	if state == "written" {
		fmt.Fprintln(os.Stderr, "Transcription written without submitting.")
	}
	return nil
}

func cancelCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("cancel", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("cancel does not accept positional arguments")
	}
	if err := (toggle.Toggle{}).Cancel(ctx); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Recording cancelled without transcription.")
	return nil
}

// newTranscriber is Whisper plus the developer prompt, user vocabulary and
// replacements, and the local LLM polish when its runtime is installed.
func newTranscriber(root string) (asr.Transcriber, error) {
	warn := func(err error) { fmt.Fprintf(os.Stderr, "vox: %v; falling back\n", err) }
	stateDir := toggle.DefaultStateDir()
	whisperServer, llmServer := warmServers(stateDir)
	whisperConfig := asr.DefaultWhisperCPPConfig(root)
	whisperConfig.Warn = warn
	whisperConfig.Server = whisperServer
	// Also with VOX_WARM=0: servers started earlier would leave the CLI out of VRAM.
	whisperConfig.BeforeCLI = func(ctx context.Context) { warm.Stop(ctx, stateDir, 10*time.Second) }
	whisper, err := asr.NewWhisperCPP(whisperConfig)
	if err != nil {
		return nil, err
	}
	llm := polish.DefaultLLM(root)
	if llm != nil {
		llm.Warn = warn
		llm.Server = llmServer
	}
	config := polish.ConfigDir()
	// A typo in the user's rules must not block recording; keep the defaults.
	rules, err := polish.LoadRules(filepath.Join(config, "replacements.txt"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "vox: %v; using only the default replacements\n", err)
		rules = nil
	}
	return polish.Transcriber{
		Inner:          asr.Instrument(whisper, whisperConfig.ModelInfo()),
		Prompt:         polish.PromptFor(whisperConfig.Language, os.Getenv("VOX_PROMPT_LANGUAGE")),
		VocabularyPath: filepath.Join(config, "vocabulary.txt"),
		Rules:          slices.Concat(polish.DefaultRules, rules),
		LLM:            llm,
		Warn:           func(err error) { fmt.Fprintf(os.Stderr, "vox: %v; using the Whisper text\n", err) },
	}, nil
}

// newWhisper is plain Whisper without the developer prompt or polish, for the
// benchmark's raw modes.
func newWhisper(root string) (asr.Transcriber, error) {
	config := asr.DefaultWhisperCPPConfig(root)
	whisper, err := asr.NewWhisperCPP(config)
	if err != nil {
		return nil, err
	}
	return asr.Instrument(whisper, config.ModelInfo()), nil
}

func warmEnabled() bool { return os.Getenv("VOX_WARM") != "0" }

// warmServers returns the warm whisper-server URL and llama-server client
// lookups. With VOX_WARM=0 they never use a supervisor, not even one started
// earlier, and do not touch warm.used to keep it alive.
func warmServers(dir string) (func(context.Context) string, func(context.Context) *http.Client) {
	if !warmEnabled() {
		return func(context.Context) string { return "" }, func(context.Context) *http.Client { return nil }
	}
	whisper := func(ctx context.Context) string {
		// A short recording can stop before the servers finish loading. Wait
		// rather than fall back: the CLI cannot fit beside them in 4 GiB VRAM.
		started := time.Now()
		url := ""
		if state, ok := warm.Ready(ctx, dir, 30*time.Second); ok {
			url = state.WhisperURL()
		}
		telemetry.RecordWarm(ctx, url != "", time.Since(started))
		return url
	}
	llm := func(ctx context.Context) *http.Client {
		started := time.Now()
		var client *http.Client
		if state, ok := warm.Ready(ctx, dir, 0); ok && state.LLMSocket != "" {
			client = warm.UnixClient(state.LLMSocket)
		}
		telemetry.RecordWarm(ctx, client != nil, time.Since(started))
		return client
	}
	return whisper, llm
}

// warmCommand is the detached supervisor started by the first recording.
func warmCommand(ctx context.Context, root string) error {
	config := warmConfig(root)
	if err := config.Check(); err != nil {
		return err
	}
	return warm.Serve(ctx, config)
}

func warmConfig(root string) warm.Config {
	whisper := asr.DefaultWhisperCPPConfig(root)
	config := warm.Config{
		Dir:           toggle.DefaultStateDir(),
		WhisperServer: filepath.Join(filepath.Dir(whisper.Binary), "whisper-server"),
		WhisperModel:  whisper.Model,
		VADModel:      whisper.VADModel,
		Language:      whisper.Language,
		Threads:       whisper.Threads,
		Idle:          10 * time.Minute,
	}
	if minutes, err := strconv.Atoi(os.Getenv("VOX_WARM_IDLE")); err == nil && minutes > 0 {
		config.Idle = time.Duration(minutes) * time.Minute
	}
	if llm := polish.DefaultLLM(root); llm != nil {
		server := filepath.Join(filepath.Dir(llm.Binary), "llama-server")
		if _, err := os.Stat(server); err == nil {
			config.LlamaServer, config.LLMModel = server, llm.Model
		}
	}
	return config
}

// destinationAttributes describes where a desktop dictation goes. The desktop
// controller provides the window class and title only when the user turned on
// content capture; Vox drops them otherwise.
func destinationAttributes(ctx context.Context, getenv func(string) string) []attribute.KeyValue {
	if !telemetry.CaptureContent(ctx) {
		return nil
	}
	var attributes []attribute.KeyValue
	if app := telemetry.Label(getenv(telemetry.EnvDestinationApp)); app != "" {
		attributes = append(attributes, attribute.String(telemetry.AttrDestinationApp, app))
	}
	if title := telemetry.Label(getenv(telemetry.EnvDestinationTitle)); title != "" {
		attributes = append(attributes, attribute.String(telemetry.AttrDestinationTitle, title))
	}
	return attributes
}

func projectRoot() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("resolve Vox executable: %w", err)
	}
	dir := filepath.Dir(executable)
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return dir, nil
	}
	return "", fmt.Errorf("cannot find go.mod beside Vox executable in %s; build and run Vox from its repository", strings.TrimSpace(dir))
}
