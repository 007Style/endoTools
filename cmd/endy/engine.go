package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	bundled "github.com/007Style/endoTools/manifest"

	"github.com/007Style/endoTools/internal/doctor"
	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/launch"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
	"github.com/007Style/endoTools/internal/update"
)

// Exit codes (design section 11). `endy run` returns the tool's own code instead.
const (
	exitOK       = 0
	exitFound    = 1 // ran and found something, or an unclassified failure
	exitUsage    = 2
	exitNetwork  = 3
	exitVerify   = 4
	exitPlatform = 5
	exitMissing  = 6
)

// env holds everything the engine commands touch, so tests can replace the
// disk location, the network and the process exec.
type env struct {
	out, errw io.Writer
	root      string // endy home; empty means the default
	m         *manifest.Manifest
	src       install.Source
	runner    install.Runner
	target    platform.Target
	appsDir   string
	path      string
	exec      func(path string, argv []string) error
	network   func(ctx context.Context) error
	stdin     io.Reader
	home      *state.Home
}

func defaultEnv(out, errw io.Writer) *env {
	apps := os.Getenv("ENDOTOOLS_APPS_DIR")
	if apps == "" {
		h, _ := os.UserHomeDir()
		apps = filepath.Join(h, "Applications")
	}
	return &env{out: out, errw: errw, runner: install.ExecRunner, target: platform.Current(),
		appsDir: apps, path: os.Getenv("PATH"), exec: launch.Exec, stdin: os.Stdin, network: reachGitHub}
}

func reachGitHub(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://github.com", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (e *env) manifest() (*manifest.Manifest, error) {
	if e.m != nil {
		return e.m, nil
	}
	return manifest.Decode(strings.NewReader(string(bundled.JSON)))
}

func (e *env) openHome() (*state.Home, error) {
	if e.home != nil {
		return e.home, nil
	}
	root := e.root
	if root == "" {
		var err error
		if root, err = state.DefaultRoot(); err != nil {
			return nil, err
		}
	}
	h, err := state.Open(root)
	e.home = h
	return h, err
}

func (e *env) engine(h *state.Home) *install.Engine {
	src := e.src
	if src == nil {
		src = install.NewHTTP(ghToken())
	}
	return &install.Engine{Home: h, Src: src, Target: e.target, Run: e.runner, AppsDir: e.appsDir}
}

// setup opens everything most commands need.
func (e *env) setup() (*manifest.Manifest, *state.Home, bool) {
	m, err := e.manifest()
	if err != nil {
		fmt.Fprintln(e.errw, "endy:", err)
		return nil, nil, false
	}
	h, err := e.openHome()
	if err != nil {
		fmt.Fprintln(e.errw, "endy:", err)
		return nil, nil, false
	}
	return m, h, true
}

// exitFor maps an error to its exit code.
func exitFor(err error) int {
	var cs install.ErrChecksum
	switch {
	case errors.Is(err, install.ErrNetwork):
		return exitNetwork
	case errors.As(err, &cs):
		return exitVerify
	case errors.Is(err, install.ErrUnsupported):
		return exitPlatform
	case errors.Is(err, install.ErrNotInstalled), errors.Is(err, launch.ErrNotFound), errors.Is(err, launch.ErrBroken):
		return exitMissing
	case errors.Is(err, launch.ErrUnknownTool):
		return exitUsage
	}
	return exitFound
}

// report prints "endy: verb tool (step): cause" and returns the exit code.
func (e *env) report(verb, tool string, err error) int {
	var se *install.StepError
	if errors.As(err, &se) {
		fmt.Fprintf(e.errw, "endy: %s %s (%s): %v\n", verb, tool, se.Step, se.Err)
	} else {
		fmt.Fprintf(e.errw, "endy: %s %s: %v\n", verb, tool, err)
	}
	return exitFor(err)
}

// progress prints one line per pipeline step, plus any message a step adds.
func (e *env) progress() func(install.Event) {
	last := ""
	return func(ev install.Event) {
		if ev.Step != last {
			last = ev.Step
			if ev.Msg != "" {
				fmt.Fprintf(e.out, "  %-9s %s\n", ev.Step, ev.Msg)
			} else {
				fmt.Fprintf(e.out, "  %s\n", ev.Step)
			}
			return
		}
		if ev.Msg != "" && ev.Done == 0 {
			fmt.Fprintf(e.out, "            %s\n", ev.Msg)
		}
	}
}

func notifyCtx() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// stubTool describes an installed tool the manifest no longer lists, enough
// for remove and rollback to work.
func stubTool(name string, rec state.Installed) *manifest.Tool {
	t := &manifest.Tool{Name: name, Install: manifest.Install{Kind: manifest.KindArchive}}
	if len(rec.Bins) == 1 && strings.HasSuffix(rec.Bins[0], ".app") {
		t.Install.Kind, t.Install.App = manifest.KindApp, rec.Bins[0]
	}
	return t
}

func (e *env) toolFor(m *manifest.Manifest, st *state.State, name string) *manifest.Tool {
	if t := m.Find(name); t != nil {
		return t
	}
	if rec, ok := st.Installed[name]; ok {
		return stubTool(name, rec)
	}
	return nil
}

// ── install ────────────────────────────────────────────────────────────

func (e *env) cmdInstall(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(e.errw)
	all := fs.Bool("all", false, "install every tool that runs on this machine")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	names := fs.Args()
	if *all == (len(names) > 0) {
		fmt.Fprintln(e.errw, "usage: endy install TOOL...   or   endy install --all")
		return exitUsage
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	st, err := h.Load()
	if err != nil {
		fmt.Fprintln(e.errw, "endy:", err)
		return exitFound
	}
	var want []*manifest.Tool
	if *all {
		for i := range m.Tools {
			want = append(want, &m.Tools[i])
		}
	} else {
		for _, n := range names {
			t := m.Find(n)
			if t == nil {
				fmt.Fprintf(e.errw, "endy: no tool named %q (try: endy list)\n", n)
				return exitUsage
			}
			want = append(want, t)
		}
	}

	ctx, cancel := notifyCtx()
	defer cancel()
	eng := e.engine(h)
	var done, skipped, failed []string
	firstFail := 0
	for _, t := range want {
		if !t.Supports(e.target) {
			if !*all {
				return e.report("install", t.Name, fmt.Errorf("%w: %s on %s", install.ErrUnsupported, t.Name, e.target))
			}
			skipped = append(skipped, fmt.Sprintf("%s: no build for %s", t.Name, e.target))
			continue
		}
		if rec, in := st.Installed[t.Name]; in {
			skipped = append(skipped, fmt.Sprintf("%s: already installed (%s), use endy upgrade", t.Name, rec.Version))
			continue
		}
		fmt.Fprintf(e.out, "Installing %s %s\n", t.Name, t.Version)
		if err := eng.Install(ctx, t, e.progress()); err != nil {
			code := e.report("install", t.Name, err)
			if firstFail == 0 {
				firstFail = code
			}
			failed = append(failed, t.Name)
			if ctx.Err() != nil {
				break
			}
			continue
		}
		done = append(done, t.Name)
	}
	if *all || len(want) > 1 {
		fmt.Fprintf(e.out, "\ninstalled %d, failed %d, skipped %d\n", len(done), len(failed), len(skipped))
		for _, f := range failed {
			fmt.Fprintf(e.out, "  failed   %s\n", f)
		}
		for _, s := range skipped {
			fmt.Fprintf(e.out, "  skipped  %s\n", s)
		}
	} else {
		for _, s := range skipped {
			fmt.Fprintln(e.out, s)
		}
	}
	return firstFail
}

// ── upgrade ────────────────────────────────────────────────────────────

func (e *env) cmdUpgrade(args []string) int {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.SetOutput(e.errw)
	dry := fs.Bool("n", false, "only list what would be upgraded")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	st, err := h.Load()
	if err != nil {
		fmt.Fprintln(e.errw, "endy:", err)
		return exitFound
	}
	pend := update.Check(m, st)
	if names := fs.Args(); len(names) > 0 {
		byName := map[string]update.Pending{}
		for _, p := range pend {
			byName[p.Tool] = p
		}
		pend = nil
		for _, n := range names {
			rec, in := st.Installed[n]
			switch p, due := byName[n]; {
			case !in:
				return e.report("upgrade", n, fmt.Errorf("%w", install.ErrNotInstalled))
			case rec.Pinned:
				fmt.Fprintf(e.out, "%s is pinned at %s, skipped (endy unpin %s)\n", n, rec.Version, n)
			case !due:
				fmt.Fprintf(e.out, "%s %s is up to date\n", n, rec.Version)
			default:
				pend = append(pend, p)
			}
		}
	}
	if len(pend) == 0 {
		fmt.Fprintln(e.out, "everything is up to date")
		return exitOK
	}
	ctx, cancel := notifyCtx()
	defer cancel()
	eng := e.engine(h)
	firstFail, ok2, bad := 0, 0, 0
	for _, p := range pend {
		fmt.Fprintf(e.out, "Upgrading %s %s → %s\n", p.Tool, p.Installed, p.Latest)
		if *dry {
			continue
		}
		if err := eng.Install(ctx, m.Find(p.Tool), e.progress()); err != nil {
			code := e.report("upgrade", p.Tool, err)
			if firstFail == 0 {
				firstFail = code
			}
			bad++
			if ctx.Err() != nil {
				break
			}
			continue
		}
		ok2++
	}
	if !*dry && len(pend) > 1 {
		fmt.Fprintf(e.out, "\nupgraded %d, failed %d\n", ok2, bad)
	}
	return firstFail
}

// ── remove, pin, unpin, rollback ───────────────────────────────────────

func (e *env) perTool(verb string, args []string, fn func(eng *install.Engine, t *manifest.Tool) error, done string) int {
	if len(args) == 0 {
		fmt.Fprintf(e.errw, "usage: endy %s TOOL...\n", verb)
		return exitUsage
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	st, err := h.Load()
	if err != nil {
		fmt.Fprintln(e.errw, "endy:", err)
		return exitFound
	}
	eng := e.engine(h)
	code := 0
	for _, n := range args {
		t := e.toolFor(m, st, n)
		if t == nil {
			fmt.Fprintf(e.errw, "endy: no tool named %q (try: endy list)\n", n)
			if code == 0 {
				code = exitUsage
			}
			continue
		}
		if err := fn(eng, t); err != nil {
			if c := e.report(verb, n, err); code == 0 {
				code = c
			}
			continue
		}
		fmt.Fprintf(e.out, "%s %s\n", n, done)
	}
	return code
}

func (e *env) cmdRemove(args []string) int {
	return e.perTool("remove", args, func(eng *install.Engine, t *manifest.Tool) error { return eng.Remove(t) }, "removed")
}

func (e *env) cmdRollback(args []string) int {
	return e.perTool("rollback", args, func(eng *install.Engine, t *manifest.Tool) error { return eng.Rollback(t) },
		"rolled back and pinned (endy unpin to follow releases again)")
}

func (e *env) cmdPin(args []string, pin bool) int {
	verb, done := "pin", "pinned"
	if !pin {
		verb, done = "unpin", "unpinned"
	}
	// "tool@version" is accepted only when it names the installed version: endy
	// holds what is installed, it cannot fetch an old release (design section 12).
	if _, h, ok := e.setup(); ok {
		if st, err := h.Load(); err == nil {
			for i, a := range args {
				name, ver, has := strings.Cut(a, "@")
				if !has {
					continue
				}
				if rec, in := st.Installed[name]; in && rec.Version != ver {
					fmt.Fprintf(e.errw, "endy: %s is installed at %s, not %s: endy pins what is installed\n", name, rec.Version, ver)
					return exitUsage
				}
				args[i] = name
			}
		}
	}
	return e.perTool(verb, args, func(eng *install.Engine, t *manifest.Tool) error { return eng.SetPin(t.Name, pin) }, done)
}

// ── run ────────────────────────────────────────────────────────────────

func (e *env) cmdRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(e.errw)
	stay := fs.Bool("stay", false, "run as a child process instead of replacing endy")
	script := fs.Bool("script", false, "print the command instead of running it")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(e.errw, "usage: endy run [--stay] [--script] TOOL [-- ARGS...]")
		return exitUsage
	}
	rest := fs.Args()[1:]
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	req, path, err := launch.Build(h, m, e.appsDir, fs.Arg(0), rest, *stay)
	if err != nil {
		code := e.report("run", fs.Arg(0), err)
		switch {
		case errors.Is(err, launch.ErrBroken):
			fmt.Fprintf(e.errw, "endy: try: endy remove %s && endy install %s\n", fs.Arg(0), fs.Arg(0))
		case code == exitMissing:
			fmt.Fprintf(e.errw, "endy: try: endy install %s\n", fs.Arg(0))
		}
		return code
	}
	if *script {
		fmt.Fprintln(e.out, state.QuoteArgv(req.Argv))
		return exitOK
	}
	if err := launch.Record(h, req); err != nil {
		fmt.Fprintln(e.errw, "endy: could not write history.log:", err)
	}
	if req.Stay {
		ctx, cancel := notifyCtx()
		defer cancel()
		code, err := launch.Child(ctx, path, req.Argv, e.stdin, e.out, e.errw)
		if err != nil {
			return e.report("run", req.Tool, err)
		}
		return code
	}
	// Exec does not return on success: the tool's exit code becomes ours.
	err = e.exec(path, req.Argv)
	return e.report("run", req.Tool, err)
}

// ── doctor ─────────────────────────────────────────────────────────────

func (e *env) cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(e.errw)
	offline := fs.Bool("offline", false, "skip the network check")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	m, h, ok := e.setup()
	if !ok {
		return exitFound
	}
	cfg, cerr := h.LoadConfig()
	in := doctor.Input{Home: h, Manifest: m, Config: cfg, ConfigErr: cerr, Version: version,
		Path: e.path, AppsDir: e.appsDir,
		Python: func(ctx context.Context, req string) error { return install.CheckPython(ctx, e.runner, req) }}
	if !*offline {
		in.Network = e.network
	}
	ctx, cancel := notifyCtx()
	defer cancel()
	ls := doctor.Run(ctx, in)
	fmt.Fprintln(e.out, "endy doctor")
	for _, l := range ls {
		fmt.Fprintf(e.out, "  %s %s\n", l.Level.Mark(), l.Msg)
		if l.Hint != "" {
			fmt.Fprintf(e.out, "      %s\n", l.Hint)
		}
	}
	p, w := doctor.Count(ls)
	fmt.Fprintf(e.out, "\n%d %s, %d %s\n", p, plural(p, "problem"), w, plural(w, "warning"))
	if p > 0 {
		return exitFound
	}
	return exitOK
}

func plural(n int, s string) string {
	if n == 1 {
		return s
	}
	return s + "s"
}
