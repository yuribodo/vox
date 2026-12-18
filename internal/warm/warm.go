// Package warm keeps the Whisper and polish models loaded between dictations.
// The first recording starts a detached supervisor ("vox warm") that runs
// whisper-server and llama-server while the user speaks, and stops both after
// an idle period so the GPU memory is released. Clients fall back to the
// one-shot binaries whenever the servers are not ready.
package warm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/yuribodo/vox/internal/toggle"
)

// State is the supervisor's warm.json. Clients never take a URL or socket path
// from it: the whisper-server URL is rebuilt from a validated port and token,
// and the llama-server socket must be llm.sock in the same private directory.
type State struct {
	PID       int    `json:"pid"`
	Ready     bool   `json:"ready"`
	Port      int    `json:"port"`
	Token     string `json:"token"`
	LLMSocket string `json:"llm_socket,omitempty"`
}

// WhisperURL is the whisper-server base URL, secret path prefix included.
func (s State) WhisperURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/%s", s.Port, s.Token)
}

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s State) validate(dir string) error {
	if s.PID <= 0 || s.Port < 1 || s.Port > 65535 || !tokenPattern.MatchString(s.Token) {
		return errors.New("warm state has an invalid PID, port, or token")
	}
	if s.LLMSocket != "" && s.LLMSocket != llmSocketPath(dir) {
		return errors.New("warm state names an unexpected LLM socket")
	}
	return nil
}

type Config struct {
	Dir           string
	WhisperServer string
	WhisperModel  string
	VADModel      string
	Language      string
	Threads       int    // whisper-server -t; 0 keeps its default
	LlamaServer   string // optional, with LLMModel
	LLMModel      string
	Idle          time.Duration
}

// Check reports a missing server binary, so no supervisor is started that
// would fail on every dictation.
func (c Config) Check() error {
	if info, err := os.Stat(c.WhisperServer); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("whisper-server not found at %s; run make fetch-whisper again to build it", c.WhisperServer)
	}
	return nil
}

func statePath(dir string) string { return filepath.Join(dir, "warm.json") }
func usedPath(dir string) string  { return filepath.Join(dir, "warm.used") }
func lockPath(dir string) string  { return filepath.Join(dir, "warm.lock") }
func logPath(dir string) string   { return filepath.Join(dir, "warm.log") }

// failedPath marks a supervisor that failed. Until failBackoff has passed,
// Start launches no new one and Ready does not wait, so a server that cannot
// load costs one attempt rather than a wait on every dictation.
func failedPath(dir string) string { return filepath.Join(dir, "warm.failed") }

var failBackoff = 10 * time.Minute

func llmSocketPath(dir string) string { return filepath.Join(dir, "llm.sock") }

// Serve runs the supervisor until the servers are idle for cfg.Idle. It
// returns at once when another supervisor already holds the lock.
func Serve(ctx context.Context, cfg Config) (err error) {
	if err := toggle.EnsurePrivateDir(cfg.Dir); err != nil {
		return err
	}
	// Start runs the supervisor without a terminal, so keep its error.
	locked := false
	defer func() {
		if err != nil && !locked {
			failure(cfg.Dir, err, false)
		}
	}()
	if err := cfg.Check(); err != nil {
		return err
	}
	lock, err := os.OpenFile(lockPath(cfg.Dir), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if !lockExclusive(lock) {
		return nil
	}
	locked = true
	// Registered after the lock, so it runs before lock.Close: a client that
	// sees the lock free also sees warm.failed and does not start another
	// supervisor straight away.
	defer func() {
		if err != nil {
			failure(cfg.Dir, err, ctx.Err() == nil)
		}
	}()

	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	port, err := choosePort()
	if err != nil {
		return err
	}
	// whisper-server only listens on TCP and has a /load route and permissive
	// CORS, so every route sits behind a secret prefix. The pinned
	// whisper-server takes the prefix only as --request-path, so it is in the
	// process's command line: other local users can read it from
	// /proc/<pid>/cmdline unless /proc is mounted with hidepid=2, and could
	// then call /<token>/inference and /<token>/load as this user. Shared
	// multi-user machines should set VOX_WARM=0. The proper fix is a small
	// patch so whisper-server reads the prefix from an owner-only source such
	// as an environment variable.
	state := State{PID: os.Getpid(), Port: port, Token: hex.EncodeToString(token)}
	prefix := "/" + state.Token
	public := filepath.Join(cfg.Dir, "warm-public")
	if err := os.MkdirAll(public, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath(cfg.Dir), os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	var children []*child
	defer func() {
		stopChildren(children)
		_ = os.Remove(statePath(cfg.Dir))
		_ = os.RemoveAll(public)
		if state.LLMSocket != "" {
			_ = os.Remove(state.LLMSocket)
		}
	}()
	start := func(name, binary string, args ...string) (*child, error) {
		c, err := startChild(name, logFile, binary, args...)
		if err == nil {
			children = append(children, c)
		}
		return c, err
	}
	whisper, err := start("whisper-server", cfg.WhisperServer, whisperArgs(cfg, port, prefix, public)...)
	if err != nil {
		return err
	}
	var llama *child
	if cfg.LlamaServer != "" && cfg.LLMModel != "" {
		state.LLMSocket = llmSocketPath(cfg.Dir)
		_ = os.Remove(state.LLMSocket)
		// Same VRAM-safe sizing as the one-shot polish; a Unix socket keeps it private.
		if llama, err = start("llama-server", cfg.LlamaServer, "-m", cfg.LLMModel, "--host", state.LLMSocket, "--port", "1",
			"-fitt", "256", "-c", "2048", "-b", "512", "-ub", "256", "-np", "1", "--no-webui"); err != nil {
			return err
		}
	}
	if err := writeState(cfg.Dir, state); err != nil {
		return err
	}
	llmReady, err := waitHealthy(ctx, state, whisper, llama)
	if err != nil {
		return err
	}
	// Warm Whisper alone still saves most of the time; polish runs one-shot.
	dropLlama := llama != nil && !llmReady
	if dropLlama {
		fmt.Fprintln(logFile, "vox warm: llama-server did not become ready; continuing without it")
		state.LLMSocket = ""
	}
	state.Ready = true
	if err := writeState(cfg.Dir, state); err != nil {
		return err
	}
	_ = os.Remove(failedPath(cfg.Dir))
	Touch(cfg.Dir)
	if dropLlama {
		stopChildren([]*child{llama})
		children, llama = []*child{whisper}, nil
		_ = os.Remove(llmSocketPath(cfg.Dir))
	}

	// Registered last, so the publisher stops before the servers do.
	partials, stopPartials := context.WithCancel(ctx)
	published := make(chan struct{})
	go func() {
		defer close(published)
		publishPartials(partials, cfg.Dir, state.WhisperURL(), partialEvery, toggle.Active)
	}()
	defer func() { stopPartials(); <-published }()

	var llamaDone <-chan struct{}
	if llama != nil {
		llamaDone = llama.done
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-whisper.done:
			return fmt.Errorf("whisper-server exited: %v", whisper.err)
		case <-llamaDone:
			return fmt.Errorf("llama-server exited: %v", llama.err)
		case <-ticker.C:
			info, err := os.Stat(usedPath(cfg.Dir))
			if err != nil || time.Since(info.ModTime()) > cfg.Idle {
				return nil
			}
		}
	}
}

// whisperArgs is whisper-server's command line. It takes the same thread
// count as the one-shot whisper-cli, so VOX_THREADS applies in both modes.
func whisperArgs(cfg Config, port int, prefix, public string) []string {
	args := []string{"-m", cfg.WhisperModel, "--vad", "-vm", cfg.VADModel, "-l", cfg.Language}
	if cfg.Threads > 0 {
		args = append(args, "-t", strconv.Itoa(cfg.Threads))
	}
	return append(args, "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--request-path", prefix, "--public", public)
}

type child struct {
	name string
	cmd  *exec.Cmd
	done chan struct{} // closed once the child and its group are gone
	err  error         // Wait's result, set before done is closed
}

// startChild starts a server in a process group of its own. Its reaper
// goroutine is the only Wait for it: as soon as the leader exits, the reaper
// sends SIGKILL to the whole group, so nothing the server spawned outlives
// it, and only then closes done. Nothing signals the group after that, when
// its ID could belong to an unrelated process.
func startChild(name string, stderr io.Writer, binary string, args ...string) (*child, error) {
	cmd := exec.Command(binary, args...)
	cmd.Stderr = stderr // stdout may echo transcripts; never keep it
	cmd.SysProcAttr = serverProcAttr()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}
	c := &child{name: name, cmd: cmd, done: make(chan struct{})}
	go func() {
		c.err = cmd.Wait()
		// The leader was reaped a moment ago. Its group ID stays reserved
		// while any member lives, and the kernel hands out PIDs cyclically,
		// so an empty group fails with ESRCH rather than reaching a new one.
		signalGroup(c, syscall.SIGKILL)
		close(c.done)
	}()
	return c, nil
}

// killGrace is how long children get to exit after SIGTERM before SIGKILL.
var killGrace = 5 * time.Second

// stopChildren terminates each running child's process group, escalates to
// SIGKILL after killGrace, and returns once every child has been reaped. A
// child whose done is closed is skipped: its reaper already killed its group.
func stopChildren(children []*child) {
	for _, c := range children {
		if running(c) {
			signalGroup(c, syscall.SIGTERM)
		}
	}
	timer := time.NewTimer(killGrace)
	defer timer.Stop()
	expired := false
	for _, c := range children {
		if !expired {
			select {
			case <-c.done:
			case <-timer.C:
				expired = true
			}
		}
		if running(c) {
			signalGroup(c, syscall.SIGKILL)
		}
		<-c.done
	}
}

func running(c *child) bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// killGroup is replaced in tests to record signals.
var killGroup = func(pgid int, signal syscall.Signal) { _ = syscall.Kill(-pgid, signal) }

// signalGroup signals the child's whole process group. Callers signal only
// while done is open, that is before or right after the leader is reaped.
func signalGroup(c *child, signal syscall.Signal) {
	killGroup(c.cmd.Process.Pid, signal)
}

// loadTimeout bounds model loading; tests shorten it.
var loadTimeout = 90 * time.Second

// llamaGrace is how long llama-server may still load once whisper-server
// answers. Clients wait about 30 seconds for the supervisor and then run the
// one-shot CLI beside both servers, so a hung llama-server must not hold Ready
// back until loadTimeout. Tests shorten it.
var llamaGrace = 10 * time.Second

// waitHealthy waits until whisper-server answers and llama-server, if any,
// answers or fails to load within llamaGrace of whisper-server. It reports
// whether llama-server is ready: a warm whisper-server alone is still worth
// keeping.
func waitHealthy(ctx context.Context, state State, whisper, llama *child) (bool, error) {
	loading, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	var llamaDone <-chan struct{} // nil once llama-server has exited
	if llama != nil {
		llamaDone = llama.done
	}
	owned, whisperReady, llmReady := false, false, false
	var whisperAt time.Time
	for {
		if !owned {
			// The token goes only to a port whisper-server itself listens on.
			var err error
			if owned, err = ownedListener(state.Port, whisper.cmd.Process.Pid); err != nil {
				select {
				case <-whisper.done:
					return false, fmt.Errorf("whisper-server exited while loading: %v", whisper.err)
				default:
				}
				return false, fmt.Errorf("whisper-server port: %w", err)
			}
		}
		if !whisperReady && owned && healthy(loading, http.DefaultClient, state.WhisperURL()+"/health") {
			whisperReady, whisperAt = true, time.Now()
		}
		llmReady = llmReady || (llamaDone != nil && healthy(loading, UnixClient(state.LLMSocket), "http://unix/health"))
		if whisperReady && (llmReady || llamaDone == nil) {
			return llmReady, nil
		}
		if whisperReady && time.Since(whisperAt) >= llamaGrace {
			return false, nil // llama-server is too slow; go on without it
		}
		select {
		case <-loading.Done():
			if whisperReady && ctx.Err() == nil {
				return false, nil // llama-server is too slow; go on without it
			}
			return false, errors.New("warm servers did not become ready")
		case <-whisper.done:
			return false, fmt.Errorf("whisper-server exited while loading: %v", whisper.err)
		case <-llamaDone:
			llamaDone = nil
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func healthy(ctx context.Context, client *http.Client, url string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// UnixClient sends HTTP requests to a Unix socket; URLs use the host "unix".
func UnixClient(socket string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}}
}

// choosePort is replaced in tests.
var choosePort = freePort

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func writeState(dir string, state State) error { return writePrivate(statePath(dir), state) }

// writePrivate replaces path atomically with value as JSON in a 0600 file.
func writePrivate(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	_ = os.Remove(temporary)
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// Touch records use so the supervisor's idle timer restarts.
func Touch(dir string) {
	now := time.Now()
	if err := os.Chtimes(usedPath(dir), now, now); errors.Is(err, os.ErrNotExist) {
		_ = os.WriteFile(usedPath(dir), nil, 0o600)
	}
}

// read returns the state of a live supervisor. The caller has checked that
// dir is private; warm.json must be a private regular file with valid fields.
func read(dir string) (State, bool) {
	info, err := os.Lstat(statePath(dir))
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > 4096 {
		return State{}, false
	}
	file, err := os.OpenFile(statePath(dir), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return State{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4096))
	if err != nil {
		return State{}, false
	}
	var state State
	if json.Unmarshal(data, &state) != nil || state.validate(dir) != nil || !alive(dir) {
		return State{}, false
	}
	return state, true
}

// failure is replaced in tests.
var failure = recordFailure

// recordFailure appends err to warm.log and, for a supervisor that failed on
// its own, writes the warm.failed marker.
func recordFailure(dir string, err error, backOff bool) {
	now := time.Now()
	if log, openErr := os.OpenFile(logPath(dir), os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0o600); openErr == nil {
		fmt.Fprintf(log, "%s vox warm: %v\n", now.Format(time.RFC3339), err)
		log.Close()
	}
	if !backOff {
		return
	}
	if marker, openErr := os.OpenFile(failedPath(dir), os.O_CREATE|os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0o600); openErr == nil {
		fmt.Fprintln(marker, now.Format(time.RFC3339))
		marker.Close()
	}
}

// recentFailure returns when a supervisor last failed, if within failBackoff.
func recentFailure(dir string) (time.Time, bool) {
	info, err := os.Lstat(failedPath(dir))
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}, false
	}
	age := time.Since(info.ModTime())
	return info.ModTime(), age >= 0 && age < failBackoff
}

// lockExclusive takes the supervisor lock. A client's liveness probe holds a
// shared lock for a moment, so a busy lock is retried briefly before it is
// taken to mean that another supervisor runs.
func lockExclusive(lock *os.File) bool {
	for attempt := 0; ; attempt++ {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return true
		}
		if attempt == 5 || !errors.Is(err, syscall.EWOULDBLOCK) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// alive reports whether a supervisor holds warm.lock. Unlike a PID, which the
// kernel can hand to an unrelated process, the lock ends with its holder.
func alive(dir string) bool {
	lock, err := os.OpenFile(lockPath(dir), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return false
	}
	defer lock.Close() // also releases a shared lock taken below
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	return errors.Is(err, syscall.EWOULDBLOCK)
}

// Start launches a detached supervisor unless one is already running.
func Start(dir, executable string) error {
	if err := toggle.EnsurePrivateDir(dir); err != nil {
		return err
	}
	Touch(dir)
	if _, ok := read(dir); ok {
		return nil
	}
	if failed, ok := recentFailure(dir); ok {
		return fmt.Errorf("they failed at %s and are retried after %s; see %s",
			failed.Format("15:04"), failed.Add(failBackoff).Format("15:04"), logPath(dir))
	}
	cmd := exec.Command(executable, "warm")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Stop ends a running supervisor and waits up to wait for it to release its
// servers: the one-shot CLI cannot fit beside them in 4 GiB of VRAM.
func Stop(ctx context.Context, dir string, wait time.Duration) {
	if toggle.EnsurePrivateDir(dir) != nil {
		return
	}
	state, ok := read(dir)
	if !ok || syscall.Kill(state.PID, syscall.SIGTERM) != nil {
		return
	}
	deadline := time.Now().Add(wait)
	for alive(dir) && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Ready waits up to wait for a loading supervisor and returns its state.
func Ready(ctx context.Context, dir string, wait time.Duration) (State, bool) {
	if toggle.EnsurePrivateDir(dir) != nil {
		return State{}, false
	}
	deadline := time.Now().Add(wait)
	for {
		state, ok := read(dir)
		if ok && state.Ready {
			Touch(dir)
			return state, true
		}
		if _, failed := recentFailure(dir); !ok || failed || time.Now().After(deadline) {
			return State{}, false
		}
		select {
		case <-ctx.Done():
			return State{}, false
		case <-time.After(100 * time.Millisecond):
		}
	}
}
