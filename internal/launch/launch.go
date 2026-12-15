// Package launch turns "run this tool" into a process (design section 7). It
// resolves the command, writes history.log, then either replaces the endy
// process (Unix) or runs a child. It has no UI imports.
package launch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// Request is what the TUI or `endy run` hands to Start.
type Request struct {
	Tool    string   // manifest name, for history and messages
	Version string   // installed version, for history
	Argv    []string // Argv[0] is the command name as the user would type it
	Stay    bool     // run as a child and come back, instead of replacing endy
	// Secret holds indexes into Argv whose values must never be written to
	// history.log or echoed (design section 2.4). The real value is still passed.
	Secret []int
}

// Shown is Argv with secret values masked, for history and the echoed command.
func (r Request) Shown() []string {
	out := append([]string(nil), r.Argv...)
	for _, i := range r.Secret {
		if i >= 0 && i < len(out) {
			out[i] = state.Mask
		}
	}
	return out
}

// ErrNotFound means the command is neither in endy's bin nor on PATH.
var ErrNotFound = errors.New("command not found")

// ErrBroken means endy's link exists but points at something that is gone.
var ErrBroken = errors.New("link points at a file that no longer exists")

// ErrUnknownTool means the name matches no manifest tool or command.
var ErrUnknownTool = errors.New("no such tool")

// Lookup finds a tool by manifest name or by the name of one of its commands
// and returns the command to run. A tool with several commands (qcrypt) yields
// its first unless name is one of the others.
func Lookup(m *manifest.Manifest, name string) (*manifest.Tool, string, error) {
	if t := m.Find(name); t != nil {
		if len(t.Install.Bins) > 0 {
			return t, t.Install.Bins[0].Name, nil
		}
		return t, "", nil // an app: it has no command, only a bundle
	}
	for i := range m.Tools {
		for _, b := range m.Tools[i].Install.Bins {
			if b.Name == name {
				return &m.Tools[i], name, nil
			}
		}
	}
	return nil, "", fmt.Errorf("%q: %w", name, ErrUnknownTool)
}

// Resolve finds the executable for a command. endy's own bin directory wins,
// so an installed tool is the one that runs even when a system command has the
// same name. PATH is the fallback for tools installed some other way.
func Resolve(h *state.Home, name string) (string, error) {
	cands := []string{filepath.Join(h.Bin(), name)}
	if runtime.GOOS == "windows" {
		cands = append(cands, filepath.Join(h.Bin(), name+".exe"))
	}
	for _, p := range cands {
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("%s: %w", p, ErrBroken)
		}
		return p, nil
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("%s: %w", name, ErrNotFound)
}

// Build makes the Request for `endy run tool args...`. An app is opened with
// the macOS `open` command because it has no command line of its own.
// A tool name that is one of a tool's commands (qdecrypt) runs that command.
func Build(h *state.Home, m *manifest.Manifest, appsDir, name string, args []string, stay bool) (Request, string, error) {
	return BuildBin(h, m, appsDir, name, "", args, stay)
}

// BuildBin is Build with the command named. bin must be one of the tool's own
// commands (a form mode picks qencrypt or qdecrypt); "" means the default.
func BuildBin(h *state.Home, m *manifest.Manifest, appsDir, name, bin string, args []string, stay bool) (Request, string, error) {
	t, cmd, err := Lookup(m, name)
	if err != nil {
		return Request{}, "", err
	}
	if bin != "" {
		ok := false
		for _, b := range t.Install.Bins {
			ok = ok || b.Name == bin
		}
		if !ok {
			return Request{}, "", fmt.Errorf("%s has no command %q", t.Name, bin)
		}
		cmd = bin
	}
	st, err := h.Load()
	if err != nil {
		return Request{}, "", err
	}
	ver := st.Installed[t.Name].Version
	req := Request{Tool: t.Name, Version: ver, Stay: stay}
	switch t.Install.Kind {
	case manifest.KindDMG, manifest.KindApp:
		if len(args) > 0 {
			return Request{}, "", fmt.Errorf("%s is an app and takes no arguments", t.Name)
		}
		app, err := appPath(appsDir, t)
		if err != nil {
			return Request{}, "", err
		}
		req.Argv = []string{"open", "-a", app}
		p, err := exec.LookPath("open")
		return req, p, err
	}
	p, err := Resolve(h, cmd)
	if err != nil {
		return Request{}, "", err
	}
	req.Argv = append([]string{cmd}, args...)
	req.Secret = secretIndexes(t, req.Argv)
	return req, p, nil
}

// StripSecrets removes every secret flag and its value from args (the
// arguments after the command name). The last-used arguments are saved from
// this, so a password never reaches state.json.
func StripSecrets(t *manifest.Tool, args []string) []string {
	argv := append([]string{""}, args...)
	drop := map[int]bool{}
	for _, i := range secretIndexes(t, argv) {
		drop[i], drop[i-1] = true, true
	}
	var out []string
	for i, a := range argv {
		if i > 0 && !drop[i] {
			out = append(out, a)
		}
	}
	return out
}

// secretIndexes finds the values of flags the manifest marks secret. It works
// from the manifest, not from what the caller says, so `endy run` and the menu
// mask the same things.
func secretIndexes(t *manifest.Tool, argv []string) []int {
	var out []int
	for i := 1; i+1 < len(argv); i++ {
		if f := t.FlagByToken(argv[i]); f != nil && f.Secret && strings.HasPrefix(argv[i], "-") {
			out = append(out, i+1)
			i++
		}
	}
	return out
}

func appPath(appsDir string, t *manifest.Tool) (string, error) {
	p := filepath.Join(appsDir, t.Install.App)
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("%s: %w", p, ErrNotFound)
	}
	return p, nil
}

// Record appends the run to history.log. It happens before the exec, because
// after a successful exec endy no longer exists to do it.
func Record(h *state.Home, req Request) error {
	cwd, _ := os.Getwd()
	return h.AppendHistory(req.Tool, req.Version, cwd, req.Shown())
}

// Child runs the command as a child process and returns its exit code. A
// command that cannot start is an error, not an exit code.
func Child(ctx context.Context, path string, argv []string, in io.Reader, out, errw io.Writer) (int, error) {
	c := exec.CommandContext(ctx, path, argv[1:]...)
	c.Args = argv
	c.Stdin, c.Stdout, c.Stderr = in, out, errw
	err := c.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return 0, err
	}
	return 0, nil
}
