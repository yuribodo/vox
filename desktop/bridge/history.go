package bridge

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// The history store, in Go, compatible with scripts/vox_history.py: the same
// history.jsonl, the same flock(2) on history.lock (Python's fcntl.flock is
// flock(2) too, so both serialize against each other), the same ids and the
// same atomic 0600 rewrite. Native so the bridge never runs an interpreter
// found through PATH with transcripts in its hands.

const maxHistoryEntries = 50 // vox_history.MAX_ENTRIES

type historyEntry struct {
	ID        string `json:"id,omitempty"`
	Timestamp string `json:"timestamp"`
	Text      string `json:"text"`
}

// ownedBy reports whether info belongs to the current user.
func ownedBy(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// lockHistory takes the exclusive lock vox_history.locked takes, creating the
// private directory like ensure_private_dir. Call the returned func to unlock.
func lockHistory(dir string) (func(), error) {
	if info, err := os.Lstat(dir); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("refusing symlink history directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || !ownedBy(info) {
		return nil, errors.New("history directory is not a private directory of this user")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	fd, err := syscall.Open(filepath.Join(dir, "history.lock"), syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "history.lock")
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || !ownedBy(info) {
		f.Close()
		return nil, errors.New("history lock is not a private regular file")
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil // closing releases the flock
}

// entryID is vox_history.entry_id: entries from before ids existed get a
// stable id from their timestamp and text.
func entryID(e historyEntry) string {
	if e.ID != "" {
		return e.ID
	}
	sum := sha256.Sum256([]byte(e.Timestamp + "\x00" + e.Text))
	return hex.EncodeToString(sum[:])[:32]
}

// readHistoryFile is vox_history.read_entries: oldest first, bad lines skipped.
func readHistoryFile(path string) ([]historyEntry, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), filepath.Base(path))
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || !ownedBy(info) {
		return nil, errors.New("history file is not a private regular file")
	}
	var entries []historyEntry
	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 64*1024), 2<<20) // a line holds up to 1 MiB of text, escaped
	for scan.Scan() {
		var e historyEntry
		if json.Unmarshal(scan.Bytes(), &e) != nil || e.Text == "" {
			continue
		}
		e.ID = entryID(e)
		entries = append(entries, e)
	}
	return entries, scan.Err()
}

// writeHistoryFile is vox_history.write_entries: newest maxHistoryEntries,
// fsynced to a 0600 temp file in the same directory, then renamed over.
func writeHistoryFile(path string, entries []historyEntry) error {
	if len(entries) > maxHistoryEntries {
		entries = entries[len(entries)-maxHistoryEntries:]
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, e := range entries {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".history.*") // created 0600
	if err != nil {
		return err
	}
	if _, err = temp.Write(buf.Bytes()); err == nil {
		err = temp.Sync()
	}
	if cerr := temp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		os.Remove(temp.Name())
	}
	return err
}

// deleteHistoryEntry removes every entry with this id; gone is not an error.
func deleteHistoryEntry(path, id string) error {
	if _, err := os.Lstat(filepath.Dir(path)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	unlock, err := lockHistory(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer unlock()
	entries, err := readHistoryFile(path)
	if err != nil {
		return err
	}
	kept := entries[:0]
	for _, e := range entries {
		if e.ID != id {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(entries) {
		return nil
	}
	return writeHistoryFile(path, kept)
}

// clearHistoryFile is vox_history.clear.
func clearHistoryFile(path string) error {
	if _, err := os.Lstat(filepath.Dir(path)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	unlock, err := lockHistory(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
