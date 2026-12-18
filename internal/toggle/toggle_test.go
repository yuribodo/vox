package toggle

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/record"
	"github.com/yuribodo/vox/internal/telemetry"
)

func TestWriteTranscriptPreservesExactText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.txt")
	want := "Unicode: café 🚀\nsecond line without a trailing newline"
	if err := writeTranscript(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode is %o, want 600", got)
	}
}

func TestWriteTranscriptRefusesToOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.txt")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeTranscript(path, "replacement"); err == nil {
		t.Fatal("expected overwrite refusal")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "keep me" {
		t.Fatalf("existing transcript changed to %q", got)
	}
}

func TestRunToFileRejectsRelativeOutput(t *testing.T) {
	if _, err := (Toggle{}).RunToFile(context.Background(), "transcript.txt"); err == nil {
		t.Fatal("expected relative path rejection")
	}
}

func TestRunToFileRejectsStaleOutputBeforeRecording(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.txt")
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Toggle{StateDir: dir}).RunToFile(context.Background(), path); err == nil {
		t.Fatal("expected stale output rejection")
	}
}

func TestCancelStopsAndDiscardsActiveRecording(t *testing.T) {
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "recording-test.wav")
	if err := os.WriteFile(audioPath, []byte("partial audio"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	waitComplete := false
	t.Cleanup(func() {
		if waitComplete {
			return
		}
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-waited:
		case <-time.After(time.Second):
		}
	})

	statePath := filepath.Join(dir, "recording.json")
	stateFile, err := os.OpenFile(statePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	startTicks, err := processStartTicks(cmd.Process.Pid)
	if err != nil {
		stateFile.Close()
		t.Fatal(err)
	}
	state := State{PID: cmd.Process.Pid, ProcessStartTicks: startTicks, OutputPath: filepath.Join(dir, "transcript.txt"), AudioPath: audioPath, StartedAt: time.Now().UTC()}
	if err := json.NewEncoder(stateFile).Encode(state); err != nil {
		stateFile.Close()
		t.Fatal(err)
	}
	if err := stateFile.Close(); err != nil {
		t.Fatal(err)
	}

	if err := (Toggle{StateDir: dir}).Cancel(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("recording state still exists: %v", err)
	}
	if _, err := os.Stat(audioPath); !os.IsNotExist(err) {
		t.Fatalf("partial audio still exists: %v", err)
	}
	select {
	case <-waited:
		waitComplete = true
	case <-time.After(time.Second):
		t.Fatal("recorder process did not exit")
	}
}

func TestCancelRejectsMissingSession(t *testing.T) {
	err := (Toggle{StateDir: t.TempDir()}).Cancel(context.Background())
	if err == nil || err.Error() != "no recording session is active" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCancelRejectsAudioOutsideStateDirectory(t *testing.T) {
	dir := t.TempDir()
	state := State{
		PID:               os.Getpid(),
		ProcessStartTicks: 1,
		AudioPath:         filepath.Join(t.TempDir(), "recording-outside.wav"),
		StartedAt:         time.Now().UTC(),
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "recording.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Toggle{StateDir: dir}).Cancel(context.Background()); err == nil {
		t.Fatal("expected unsafe audio path rejection")
	}
}

func TestReadStateRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "recording.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readState(link, dir); err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func TestDefaultStateDirRejectsUnsafeRuntimeEnvironment(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/")
	want := filepath.Join(os.TempDir(), "vox-"+strconv.Itoa(os.Getuid()))
	if got := DefaultStateDir(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	t.Setenv("XDG_RUNTIME_DIR", "relative")
	if got := DefaultStateDir(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func writeTestWAV(t *testing.T, path string, duration time.Duration) {
	t.Helper()
	const sampleRate = 16000
	dataBytes := uint32(duration.Seconds() * sampleRate * 2)
	header := make([]byte, 44)
	copy(header[0:], "RIFF")
	binary.LittleEndian.PutUint32(header[4:], 36+dataBytes)
	copy(header[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(header[16:], 16)
	binary.LittleEndian.PutUint16(header[20:], 1)
	binary.LittleEndian.PutUint16(header[22:], 1)
	binary.LittleEndian.PutUint32(header[24:], sampleRate)
	binary.LittleEndian.PutUint32(header[28:], sampleRate*2)
	binary.LittleEndian.PutUint16(header[32:], 2)
	binary.LittleEndian.PutUint16(header[34:], 16)
	copy(header[36:], "data")
	binary.LittleEndian.PutUint32(header[40:], dataBytes)
	if err := os.WriteFile(path, append(header, make([]byte, dataBytes)...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// startFakeRecorder writes state for a live process-group leader, as start
// would, and returns the state path.
func startFakeRecorder(t *testing.T, dir string, state State) string {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waited) }()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-waited
	})
	startTicks, err := processStartTicks(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	state.PID = cmd.Process.Pid
	state.ProcessStartTicks = startTicks
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(dir, "recording.json")
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return statePath
}

type stubTranscriber struct{ text string }

func (s stubTranscriber) Transcribe(ctx context.Context, request asr.Request) (asr.Result, error) {
	_, span := telemetry.Tracer().Start(ctx, "generate_content stub")
	span.End()
	return asr.Result{Text: s.text}, nil
}

func recordSpans(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return exporter
}

func spanAttributes(span tracetest.SpanStub) map[attribute.Key]string {
	values := map[attribute.Key]string{}
	for _, kv := range span.Attributes {
		values[kv.Key] = kv.Value.Emit()
	}
	return values
}

func TestStopTracesOneDictationLinkedToItsStart(t *testing.T) {
	exporter := recordSpans(t)
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "recording-test.wav")
	writeTestWAV(t, audioPath, 500*time.Millisecond)
	output := filepath.Join(dir, "transcript.txt")
	startedAt := time.Now().Add(-3 * time.Second).UTC()
	link := &TraceLink{TraceID: "4bf92f3577b34da6a3ce929d0e0e4736", SpanID: "00f067aa0ba902b7"}
	startFakeRecorder(t, dir, State{OutputPath: output, AudioPath: audioPath, StartedAt: startedAt, Trace: link})

	toggler := Toggle{
		StateDir:       dir,
		Recorder:       record.Recorder{Target: "alsa_input.usb-mic"},
		Transcriber:    stubTranscriber{text: "Hello from Vox."},
		SpanAttributes: []attribute.KeyValue{attribute.String(telemetry.AttrDestinationApp, "firefox")},
	}
	state, err := toggler.RunToFile(context.Background(), output)
	if err != nil || state != "written" {
		t.Fatalf("state %q, err %v", state, err)
	}

	spans := exporter.GetSpans()
	byName := map[string]tracetest.SpanStub{}
	for _, span := range spans {
		byName[span.Name] = span
	}
	root, ok := byName["vox.dictation"]
	if !ok {
		t.Fatalf("no dictation span in %d spans", len(spans))
	}
	if !root.StartTime.Equal(startedAt) {
		t.Fatalf("dictation starts at %v, want recording start %v", root.StartTime, startedAt)
	}
	if len(root.Links) != 1 || root.Links[0].SpanContext.TraceID().String() != link.TraceID || root.Links[0].SpanContext.SpanID().String() != link.SpanID {
		t.Fatalf("dictation is not linked to its start span: %+v", root.Links)
	}
	values := spanAttributes(root)
	if values[telemetry.AttrDictationOutcome] != "written" || values[telemetry.AttrDestinationKind] != "file" || values[telemetry.AttrDestinationApp] != "firefox" {
		t.Fatalf("dictation attributes %v", values)
	}
	if _, ok := values[telemetry.AttrAudioSource]; ok {
		t.Fatal("audio source exported without content capture")
	}
	for _, name := range []string{"vox.recording", "generate_content stub", "vox.output.write"} {
		child, ok := byName[name]
		if !ok {
			t.Fatalf("missing %s span", name)
		}
		if child.Parent.SpanID() != root.SpanContext.SpanID() {
			t.Fatalf("%s is not a child of the dictation span", name)
		}
	}
	if got := spanAttributes(byName["vox.recording"])[telemetry.AttrAudioDurationMS]; got != "500" {
		t.Fatalf("recorded audio duration %q", got)
	}
}

func TestCancelTracesCancelledDictation(t *testing.T) {
	exporter := recordSpans(t)
	dir := t.TempDir()
	audioPath := filepath.Join(dir, "recording-test.wav")
	writeTestWAV(t, audioPath, 100*time.Millisecond)
	startFakeRecorder(t, dir, State{OutputPath: filepath.Join(dir, "t.txt"), AudioPath: audioPath, StartedAt: time.Now().UTC()})
	ctx := telemetry.WithContentCapture(context.Background(), true)
	if err := (Toggle{StateDir: dir, Recorder: record.Recorder{Target: "mic"}}).Cancel(ctx); err != nil {
		t.Fatal(err)
	}
	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "vox.dictation" {
		t.Fatalf("unexpected spans %+v", spans)
	}
	values := spanAttributes(spans[0])
	if values[telemetry.AttrDictationOutcome] != "cancelled" || values[telemetry.AttrAudioSource] != "mic" {
		t.Fatalf("attributes %v", values)
	}
}

func TestReadStateAcceptsTraceLinkAndOlderStateWithoutIt(t *testing.T) {
	dir := t.TempDir()
	for _, link := range []*TraceLink{nil, {TraceID: "4bf92f3577b34da6a3ce929d0e0e4736", SpanID: "00f067aa0ba902b7"}} {
		state := State{PID: 42, ProcessStartTicks: 7, AudioPath: filepath.Join(dir, "recording-x.wav"), StartedAt: time.Now().UTC(), Trace: link}
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "recording.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := readState(path, dir)
		if err != nil {
			t.Fatal(err)
		}
		if (got.Trace == nil) != (link == nil) {
			t.Fatalf("trace link not preserved: %+v", got.Trace)
		}
	}
}

func TestMalformedTraceLinkIsIgnored(t *testing.T) {
	for _, link := range []*TraceLink{nil, {TraceID: "zz", SpanID: "00f067aa0ba902b7"}, {TraceID: "00000000000000000000000000000000", SpanID: "0000000000000000"}} {
		if _, ok := link.spanContext(); ok {
			t.Fatalf("accepted malformed link %+v", link)
		}
	}
}

func TestActiveEndsWhenRecorderStops(t *testing.T) {
	dir := t.TempDir()
	if _, ok := Active(dir); ok {
		t.Fatal("Active reported a recording without state")
	}
	startFakeRecorder(t, dir, State{OutputPath: "/tmp/out.txt", AudioPath: filepath.Join(dir, "recording-1.wav")})
	state, ok := Active(dir)
	if !ok || state.AudioPath != filepath.Join(dir, "recording-1.wav") {
		t.Fatalf("Active = %+v, %v", state, ok)
	}
	_ = syscall.Kill(-state.PID, syscall.SIGKILL)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, ok := Active(dir); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Active still reports a stopped recorder")
		}
	}
}
