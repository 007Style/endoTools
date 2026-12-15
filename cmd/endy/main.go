// Command endy is the endoTools menu and manager: a full-screen menu, a plain
// numbered menu, and the engine commands behind both.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"
	"time"

	bundled "github.com/007Style/endoTools/manifest"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
)

// version is the endy release. It is set by the build with -ldflags.
var version = "1.0.0"

const usage = `endy - the endoTools menu and manager

Usage:
  endy [--plain] [--theme NAME] [--no-splash] [--stay]
                                    open the menu (needs a terminal); also: endy menu
  endy list [-c CATEGORY] [-p]      list tools (-p: only those that run on this machine)
  endy info TOOL                    show everything the manifest knows about a tool
  endy lint [-live] [-f FILE]       check the manifest (-live also checks GitHub releases)
  endy install TOOL... | --all      download, verify and install tools
  endy upgrade [-n] [TOOL...]       upgrade installed tools whose release is newer (-n: list only)
  endy remove TOOL...               uninstall
  endy pin TOOL...                  hold a tool at its installed version
  endy unpin TOOL...                let a pinned tool follow releases again
  endy rollback TOOL...             switch back to the previous version (and pin it)
  endy run [--stay] [--script] TOOL [-- ARGS...]
                                    run a tool by manifest name; exits with the tool's own code
  endy doctor [-offline]            check links, PATH, checksums and python
  endy version                      print the version

` + manifest.Tagline + "\n"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	return runEnv(defaultEnv(out, errw), args)
}

func runEnv(e *env, args []string) int {
	out, errw := e.out, e.errw
	if len(args) == 0 || (strings.HasPrefix(args[0], "-") && args[0] != "-V" && args[0] != "--version" && args[0] != "-v" && args[0] != "-h" && args[0] != "--help") {
		// With no command, endy opens the menu. Bare flags such as --plain go to it too.
		if len(args) == 0 && !isTTY(os.Stdin) {
			fmt.Fprint(errw, usage)
			return 2
		}
		return e.cmdMenu(args)
	}
	switch args[0] {
	case "menu":
		return e.cmdMenu(args[1:])
	case "list":
		return cmdList(args[1:], out, errw)
	case "info":
		return cmdInfo(args[1:], out, errw)
	case "lint":
		return cmdLint(args[1:], out, errw)
	case "install":
		return e.cmdInstall(args[1:])
	case "upgrade":
		return e.cmdUpgrade(args[1:])
	case "remove":
		return e.cmdRemove(args[1:])
	case "pin":
		return e.cmdPin(args[1:], true)
	case "unpin":
		return e.cmdPin(args[1:], false)
	case "rollback":
		return e.cmdRollback(args[1:])
	case "run":
		return e.cmdRun(args[1:])
	case "doctor":
		return e.cmdDoctor(args[1:])
	case "version", "-V", "--version", "-v":
		fmt.Fprintf(out, "endy %s\n%s\n", version, manifest.Tagline)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	fmt.Fprintf(errw, "endy: unknown command %q\n\n%s", args[0], usage)
	return 2
}

func load(file string) (*manifest.Manifest, error) {
	if file != "" {
		return manifest.Load(file)
	}
	return manifest.Decode(strings.NewReader(string(bundled.JSON)))
}

func cmdList(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(errw)
	cat := fs.String("c", "", "only this category")
	only := fs.Bool("p", false, "only tools that run on this machine")
	file := fs.String("f", "", "read this manifest instead of the built-in one")
	if fs.Parse(args) != nil {
		return 2
	}
	m, err := load(*file)
	if err != nil {
		fmt.Fprintln(errw, "endy:", err)
		return 1
	}
	here := platform.Current()
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	n := 0
	for _, c := range m.Categories {
		if *cat != "" && !strings.EqualFold(*cat, c) {
			continue
		}
		for _, t := range m.Tools {
			if t.Category != c || (*only && !t.Supports(here)) {
				continue
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", t.Name, c, t.Version, t.Summary)
			n++
		}
	}
	w.Flush()
	if n == 0 {
		fmt.Fprintln(errw, "endy: no tools match")
		return 1
	}
	return 0
}

func cmdInfo(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	fs.SetOutput(errw)
	file := fs.String("f", "", "read this manifest instead of the built-in one")
	if fs.Parse(args) != nil || fs.NArg() != 1 {
		fmt.Fprintln(errw, "usage: endy info [-f FILE] TOOL")
		return 2
	}
	m, err := load(*file)
	if err != nil {
		fmt.Fprintln(errw, "endy:", err)
		return 1
	}
	t := m.Find(fs.Arg(0))
	if t == nil {
		fmt.Fprintf(errw, "endy: no tool named %q (try: endy list)\n", fs.Arg(0))
		return 1
	}
	fmt.Fprintf(out, "%s %s  v%s  [%s]\n%s\n\n", t.Emoji, t.Title, t.Version, t.Category, t.Summary)
	fmt.Fprintf(out, "Repo      https://github.com/%s\n", t.Repo)
	fmt.Fprintf(out, "Install   %s", t.Install.Kind)
	if t.Install.Checksums == "" {
		fmt.Fprint(out, "  (not verified: no checksum published)")
	}
	fmt.Fprintln(out)
	for _, o := range manifest.OSes {
		lv := t.Platforms[o]
		if lv == "" {
			lv = manifest.None
		}
		fmt.Fprintf(out, "  %-8s %-8s %s\n", o, lv, t.PlatformNotes[o])
	}
	fmt.Fprintln(out, "\nUsage")
	for _, l := range strings.Split(t.Usage, "\n") {
		fmt.Fprintln(out, "  "+l)
	}
	shown := 0
	for _, f := range t.Flags {
		if f.Hidden {
			continue
		}
		if shown == 0 {
			fmt.Fprintln(out, "\nOptions")
		}
		shown++
		name := f.Flag
		for _, a := range f.Aliases {
			name = a + ", " + name
		}
		if f.Arg != "" {
			name += " " + f.Arg
		}
		fmt.Fprintf(out, "  %-24s %s\n", name, f.Help)
	}
	if len(t.Examples) > 0 {
		fmt.Fprintln(out, "\nExamples")
		for _, e := range t.Examples {
			cmd := strings.TrimSpace(t.Name + " " + strings.Join(e.Argv, " "))
			if e.Sudo {
				cmd = "sudo " + cmd
			}
			fmt.Fprintf(out, "  %-34s %s\n", cmd, e.Title)
		}
	}
	if t.Notes != "" {
		fmt.Fprintln(out, "\nNotes\n  "+strings.ReplaceAll(t.Notes, "\n", "\n  "))
	}
	return 0
}

func cmdLint(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("lint", flag.ContinueOnError)
	fs.SetOutput(errw)
	live := fs.Bool("live", false, "also check every asset against GitHub releases")
	file := fs.String("f", "", "lint this manifest instead of the built-in one")
	if fs.Parse(args) != nil {
		return 2
	}
	m, err := load(*file)
	if err != nil {
		fmt.Fprintln(errw, "endy:", err)
		return 1
	}
	ps := manifest.Validate(m, manifest.Options{})
	if *live {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		ps = append(ps, manifest.CheckLive(ctx, m, &manifest.GitHub{Token: ghToken()})...)
	}
	for _, p := range ps {
		fmt.Fprintln(out, p)
	}
	if len(ps) > 0 {
		fmt.Fprintf(errw, "endy lint: %d problem(s) in %d tools\n", len(ps), len(m.Tools))
		return 1
	}
	mode := "offline"
	if *live {
		mode = "offline and live"
	}
	fmt.Fprintf(out, "endy lint: %d tools, %s checks clean\n", len(m.Tools), mode)
	return 0
}

// ghToken uses GITHUB_TOKEN, else the gh CLI's token, else none.
func ghToken() string {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t
	}
	b, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
