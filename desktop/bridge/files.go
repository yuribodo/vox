package bridge

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// runtimeDir matches toggle.DefaultStateDir.
func runtimeDir() string {
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" && filepath.IsAbs(runtime) && filepath.Clean(runtime) != "/" {
		return filepath.Join(runtime, "vox")
	}
	return filepath.Join(os.TempDir(), "vox-"+strconv.Itoa(os.Getuid()))
}

// envFile matches load_vox_env in scripts/vox-env.sh.
func envFile() string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(config, "vox", "env")
}

// historyFile matches history_file in scripts/vox_history.py; "" means disabled.
func historyFile(config map[string]string) string {
	value, set := os.LookupEnv("VOX_HISTORY")
	if !set {
		value = config["VOX_HISTORY"]
	}
	if value == "0" {
		return ""
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !strings.HasPrefix(data, "/") || data == "/" {
		home := os.Getenv("HOME")
		if !strings.HasPrefix(home, "/") || home == "/" {
			return ""
		}
		data = home + "/.local/share"
	}
	return filepath.Join(data, "vox", "history.jsonl")
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// stamp notices a file being written, replaced or removed.
type stamp struct {
	seen, exists bool
	mod, size    int64
	ino          uint64
}

func (s *stamp) update(path string) bool {
	next := stamp{seen: true}
	if info, err := os.Stat(path); err == nil {
		next.exists, next.mod, next.size = true, info.ModTime().UnixNano(), info.Size()
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			next.ino = st.Ino
		}
	}
	changed := next != *s
	*s = next
	return changed
}

// wavLevel is the RMS of the last 4 KiB of the 16-bit PCM WAV being
// recorded, scaled like scripts/vox-overlay.py.
func wavLevel(dir, path string) float64 {
	// recording.json names the WAV; only read one inside the runtime directory.
	if path == "" || filepath.Dir(filepath.Clean(path)) != filepath.Clean(dir) {
		return 0
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return 0
	}
	defer file.Close()
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return 0
	}
	start := max(44, size-4096)
	if size <= start {
		return 0
	}
	data := make([]byte, size-start)
	n, _ := file.ReadAt(data, start)
	samples := n / 2
	if samples == 0 {
		return 0
	}
	var sum float64
	for i := range samples {
		sample := float64(int16(binary.LittleEndian.Uint16(data[2*i:])))
		sum += sample * sample
	}
	return loudness(math.Sqrt(sum / float64(samples)))
}

// loudness maps an RMS to 0..1 on a decibel scale, so a quiet room reads 0, speech
// about half and a shout 1: on a linear scale normal speech barely moved the meter.
func loudness(rms float64) float64 {
	const floor, top = -58.0, -12.0 // dBFS
	if rms <= 0 {
		return 0
	}
	db := 20 * math.Log10(rms/32768)
	return math.Max(0, math.Min(1, (db-floor)/(top-floor)))
}

var (
	envLine = regexp.MustCompile(`^[[:space:]]*(export[[:space:]]+)?(VOX_[A-Z0-9_]+)=(.*)$`)
	envKey  = regexp.MustCompile(`^VOX_[A-Z0-9_]+$`)
)

// readEnv parses the env file like load_vox_env: only VOX_NAME=value lines,
// first one wins, and a file that is not the user's private regular file is
// ignored.
func readEnv(path string) map[string]string {
	config := map[string]string{}
	info, err := os.Lstat(path)
	if err != nil || !private(info) {
		return config
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return config
	}
	for _, line := range strings.Split(string(data), "\n") {
		if m := envLine.FindStringSubmatch(line); m != nil {
			if _, ok := config[m[2]]; !ok {
				config[m[2]] = m[3]
			}
		}
	}
	return config
}

// private is load_vox_env's trust check: a regular file of the user's that
// others cannot write.
func private(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0o022 == 0 && int(st.Uid) == os.Getuid()
}

// setEnvLine returns the env file content with key set (value != nil) or
// removed, every other line kept as it was.
func setEnvLine(data, key string, value *string) string {
	var lines []string
	if data != "" {
		lines = strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	}
	out := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		if m := envLine.FindStringSubmatch(line); m == nil || m[2] != key {
			out = append(out, line)
		} else if value != nil {
			// Set in place of the first; later duplicates go: the loader keeps the first one.
			out = append(out, key+"="+*value)
			value = nil
		}
	}
	if value != nil {
		out = append(out, key+"="+*value)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// writeEnv sets (value != nil) or removes key, keeping every other line, and
// replaces the file atomically with a 0600 copy.
func writeEnv(path, key string, value *string) error {
	if !envKey.MatchString(key) {
		return errors.New("setting name must look like VOX_NAME")
	}
	if value != nil && strings.ContainsAny(*value, "\r\n\x00") {
		return errors.New("setting value must be one line")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Rewriting an untrusted file as 0600 would make the loader trust its lines.
	if info, err := os.Lstat(path); err == nil && !private(info) {
		return errors.New("refusing to rewrite a settings file that is not yours or is writable by others")
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return writePrivate(path, setEnvLine(string(data), key, value))
}

// writePrivate replaces path atomically with a 0600 file holding content.
func writePrivate(path, content string) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.WriteString(content); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
