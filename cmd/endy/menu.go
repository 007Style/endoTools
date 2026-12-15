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

	"github.com/007Style/endoTools/internal/form"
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
	req, path, err := launch.BuildBin(h, m, e.appsDir, r.Tool, r.Bin, r.Args, stay)
	if err != nil {
		code := e.report("run", r.Tool, err)
		if code == exitMissing {
			fmt.Fprintf(e.errw, "endy: try: endy install %s\n", r.Tool)
		}
		return code
	}
	e.remember(m, h, r)
	if r.Sudo {
		sp, err := exec.LookPath("sudo")
		if err != nil {
			fmt.Fprintln(e.errw, "endy: this needs sudo, which was not found")
			return exitMissing
		}
		req.Argv = append([]string{"sudo", path}, req.Argv[1:]...)
		for i := range req.Secret {
			req.Secret[i]++ // "sudo" and the path now come first and the command name is gone
		}
		path = sp
	}
	if err := launch.Record(h, req); err != nil {
		fmt.Fprintln(e.errw, "endy: could not write history.log:", err)
	}
	fmt.Fprintln(e.out, "$ "+state.QuoteArgv(req.Shown())) // the command, so the user learns it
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
		if res, done := e.plainTools(h, tools, st, out, ask); done {
			return res, nil
		}
	}
}

// plainTools lists tools and handles one choice. done is true when the menu
// should end (a tool was chosen to run, or input ended).
func (e *env) plainTools(h *state.Home, tools []*manifest.Tool, st *state.State, out io.Writer, ask func(string) (string, bool)) (*tui.Run, bool) {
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
		sc := tui.Scenarios(t, st, e.rememberFlags(h))
		fmt.Fprintln(out, "\nScenarios:")
		for i, x := range sc {
			fmt.Fprintf(out, "  %d) %-40s %s\n", i+1, x.Title, x.Command(t))
		}
		if len(sc) == 0 { // an app: it just opens
			if y, ok := ask("\nOpen it? [Y/n]: "); !ok || strings.EqualFold(y, "n") {
				if !ok {
					return nil, true
				}
				continue
			}
			return &tui.Run{Tool: t.Name}, true
		}
		a, ok := ask("\nWhich scenario? (number, Enter for none): ")
		if !ok {
			return nil, true
		}
		k := atoiOr(a, 0)
		if a == "" || k < 1 || k > len(sc) {
			if a != "" {
				fmt.Fprintln(out, "Not a choice.")
			}
			continue
		}
		res, ok, done := e.plainForm(t, sc[k-1], out, ask)
		if done {
			return nil, true
		}
		if ok {
			return res, true
		}
	}
}

// plainForm is the flag form for a terminal without a full-screen menu
// (design section 8.11): one question per row, then the command, then
// "Run? [Y/n]". It uses the same form package as the full menu, so both
// validate and quote the same way. done is true when input ended.
func (e *env) plainForm(t *manifest.Tool, sc tui.Scenario, out io.Writer, ask func(string) (string, bool)) (res *tui.Run, ok, done bool) {
	goos := e.target.OS
	var spec *form.Spec
	var vals form.Values
	var notes []string
	switch {
	case sc.Kind == tui.ScenCustom:
		mode := ""
		if len(t.Modes) > 1 {
			fmt.Fprintln(out, "\nHow do you want to use it?")
			for i, md := range t.Modes {
				fmt.Fprintf(out, "  %d) %s\n", i+1, md.Title)
			}
			a, more := ask("Choose [1]: ")
			if !more {
				return nil, false, true
			}
			n := atoiOr(a, 1)
			if n < 1 || n > len(t.Modes) {
				fmt.Fprintln(out, "Not a choice.")
				return nil, false, false
			}
			mode = t.Modes[n-1].Name
		}
		spec, _ = form.New(t, mode, goos)
		vals = form.Values{}
	case sc.Kind == tui.ScenLast && sc.Mode != "":
		spec, _ = form.New(t, sc.Mode, goos)
		vals, notes = spec.Seed(sc.Argv)
	default:
		spec, vals, notes = form.Fit(t, sc.Argv, goos)
	}
	for _, n := range notes {
		fmt.Fprintln(out, "  (not filled in:", n+")")
	}
	sudo := sc.Sudo || spec.NeedsSudo()
	if sc.Kind == tui.ScenCustom && len(spec.Fields) > 0 {
		fmt.Fprintln(out, "\n[brackets] show what is set, or the tool's own default (which is not passed). Enter keeps it; a single - clears it.")
	}
	if sc.Kind == tui.ScenCustom {
		// Questions are asked for every row only when the user is building the
		// command; an example is already filled in and goes straight to Run?.
		for i := 0; i < len(spec.Fields); i++ {
			f := spec.Fields[i]
			ans, more := ask(plainQuestion(f, vals[f.Key]))
			if !more {
				return nil, false, true
			}
			if msg := plainAnswer(&f, vals, ans); msg != "" {
				fmt.Fprintln(out, "  "+msg)
				i-- // ask the same question again
			}
		}
	}
	for {
		if errs := spec.Validate(vals); len(errs) > 0 {
			fmt.Fprintln(out, "\nCannot run yet: "+form.Describe(errs))
			f := spec.Fields[spec.Index(errs[0].Key)]
			ans, more := ask(plainQuestion(f, vals[f.Key]))
			if !more {
				return nil, false, true
			}
			if msg := plainAnswer(&f, vals, ans); msg != "" {
				fmt.Fprintln(out, "  "+msg)
			}
			continue
		}
		break
	}
	args, _ := spec.Argv(vals)
	fmt.Fprintf(out, "\nCommand: %s\n", spec.Preview(vals, sudo))
	prompt := "Run? [Y/n]: "
	if spec.Destructive() {
		prompt = "This tool changes things. Run? [y/N]: "
	}
	y, more := ask(prompt)
	if !more {
		return nil, false, true
	}
	yes := strings.EqualFold(y, "y") || (y == "" && !spec.Destructive())
	if !yes {
		return nil, false, false
	}
	return &tui.Run{Tool: t.Name, Args: args, Sudo: sudo, Mode: spec.ModeName(), Bin: spec.Bin()}, true, false
}

// plainQuestion is "-full PCT [90]:" for one row.
func plainQuestion(f form.Field, cur string) string {
	switch {
	case f.IsBool():
		d := "n"
		if cur == "true" {
			d = "y"
		}
		return fmt.Sprintf("%s  %s? [%s]: ", f.Label, f.Help, d)
	}
	hint := f.Arg
	if f.IsArg {
		hint = f.Label
	}
	if len(f.Choices) > 0 {
		hint = strings.Join(f.Choices, "|")
	}
	show := cur
	if f.Secret && cur != "" {
		show = "set"
	}
	if show == "" {
		show = f.Default
	}
	req := ""
	if f.Required {
		req = " (required)"
	}
	if f.Multi {
		req += " (several, quote any with spaces)"
	}
	return fmt.Sprintf("%s %s%s [%s]: ", f.Label, hint, req, show)
}

// plainAnswer applies one answer to vals. It returns a message when the answer
// was not understood, and the question should be asked again.
func plainAnswer(f *form.Field, vals form.Values, ans string) string {
	if f.IsBool() {
		switch strings.ToLower(ans) {
		case "":
		case "y", "yes":
			vals[f.Key] = "true"
		case "n", "no":
			delete(vals, f.Key)
		default:
			return "answer y or n"
		}
		return ""
	}
	switch ans {
	case "":
		return ""
	case "-":
		delete(vals, f.Key)
		return ""
	}
	old, had := vals[f.Key]
	vals[f.Key] = ans
	if msg := plainCheck(f, vals); msg != "" {
		if had {
			vals[f.Key] = old
		} else {
			delete(vals, f.Key)
		}
		return msg
	}
	return ""
}

// plainCheck validates only the row just answered, so one wrong answer does
// not report problems in rows the user has not reached.
func plainCheck(f *form.Field, vals form.Values) string {
	solo := &form.Spec{Fields: []form.Field{*f}}
	if errs := solo.Validate(form.Values{f.Key: vals[f.Key]}); len(errs) > 0 {
		return errs[0].Msg
	}
	return ""
}

// rememberFlags is config.toml's remember_flags.
func (e *env) rememberFlags(h *state.Home) bool {
	c, _ := h.LoadConfig()
	return c.RememberFlags
}

// remember saves the arguments of this run for next time, without secrets.
func (e *env) remember(m *manifest.Manifest, h *state.Home, r *tui.Run) {
	if !e.rememberFlags(h) {
		return
	}
	t := m.Find(r.Tool)
	if t == nil || r.Tool == "" {
		return
	}
	st, err := h.Load()
	if err != nil {
		return
	}
	st.SetLast(r.Tool, r.Mode, launch.StripSecrets(t, r.Args))
	if err := h.Save(st); err != nil {
		fmt.Fprintln(e.errw, "endy: could not remember these options:", err)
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
