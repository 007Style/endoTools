package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"

	"github.com/007Style/endoTools/internal/launch"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
	"github.com/007Style/endoTools/internal/tui"
	"github.com/007Style/endoTools/internal/update"
)

// isTTY reports whether f is a terminal. It is a variable so tests can fake it.
var isTTY = func(f *os.File) bool { return term.IsTerminal(f.Fd()) }

// termSize is the terminal size, or 0, 0 when unknown.
var termSize = func() (int, int) {
	w, h, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return 0, 0
	}
	return w, h
}

// wantPlain says whether the numbered menu should be used instead of the full
// one (design section 8.11): --plain, NO_COLOR, TERM=dumb, or a small terminal.
func wantPlain(flagPlain bool, w, h int) (bool, string) {
	switch {
	case flagPlain:
		return true, ""
	case os.Getenv("NO_COLOR") != "":
		return true, "NO_COLOR is set"
	case os.Getenv("TERM") == "dumb":
		return true, "TERM=dumb"
	case w > 0 && (w < tui.MinW || h < tui.MinH):
		return true, fmt.Sprintf("the terminal is %dx%d, the full menu needs %dx%d", w, h, tui.MinW, tui.MinH)
	}
	return false, ""
}

// cmdMenu is `endy` with no arguments, or `endy menu`.
func (e *env) cmdMenu(args []string) int {
	fs := flag.NewFlagSet("menu", flag.ContinueOnError)
	fs.SetOutput(e.errw)
	plain := fs.Bool("plain", false, "use the numbered text menu")
	themeName := fs.String("theme", "", "theme for this run: "+strings.Join(tui.ThemeNames, ", "))
	noSplash := fs.Bool("no-splash", false, "skip the splash screen")
	stay := fs.Bool("stay", false, "return to the menu after a tool finishes")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	if *themeName != "" {
		if _, ok := tui.ByName(*themeName); !ok || *themeName == "mono" {
			fmt.Fprintf(e.errw, "endy: unknown theme %q (one of %s)\n", *themeName, strings.Join(tui.ThemeNames, ", "))
			return exitUsage
		}
	}
	// A menu needs a person at a keyboard (design section 7).
	if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		fmt.Fprintln(e.errw, "endy: the menu needs a terminal. For scripts use:\n  endy list              see every tool\n  endy info TOOL         read about one\n  endy run TOOL -- ARGS  run one")
		return exitUsage
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	cfg, _ := h.LoadConfig()
	keepOpen := *stay || cfg.Stay
	for {
		w, hh := termSize()
		usePlain, why := wantPlain(*plain, w, hh)
		var res *tui.Run
		var err error
		if usePlain {
			if why != "" {
				fmt.Fprintln(e.out, "endy: using the plain menu:", why)
			}
			res, err = e.plainMenu(m, h, e.stdin, e.out)
		} else {
			res, err = e.fullMenu(m, h, *themeName, *noSplash)
		}
		if err != nil {
			fmt.Fprintln(e.errw, "endy:", err)
			return exitFound
		}
		if res == nil {
			return exitOK
		}
		code := e.handOff(res, keepOpen)
		if !keepOpen {
			return code
		}
		fmt.Fprint(e.out, "\npress Enter to return to endy ")
		bufio.NewReader(e.stdin).ReadString('\n')
	}
}

func (e *env) fullMenu(m *manifest.Manifest, h *state.Home, themeName string, noSplash bool) (*tui.Run, error) {
	b := newBackend(e, m, h)
	b.themeOverride = themeName != ""
	mono := os.Getenv("NO_COLOR") != ""
	model := tui.New(b, tui.Options{NoSplash: noSplash, Theme: themeName, Mono: mono})
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return nil, err
	}
	return model.Result(), nil
}

// handOff runs what the menu chose. By default it replaces endy, so the user
// lands back at the shell prompt (plan decision 6). With stay it runs a child.
func (e *env) handOff(r *tui.Run, stay bool) int {
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	req, path, err := launch.Build(h, m, e.appsDir, r.Tool, r.Args, stay)
	if err != nil {
		return e.report("run", r.Tool, err)
	}
	if r.Sudo {
		sp, err := exec.LookPath("sudo")
		if err != nil {
			fmt.Fprintln(e.errw, "endy: this needs sudo, which was not found")
			return exitMissing
		}
		req.Argv = append([]string{"sudo", path}, req.Argv[1:]...)
		path = sp
	}
	if err := launch.Record(h, req); err != nil {
		fmt.Fprintln(e.errw, "endy: could not write history.log:", err)
	}
	fmt.Fprintln(e.out, "$ "+state.QuoteArgv(req.Argv)) // the command, so the user learns it
	if stay {
		ctx, cancel := notifyCtx()
		defer cancel()
		code, err := launch.Child(ctx, path, req.Argv, e.stdin, e.out, e.errw)
		if err != nil {
			return e.report("run", req.Tool, err)
		}
		return code
	}
	return e.report("run", req.Tool, e.exec(path, req.Argv))
}

// ── plain menu (design section 8.11) ───────────────────────────────────

// plainMenu is a numbered list. It reads lines from in, so a test can script it.
func (e *env) plainMenu(m *manifest.Manifest, h *state.Home, in io.Reader, out io.Writer) (*tui.Run, error) {
	r := bufio.NewReader(in)
	ask := func(prompt string) (string, bool) {
		fmt.Fprint(out, prompt)
		s, err := r.ReadString('\n')
		if err != nil && s == "" {
			return "", false
		}
		return strings.TrimSpace(s), true
	}
	for {
		st, err := h.Load()
		if err != nil {
			return nil, err
		}
		cats := tui.Catalog(m, e.target, nil)
		up := len(update.Check(m, st))
		fmt.Fprintf(out, "\nendoTools %s", version)
		if up > 0 {
			fmt.Fprintf(out, "  (%d %s available)", up, plural(up, "update"))
		}
		fmt.Fprintln(out)
		fmt.Fprintln(out)
		for i, c := range cats {
			fmt.Fprintf(out, "  %2d) %-12s %d\n", i+1, c.Name, len(c.Tools))
		}
		fmt.Fprintln(out, "   q) quit   /) search   u) upgrade all")
		in1, ok := ask("\nChoose: ")
		if !ok || in1 == "q" {
			return nil, nil
		}
		var tools []*manifest.Tool
		switch {
		case in1 == "u":
			fmt.Fprintln(out, "Run:  endy upgrade")
			continue
		case strings.HasPrefix(in1, "/"):
			q := strings.TrimSpace(strings.TrimPrefix(in1, "/"))
			if q == "" {
				q, _ = ask("Search: ")
			}
			for _, hit := range tui.Search(m, e.target, q, "") {
				tools = append(tools, hit.Tool)
			}
			if len(tools) == 0 {
				fmt.Fprintln(out, "No tool matches.")
				continue
			}
		default:
			n := atoiOr(in1, 0)
			if n < 1 || n > len(cats) {
				fmt.Fprintln(out, "Not a choice. Type a number, /word to search, or q.")
				continue
			}
			tools = cats[n-1].Tools
		}
		if res, done := e.plainTools(tools, st, out, ask); done {
			return res, nil
		}
	}
}

// plainTools lists tools and handles one choice. done is true when the menu
// should end (a tool was chosen to run, or input ended).
func (e *env) plainTools(tools []*manifest.Tool, st *state.State, out io.Writer, ask func(string) (string, bool)) (*tui.Run, bool) {
	for {
		fmt.Fprintln(out)
		for i, t := range tools {
			s, rec := tui.StatusOf(t, st)
			ver := t.Version
			if s != tui.NotInstalled {
				ver = rec.Version
			}
			fmt.Fprintf(out, "  %2d) %-12s %s  %-9s %s\n", i+1, t.Name, s.Glyph(), ver, t.Summary)
		}
		fmt.Fprintln(out, "   b) back")
		c, ok := ask("\nChoose: ")
		if !ok {
			return nil, true
		}
		if c == "b" || c == "" {
			return nil, false
		}
		n := atoiOr(c, 0)
		if n < 1 || n > len(tools) {
			fmt.Fprintln(out, "Not a choice.")
			continue
		}
		t := tools[n-1]
		s, _ := tui.StatusOf(t, st)
		fmt.Fprintf(out, "\n%s %s  %s\n%s\n  usage: %s\n", t.Name, t.Version, t.Title, t.Summary, strings.ReplaceAll(t.Usage, "\n", "\n         "))
		if s == tui.NotInstalled {
			fmt.Fprintf(out, "\nNot installed. To install it:  endy install %s\n", t.Name)
			continue
		}
		if len(t.Examples) > 0 {
			fmt.Fprintln(out, "\nScenarios:")
			for i, ex := range t.Examples {
				fmt.Fprintf(out, "  %d) %-40s %s %s\n", i+1, ex.Title, t.Name, strings.Join(ex.Argv, " "))
			}
		}
		a, ok := ask("\nRun which scenario? (number, Enter for none, or type your own arguments): ")
		if !ok {
			return nil, true
		}
		if a == "" {
			continue
		}
		var args []string
		sudo := t.Traits != nil && t.Traits.NeedsSudo
		if k := atoiOr(a, 0); k >= 1 && k <= len(t.Examples) {
			args, sudo = t.Examples[k-1].Argv, sudo || t.Examples[k-1].Sudo
		} else {
			args = strings.Fields(a)
		}
		cmd := strings.TrimSpace(t.Name + " " + state.QuoteArgv(args))
		if sudo {
			cmd = "sudo " + cmd
		}
		fmt.Fprintf(out, "\nCommand: %s\n", cmd)
		if y, ok := ask("Run? [Y/n]: "); !ok || strings.EqualFold(y, "n") {
			if !ok {
				return nil, true
			}
			continue
		}
		return &tui.Run{Tool: t.Name, Args: args, Sudo: sudo}, true
	}
}

func atoiOr(s string, d int) int {
	n := 0
	if s == "" {
		return d
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return d
		}
		n = n*10 + int(r-'0')
	}
	return n
}
