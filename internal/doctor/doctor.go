// Package doctor inspects an endy home and reports problems as plain lines
// (design section 8.12). It reads files and runs nothing itself: the python
// check and the network check are passed in so tests can fake them.
package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// Level says how serious a line is.
type Level int

const (
	OK Level = iota
	Warn
	Problem
)

// Mark is the symbol printed in front of a line.
func (l Level) Mark() string { return [...]string{"✔", "⚠", "✖"}[l] }

// Line is one finding. Hint, when set, prints indented under it.
type Line struct {
	Level Level
	Msg   string
	Hint  string
}

// Input is everything Run needs.
type Input struct {
	Home     *state.Home
	Manifest *manifest.Manifest
	Config   state.Config
	// ConfigErr is the error from loading config.toml, if any.
	ConfigErr error
	Version   string // the endy version
	Path      string // $PATH
	AppsDir   string
	// Python checks a ">=3.10" style requirement. Nil skips the check.
	Python func(ctx context.Context, req string) error
	// Network checks that GitHub is reachable. Nil skips the check.
	Network func(ctx context.Context) error
}

// Run returns the findings in display order.
func Run(ctx context.Context, in Input) []Line {
	var out []Line
	add := func(l Level, msg, hint string) { out = append(out, Line{l, msg, hint}) }

	add(OK, fmt.Sprintf("endy %s, manifest %s", in.Version, in.Manifest.Bundle), "")

	if in.ConfigErr != nil {
		add(Problem, "config.toml could not be read: "+in.ConfigErr.Error(), "defaults are in use until it is fixed")
	}
	for _, k := range in.Config.Unknown {
		add(Warn, "config.toml: unknown setting "+k, "it is ignored")
	}
	if len(in.Config.AllowRepoOwners) > 0 {
		add(Warn, "allow_repo_owners is set: "+strings.Join(in.Config.AllowRepoOwners, ", "),
			"manifest repos outside 007Style are accepted while this is set")
	}

	dirs := pathDirs(in.Path)
	binIdx := indexOf(dirs, in.Home.Bin())
	switch {
	case binIdx < 0:
		add(Warn, in.Home.Bin()+" is not on PATH", "add it to the end of PATH, or run tools with: endy run TOOL")
	default:
		add(OK, in.Home.Bin()+" is on PATH", "")
	}

	st, err := in.Home.Load()
	if err != nil {
		add(Problem, err.Error(), "")
		return append(out, finishNet(ctx, in)...)
	}

	broken := 0
	names := st.Names()
	for _, n := range names {
		rec := st.Installed[n]
		t := in.Manifest.Find(n)
		if t == nil {
			add(Warn, n+" is installed but is not in this manifest", "endy remove "+n+" cleans it up")
			continue
		}
		isApp := t.Install.Kind == manifest.KindDMG || t.Install.Kind == manifest.KindApp
		if isApp {
			if _, err := os.Stat(filepath.Join(in.AppsDir, t.Install.App)); err != nil {
				broken++
				add(Problem, n+": "+t.Install.App+" is gone from "+in.AppsDir, "endy remove "+n+" then endy install "+n)
			}
			continue
		}
		cur := filepath.Base(readLink(in.Home.Current(n)))
		if cur != rec.Version {
			broken++
			add(Problem, fmt.Sprintf("%s: state says %s but the current link is %q", n, rec.Version, cur),
				"endy remove "+n+" then endy install "+n)
			continue
		}
		for _, b := range rec.Bins {
			link := filepath.Join(in.Home.Bin(), b)
			if _, err := os.Stat(link); err != nil {
				broken++
				add(Problem, n+": "+b+" does not resolve", "endy remove "+n+" then endy install "+n)
				continue
			}
			if binIdx >= 0 {
				if other := shadow(dirs, binIdx, b); other != "" {
					add(Warn, fmt.Sprintf("%s is shadowed by %s", b, other),
						"run the endoTools copy with: endy run "+n+"   or   "+link)
				}
			}
		}
	}
	if len(names) > 0 && broken == 0 {
		add(OK, fmt.Sprintf("%d tools installed, all links resolve", len(names)), "")
	}
	if len(names) == 0 {
		add(OK, "no tools installed yet", "endy install --all installs everything for this machine")
	}

	for _, n := range names {
		rec := st.Installed[n]
		if !rec.Verified {
			add(Warn, n+": not verified (the release published no checksum)", "")
		}
		t := in.Manifest.Find(n)
		if t != nil && t.Install.Kind == manifest.KindWheel && in.Python != nil {
			if err := in.Python(ctx, t.Install.Python); err != nil {
				add(Problem, n+": "+err.Error(), "")
			}
		}
	}
	return append(out, finishNet(ctx, in)...)
}

func finishNet(ctx context.Context, in Input) []Line {
	if in.Network == nil {
		return nil
	}
	if err := in.Network(ctx); err != nil {
		return []Line{{Warn, "network: github.com is not reachable: " + err.Error(), "install and update need it; everything else works offline"}}
	}
	return []Line{{OK, "network: github.com reachable", ""}}
}

// Count returns the number of problems and warnings.
func Count(ls []Line) (problems, warnings int) {
	for _, l := range ls {
		switch l.Level {
		case Problem:
			problems++
		case Warn:
			warnings++
		}
	}
	return
}

func pathDirs(p string) []string {
	var out []string
	for _, d := range filepath.SplitList(p) {
		if d != "" {
			out = append(out, filepath.Clean(d))
		}
	}
	return out
}

func indexOf(dirs []string, d string) int {
	d = filepath.Clean(d)
	for i, x := range dirs {
		if x == d {
			return i
		}
	}
	return -1
}

// shadow returns the path of an executable called name found in a PATH
// directory that comes before endy's bin, or "".
func shadow(dirs []string, binIdx int, name string) string {
	for _, d := range dirs[:binIdx] {
		p := filepath.Join(d, name)
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

func readLink(p string) string {
	t, err := os.Readlink(p)
	if err != nil {
		return ""
	}
	return t
}
