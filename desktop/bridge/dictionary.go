package bridge

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Dictionary is ~/.config/vox/vocabulary.txt and replacements.txt as the
// engine reads them: every non-blank vocabulary line is one phrase of
// Whisper's prompt (asr.whisperPrompt), and replacements are
// polish.ParseRules lines. Both lists are in file order.
type Dictionary struct {
	Vocabulary   []string      `json:"vocabulary"`
	Replacements []Replacement `json:"replacements"`
}

// Replacement is one "heard => wanted" rule (Replacement in types.ts).
type Replacement struct {
	Heard  string `json:"heard"`
	Wanted string `json:"wanted"`
}

const (
	vocabularyLimit   = 16 * 1024 // whisperPrompt fails the dictation on a larger file
	replacementsLimit = 64 * 1024 // polish.LoadRules reads no further
)

// configDir matches polish.ConfigDir.
func configDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "vox")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "vox")
}

func vocabularyFile() string   { return filepath.Join(configDir(), "vocabulary.txt") }
func replacementsFile() string { return filepath.Join(configDir(), "replacements.txt") }

// squash collapses whitespace like strings.Fields (squash in dictionary.ts).
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// parseRule reads a line like polish.ParseRules; ok is false for blank,
// comment and malformed lines.
func parseRule(line string) (r Replacement, ok bool) {
	text := strings.TrimSpace(line)
	if text == "" || strings.HasPrefix(text, "#") {
		return r, false
	}
	heard, wanted, found := strings.Cut(text, "=>")
	r = Replacement{Heard: squash(heard), Wanted: strings.TrimSpace(wanted)}
	return r, found && r.Heard != "" && r.Wanted != ""
}

// readDictionary shows what the engine reads; a file that cannot be read or
// is not trusted shows as empty.
func readDictionary() Dictionary {
	d := Dictionary{Vocabulary: []string{}, Replacements: []Replacement{}}
	for _, line := range readLines(vocabularyFile(), vocabularyLimit) {
		if word := squash(line); word != "" {
			d.Vocabulary = append(d.Vocabulary, word)
		}
	}
	for _, line := range readLines(replacementsFile(), replacementsLimit) {
		if r, ok := parseRule(line); ok {
			d.Replacements = append(d.Replacements, r)
		}
	}
	return d
}

// readPrivate reads at most limit bytes of path, refusing, like the env
// loader, a file that is not the user's regular file or that others can
// write. A missing file reads as empty.
func readPrivate(path string, limit int64) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !private(info) {
		return nil, errors.New("refusing a file that is not yours or is writable by others")
	}
	return io.ReadAll(io.LimitReader(file, limit))
}

func readLines(path string, limit int64) []string {
	data, _ := readPrivate(path, limit)
	return strings.Split(string(data), "\n")
}

// editLines replaces path, atomically and 0600, with edit's version of its
// lines. Lines edit does not touch (comments, unknown lines) stay as they are.
func editLines(path string, limit int, edit func([]string) ([]string, error)) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := readPrivate(path, int64(limit)+1)
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("the file is too large for the engine to read; edit it by hand")
	}
	var lines []string
	if len(data) > 0 {
		lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	if lines, err = edit(lines); err != nil {
		return err
	}
	content := ""
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	if len(content) > limit {
		return errors.New("the file would be too large for the engine to read")
	}
	return writePrivate(path, content)
}

// AddWord appends a vocabulary phrase, refusing an empty one or one already
// there in any case (as the Dictionary screen does).
func (b *Bridge) AddWord(word string) error {
	word = squash(word)
	if word == "" {
		return errors.New("empty word")
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return editLines(vocabularyFile(), vocabularyLimit, func(lines []string) ([]string, error) {
		for _, line := range lines {
			if strings.EqualFold(squash(line), word) {
				return nil, errors.New("already in the vocabulary")
			}
		}
		return append(lines, word), nil
	})
}

// RemoveWord deletes every line holding the phrase.
func (b *Bridge) RemoveWord(word string) error {
	word = squash(word)
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return editLines(vocabularyFile(), vocabularyLimit, func(lines []string) ([]string, error) {
		return deleteLines(lines, func(line string) bool { return squash(line) == word }), nil
	})
}

// AddReplacement appends "heard => wanted", refusing what replacementProblem
// in dictionary.ts refuses: a line ParseRules would reject or skip, or a
// second rule for the same heard phrase.
func (b *Bridge) AddReplacement(heard, wanted string) error {
	r := Replacement{Heard: squash(heard), Wanted: strings.TrimSpace(wanted)}
	switch {
	case r.Heard == "" || r.Wanted == "":
		return errors.New("fill in both what Whisper hears and what to write")
	case strings.Contains(r.Heard, "=>"):
		return errors.New(`"=>" can't be part of what Whisper hears`)
	case strings.HasPrefix(r.Heard, "#"):
		return errors.New(`what Whisper hears can't start with "#"`)
	case strings.ContainsAny(r.Wanted, "\r\n\x00"):
		return errors.New("what to write must be one line")
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return editLines(replacementsFile(), replacementsLimit, func(lines []string) ([]string, error) {
		for _, line := range lines {
			if old, ok := parseRule(line); ok && strings.EqualFold(old.Heard, r.Heard) {
				return nil, errors.New("there is already a replacement for that")
			}
		}
		return append(lines, r.Heard+" => "+r.Wanted), nil
	})
}

// RemoveReplacement deletes every rule for the heard phrase.
func (b *Bridge) RemoveReplacement(heard string) error {
	heard = squash(heard)
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return editLines(replacementsFile(), replacementsLimit, func(lines []string) ([]string, error) {
		return deleteLines(lines, func(line string) bool {
			r, ok := parseRule(line)
			return ok && r.Heard == heard
		}), nil
	})
}

func deleteLines(lines []string, match func(string) bool) []string {
	kept := lines[:0]
	for _, line := range lines {
		if !match(line) {
			kept = append(kept, line)
		}
	}
	return kept
}
