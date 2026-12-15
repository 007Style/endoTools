// Package state owns everything endy keeps under ~/.endotools: the directory
// layout, state.json, config.toml and history.log (design section 4).
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Home is the root of endy's files.
type Home struct{ Root string }

// DefaultRoot is $ENDOTOOLS_HOME, else ~/.endotools.
func DefaultRoot() (string, error) {
	if r := os.Getenv("ENDOTOOLS_HOME"); r != "" {
		return r, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".endotools"), nil
}

// Open returns a Home and creates its directories.
func Open(root string) (*Home, error) {
	h := &Home{Root: root}
	for _, d := range []string{h.Bin(), h.ToolsDir(), h.Cache(), h.Tmp()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	return h, nil
}

func (h *Home) Bin() string          { return filepath.Join(h.Root, "bin") }
func (h *Home) ToolsDir() string     { return filepath.Join(h.Root, "tools") }
func (h *Home) Cache() string        { return filepath.Join(h.Root, "cache") }
func (h *Home) Tmp() string          { return filepath.Join(h.Root, "tmp") }
func (h *Home) StatePath() string    { return filepath.Join(h.Root, "state.json") }
func (h *Home) ConfigPath() string   { return filepath.Join(h.Root, "config.toml") }
func (h *Home) HistoryPath() string  { return filepath.Join(h.Root, "history.log") }
func (h *Home) Tool(n string) string { return filepath.Join(h.ToolsDir(), n) }

// Version is the payload directory of one installed version.
func (h *Home) Version(name, v string) string { return filepath.Join(h.Tool(name), v) }

// Current is the symlink naming the active version directory.
func (h *Home) Current(name string) string { return filepath.Join(h.Tool(name), "current") }

// Previous is the symlink naming the version rollback restores.
func (h *Home) Previous(name string) string { return filepath.Join(h.Tool(name), "previous") }

// Installed is what state.json remembers about one tool.
type Installed struct {
	Version     string   `json:"version"`
	Pinned      bool     `json:"pinned"`
	InstalledAt string   `json:"installed_at"`
	Verified    bool     `json:"verified"`
	Bins        []string `json:"bins,omitempty"`
}

// State is state.json.
type State struct {
	Version         int                  `json:"version"`
	Installed       map[string]Installed `json:"installed"`
	Favourites      []string             `json:"favourites"`
	LastUpdateCheck string               `json:"last_update_check,omitempty"`
	LastArgs        map[string][]string  `json:"last_args,omitempty"`
	LastMode        map[string]string    `json:"last_mode,omitempty"`
	SeenTools       []string             `json:"seen_tools,omitempty"`
}

const stateVersion = 1

// New returns an empty state.
func New() *State {
	return &State{Version: stateVersion, Installed: map[string]Installed{},
		Favourites: []string{}, LastArgs: map[string][]string{}}
}

// Mask stands in for a secret value wherever a command is shown or logged.
const Mask = "•••"

// Last returns the arguments a tool was last run with, and the mode they were
// for ("" when the tool has none). ok is false when it was never run from the
// menu. Secrets are never stored (design section 2.4).
func (s *State) Last(tool string) (mode string, argv []string, ok bool) {
	argv, ok = s.LastArgs[tool]
	return s.LastMode[tool], argv, ok
}

// SetLast remembers how a tool was last run. Running with nothing forgets the
// old entry: "no arguments" is not worth offering back.
func (s *State) SetLast(tool, mode string, argv []string) {
	delete(s.LastArgs, tool)
	delete(s.LastMode, tool)
	if len(argv) == 0 {
		return
	}
	if s.LastArgs == nil {
		s.LastArgs = map[string][]string{}
	}
	s.LastArgs[tool] = append([]string{}, argv...)
	if mode != "" {
		if s.LastMode == nil {
			s.LastMode = map[string]string{}
		}
		s.LastMode[tool] = mode
	}
}

// Load reads state.json. A missing file is an empty state. A newer file
// version is refused so an old endy never rewrites data it does not understand.
func (h *Home) Load() (*State, error) {
	b, err := os.ReadFile(h.StatePath())
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	s := New()
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w (move it aside to start fresh)", h.StatePath(), err)
	}
	if s.Version > stateVersion {
		return nil, fmt.Errorf("%s is version %d, this endy understands %d: upgrade endy", h.StatePath(), s.Version, stateVersion)
	}
	if s.Installed == nil {
		s.Installed = map[string]Installed{}
	}
	if s.LastArgs == nil {
		s.LastArgs = map[string][]string{}
	}
	return s, nil
}

// Save writes state.json through a temp file and rename, so a crash cannot
// leave half a file.
func (h *Home) Save(s *State) error {
	s.Version = stateVersion
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(h.StatePath(), append(b, '\n'), 0o644)
}

// WriteFileAtomic writes data to a temp file beside path, syncs it, and renames.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(name)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chmod(perm); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// Names returns installed tool names, sorted.
func (s *State) Names() []string {
	n := make([]string, 0, len(s.Installed))
	for k := range s.Installed {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// Now is replaceable in tests.
var Now = func() time.Time { return time.Now().UTC() }

// Stamp is the current time in the format state.json uses.
func Stamp() string { return Now().Format(time.RFC3339) }

// ── history.log ────────────────────────────────────────────────────────

const historyLimit = 1 << 20 // 1 MiB

// Quote shell-quotes one word so a history line can be pasted into a shell.
func Quote(s string) string {
	if s == Mask {
		return s
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:@%+,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// QuoteArgv joins an argv into one shell-safe line.
func QuoteArgv(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return strings.Join(q, " ")
}

// AppendHistory writes one tab-separated line: time, tool, version, cwd,
// command. It rotates at 1 MiB, keeping one previous file. Tabs and newlines
// in fields are replaced so a line is always one record.
func (h *Home) AppendHistory(tool, version, cwd string, argv []string) error {
	if fi, err := os.Stat(h.HistoryPath()); err == nil && fi.Size() >= historyLimit {
		if err := os.Rename(h.HistoryPath(), h.HistoryPath()+".1"); err != nil {
			return err
		}
	}
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
	line := strings.Join([]string{Stamp(), clean.Replace(tool), clean.Replace(version),
		clean.Replace(cwd), clean.Replace(QuoteArgv(argv))}, "\t") + "\n"
	f, err := os.OpenFile(h.HistoryPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line)
	return err
}

// HistoryEntry is one parsed line of history.log.
type HistoryEntry struct {
	Time    string
	Tool    string
	Version string
	Cwd     string
	Command string
}

// History returns the newest-first entries, at most limit (0 means all).
func (h *Home) History(limit int) ([]HistoryEntry, error) {
	b, err := os.ReadFile(h.HistoryPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	var out []HistoryEntry
	for i := len(lines) - 1; i >= 0; i-- {
		f := strings.SplitN(lines[i], "\t", 5)
		if len(f) != 5 {
			continue
		}
		out = append(out, HistoryEntry{f[0], f[1], f[2], f[3], f[4]})
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out, nil
}
