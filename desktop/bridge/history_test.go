package bridge

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pyHistory runs the real scripts/vox_history.py against the test's XDG dirs.
func pyHistory(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	script, err := filepath.Abs("../../scripts/vox_history.py")
	must(t, err)
	cmd := exec.Command("python3", append([]string{script}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("vox_history.py %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// The Go store and vox_history.py must read, write and lock the same file the
// same way: the controller appends with Python while the app deletes with Go.
func TestHistoryMatchesPythonStore(t *testing.T) {
	needPython(t)
	fakeEngine(t)
	path := historyFile(nil)
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	// A legacy entry without an id, then two appended by Python.
	write(t, path, `{"timestamp":"2026-01-01T09:00:00+00:00","text":"legacy ação"}`+"\n")
	pyHistory(t, "first", "append")
	pyHistory(t, "second\nline", "append")

	var py []historyEntry
	must(t, json.Unmarshal([]byte(pyHistory(t, "", "list")), &py))
	goEntries, err := readHistoryFile(path)
	must(t, err)
	if len(py) != 3 || len(goEntries) != 3 {
		t.Fatalf("python %d entries, go %d", len(py), len(goEntries))
	}
	for i, e := range goEntries { // Go is oldest first, Python's list newest first
		if p := py[len(py)-1-i]; e.ID != p.ID || e.Text != p.Text {
			t.Fatalf("entry %d: go %+v, python %+v", i, e, p)
		}
	}

	must(t, deleteHistoryEntry(path, goEntries[0].ID)) // the legacy one, by its derived id
	must(t, json.Unmarshal([]byte(pyHistory(t, "", "list")), &py))
	if len(py) != 2 || py[0].Text != "second\nline" || py[1].Text != "first" {
		t.Fatalf("after go delete, python lists %+v", py)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("history file mode after rewrite: %v %v", info.Mode(), err)
	}

	must(t, clearHistoryFile(path))
	if out := pyHistory(t, "", "list"); strings.TrimSpace(out) != "[]" {
		t.Fatalf("after go clear, python lists %s", out)
	}
}

func TestHistoryLockBlocksPython(t *testing.T) {
	needPython(t)
	fakeEngine(t)
	path := historyFile(nil)
	unlock, err := lockHistory(filepath.Dir(path))
	must(t, err)

	done := make(chan struct{})
	go func() {
		pyHistory(t, "waited", "append")
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("python appended while the Go lock was held")
	case <-time.After(400 * time.Millisecond):
	}
	unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("python never appended after unlock")
	}
	entries, err := readHistoryFile(path)
	must(t, err)
	if len(entries) != 1 || entries[0].Text != "waited" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestSystemToolIsRootOwned(t *testing.T) {
	path, err := systemTool("python3")
	if err != nil {
		t.Skip(err)
	}
	if !rootOnly(path) || !strings.HasPrefix(path, "/usr/") {
		t.Fatalf("untrusted interpreter %s", path)
	}
}
