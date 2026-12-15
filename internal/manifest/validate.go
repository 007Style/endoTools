package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/007Style/endoTools/internal/platform"
)

// Load reads and decodes a manifest. It rejects unknown fields (a typo in a
// hand-written file must not pass silently) and a schema newer than this build.
func Load(path string) (*Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Decode(f)
}

// Decode is Load for an io.Reader.
func Decode(r io.Reader) (*Manifest, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if m.Schema > SchemaVersion {
		return nil, fmt.Errorf("manifest schema %d is newer than this endy understands (%d): upgrade endy", m.Schema, SchemaVersion)
	}
	if m.Schema < 1 {
		return nil, fmt.Errorf("manifest: missing or invalid schema")
	}
	return &m, nil
}

// Encode writes the manifest as indented JSON with a trailing newline.
func Encode(m *Manifest) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Problem is one lint finding.
type Problem struct {
	Tool string // empty for manifest-level problems
	Rule int    // design section 2.7, or 0 for a structural check
	Msg  string
}

func (p Problem) String() string {
	who := p.Tool
	if who == "" {
		who = "manifest"
	}
	if p.Rule > 0 {
		return fmt.Sprintf("%s: rule %d: %s", who, p.Rule, p.Msg)
	}
	return fmt.Sprintf("%s: %s", who, p.Msg)
}

// Options tune Validate.
type Options struct {
	// AllowRepoOwners lists owners other than 007Style that may appear in repo
	// (design section 12, decision 5).
	AllowRepoOwners []string
}

var (
	nameRE    = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	versionRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
	repoRE    = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	leftover  = regexp.MustCompile(`\{[a-z]+\}`)
)

var (
	langs    = set("go", "shell", "python", "rust", "swift", "c", "cpp")
	kinds    = set("cli", "gui")
	flagKind = set("bool", "int", "float", "string", "duration", "enum", "path", "pid", "host", "port")
	argKind  = set("string", "int", "path", "pid", "host", "port")
	levels   = set(Full, Partial, None)
	instKind = set(KindArchive, KindBare, KindWheel, KindDMG, KindApp)
)

func set(v ...string) map[string]bool {
	m := make(map[string]bool, len(v))
	for _, s := range v {
		m[s] = true
	}
	return m
}

// Validate runs design section 2.7 rules 1-13 plus structural checks. It never
// touches the network. It returns every problem, not just the first.
func Validate(m *Manifest, opt Options) []Problem {
	var ps []Problem
	add := func(tool string, rule int, f string, a ...any) {
		ps = append(ps, Problem{Tool: tool, Rule: rule, Msg: fmt.Sprintf(f, a...)})
	}

	cats := map[string]bool{}
	for _, c := range m.Categories {
		if cats[c] {
			add("", 0, "category %q declared twice", c)
		}
		cats[c] = true
	}
	if !versionRE.MatchString(m.Bundle) {
		add("", 0, "bundle version %q is not a dotted number", m.Bundle)
	}

	names := map[string]bool{}
	for _, t := range m.Tools {
		if names[t.Name] {
			add(t.Name, 1, "duplicate tool name")
		}
		names[t.Name] = true
	}

	for i := range m.Tools {
		t := &m.Tools[i]
		n := t.Name
		if !nameRE.MatchString(n) {
			add(n, 1, "name %q must match [a-zA-Z0-9._-]+", n)
		}
		for _, s := range t.SeeAlso {
			if !names[s] {
				add(n, 1, "see_also %q is not a tool in this manifest", s)
			}
		}
		if !cats[t.Category] {
			add(n, 2, "category %q is not declared", t.Category)
		}
		if t.Title == "" {
			add(n, 7, "title is empty")
		}
		if t.Summary == "" || t.Repo == "" || t.Usage == "" {
			add(n, 7, "summary, repo and usage must all be non-empty")
		}
		if l := len([]rune(t.Summary)); l > 100 {
			add(n, 7, "summary is %d columns, limit is 100", l)
		}
		if !langs[t.Lang] {
			add(n, 0, "lang %q is not one of go shell python rust swift c cpp", t.Lang)
		}
		if !kinds[t.Kind] {
			add(n, 0, "kind %q must be cli or gui", t.Kind)
		}
		if !versionRE.MatchString(t.Version) {
			add(n, 0, "version %q is not a dotted number", t.Version)
		}
		checkRepo(t, opt, add)
		checkPlatforms(t, add)
		checkInstall(t, add)
		checkFlags(t, add)
		checkArgs(t, add)
		checkModes(t, add)
		checkExamples(t, add)
		if t.Health != nil && (t.Traits == nil || !t.Traits.ReadOnly) {
			add(n, 10, "has a health vector but is not marked traits.readonly")
		}
		if t.Description != "" && bad(t.Description) {
			add(n, 12, "description uses markup other than **bold**, `code` and paragraph breaks")
		}
	}
	return ps
}

// bad reports markup outside the subset: any '#', '[', '<' or '|' line start,
// list markers and links. Bold and code spans are allowed.
func bad(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "* ") ||
			strings.HasPrefix(l, "> ") || strings.HasPrefix(l, "|") {
			return true
		}
	}
	return strings.Contains(s, "](") || strings.Contains(s, "<") && strings.Contains(s, ">")
}

type adder func(tool string, rule int, f string, a ...any)

func checkRepo(t *Tool, opt Options, add adder) {
	if !repoRE.MatchString(t.Repo) {
		add(t.Name, 8, "repo %q must be owner/name", t.Repo)
		return
	}
	owner := strings.SplitN(t.Repo, "/", 2)[0]
	if owner == "007Style" {
		return
	}
	for _, o := range opt.AllowRepoOwners {
		if o == owner {
			return
		}
	}
	add(t.Name, 8, "repo owner %q is not 007Style and not in allow_repo_owners", owner)
}

func checkPlatforms(t *Tool, add adder) {
	for k, v := range t.Platforms {
		if !platform.ValidOS(k) {
			add(t.Name, 0, "platforms has unknown OS %q", k)
		}
		if !levels[v] {
			add(t.Name, 0, "platforms.%s is %q, want full, partial or none", k, v)
		}
	}
	for k := range t.PlatformNotes {
		if !platform.ValidOS(k) {
			add(t.Name, 0, "platform_notes has unknown OS %q", k)
		}
	}
}

func checkInstall(t *Tool, add adder) {
	in := &t.Install
	n := t.Name
	if !instKind[in.Kind] {
		add(n, 0, "install.kind %q is not archive, bare, wheel, dmg or app", in.Kind)
		return
	}
	if in.Asset == "" && len(in.AssetByOS) == 0 {
		add(n, 0, "install.asset is empty")
	}
	if t.Kind == "cli" && (in.Kind == KindDMG || in.Kind == KindApp) {
		add(n, 6, "a cli tool cannot install as %s", in.Kind)
	}
	if t.Kind == "gui" && in.Kind != KindDMG && in.Kind != KindApp && in.Kind != KindBare {
		add(n, 6, "a gui tool installs as dmg, app or bare, not %s", in.Kind)
	}
	if (in.Kind == KindDMG || in.Kind == KindApp) && in.Checksums == "" {
		add(n, 13, "%s installs require install.checksums", in.Kind)
	}
	if (in.Kind == KindDMG || in.Kind == KindApp) && in.App == "" {
		add(n, 0, "%s installs require install.app", in.Kind)
	}
	if in.Kind == KindWheel && (in.Package == "" || in.Python == "") {
		add(n, 0, "wheel installs require install.package and install.python")
	}
	switch in.Kind {
	case KindArchive, KindWheel, KindBare:
		if len(in.Bins) == 0 {
			add(n, 13, "%s installs need at least one install.bins entry", in.Kind)
		}
	}
	if in.Kind == KindBare && len(in.Bins) != 1 {
		add(n, 13, "bare installs take exactly one bins entry")
	}
	seen := map[string]bool{}
	for _, b := range in.Bins {
		if b.Name == "" || !nameRE.MatchString(b.Name) {
			add(n, 13, "bins entry has an invalid name %q", b.Name)
		}
		if seen[b.Name] {
			add(n, 13, "bins name %q appears twice", b.Name)
		}
		seen[b.Name] = true
		if in.Kind == KindArchive && b.Path == "" {
			add(n, 13, "archive bins entry %q needs a path", b.Name)
		}
		if strings.Contains(b.Path, "..") || strings.HasPrefix(b.Path, "/") {
			add(n, 13, "bins path %q must stay inside the archive", b.Path)
		}
	}
	for _, s := range append(append([]string{}, in.Targets...), in.Exclude...) {
		tg, ok := platform.Parse(s)
		if !ok || !platform.ValidOS(tg.OS) || !platform.ValidArch(tg.Arch) {
			add(n, 0, "target %q must be os/arch with os macos, linux or windows and arch amd64 or arm64", s)
		}
	}
	for _, tg := range t.Targets() {
		if lv := t.Platforms[tg.OS]; lv == "" || lv == None {
			add(n, 5, "target %s is listed but platforms.%s is none", tg, tg.OS)
		}
		a := t.AssetName(tg)
		if a == "" {
			add(n, 5, "target %s has no asset name", tg)
		} else if leftover.MatchString(a) {
			add(n, 5, "target %s asset %q has an unexpanded variable", tg, a)
		}
	}
	for _, o := range OSes {
		if lv := t.Platforms[o]; (lv == Full || lv == Partial) && !hasOS(t.Targets(), o) {
			add(n, 5, "platforms.%s is %s but no target installs on it", o, lv)
		}
	}
	if c := in.Checksums; c != "" && c != "digest" && strings.ContainsAny(c, "/{}") {
		add(n, 0, "install.checksums %q must be \"digest\" or a plain asset name", c)
	}
}

func hasOS(ts []platform.Target, os string) bool {
	for _, t := range ts {
		if t.OS == os {
			return true
		}
	}
	return false
}

func checkFlags(t *Tool, add adder) {
	n := t.Name
	seen := map[string]bool{}
	tok := func(s string) {
		if !strings.HasPrefix(s, "-") || s == "-" || s == "--" {
			add(n, 3, "flag token %q must start with - and name something", s)
			return
		}
		if seen[s] {
			add(n, 3, "flag token %q appears twice", s)
		}
		seen[s] = true
	}
	for _, f := range t.Flags {
		tok(f.Flag)
		for _, a := range f.Aliases {
			tok(a)
		}
		if !flagKind[f.Kind] {
			add(n, 0, "flag %s has unknown kind %q", f.Flag, f.Kind)
		}
		if f.Kind != "bool" && f.Arg == "" && f.Kind != "enum" {
			add(n, 0, "flag %s takes a value but has no arg name", f.Flag)
		}
		if f.Kind == "bool" && (f.Arg != "" || len(f.Choices) > 0) {
			add(n, 0, "bool flag %s must not have arg or choices", f.Flag)
		}
		if f.Secret && f.Kind != "string" {
			add(n, 0, "secret flag %s must be kind string", f.Flag)
		}
		if f.Kind == "enum" && len(f.Choices) < 2 {
			add(n, 4, "enum flag %s needs at least two choices", f.Flag)
		}
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			add(n, 4, "flag %s has min %d greater than max %d", f.Flag, *f.Min, *f.Max)
		}
		if (f.Min != nil || f.Max != nil) && f.Kind != "int" && f.Kind != "port" && f.Kind != "float" {
			add(n, 4, "flag %s has min/max but is %s", f.Flag, f.Kind)
		}
		for _, o := range f.OS {
			if !platform.ValidOS(o) {
				add(n, 0, "flag %s has unknown os %q", f.Flag, o)
			}
		}
	}
	for _, f := range t.Flags {
		for _, r := range append(append([]string{}, f.Requires...), f.Conflicts...) {
			if t.FlagByToken(r) == nil {
				add(n, 3, "flag %s refers to unknown flag %s", f.Flag, r)
			}
		}
	}
}

func checkArgs(t *Tool, add adder) {
	seen := map[string]bool{}
	for i, a := range t.Args {
		if a.Name == "" || seen[a.Name] {
			add(t.Name, 0, "arg %d has an empty or repeated name %q", i, a.Name)
		}
		seen[a.Name] = true
		if !argKind[a.Kind] {
			add(t.Name, 0, "arg %s has unknown kind %q", a.Name, a.Kind)
		}
		// With modes, each mode is its own usage form, so "last" is judged
		// within the mode's own args (lscert: HOST in one, FILE in another).
		if a.Variadic && len(t.Modes) == 0 && i != len(t.Args)-1 {
			add(t.Name, 0, "variadic arg %s must be last", a.Name)
		}
	}
	for _, m := range t.Modes {
		for i, name := range m.Args {
			for _, a := range t.Args {
				if a.Name == name && a.Variadic && i != len(m.Args)-1 {
					add(t.Name, 11, "mode %s: variadic arg %s must be last", m.Name, a.Name)
				}
			}
		}
	}
}

func checkModes(t *Tool, add adder) {
	seen := map[string]bool{}
	for _, m := range t.Modes {
		if m.Name == "" || seen[m.Name] {
			add(t.Name, 11, "mode name %q is empty or repeated", m.Name)
		}
		seen[m.Name] = true
		for _, f := range m.Flags {
			if t.FlagByToken(f) == nil {
				add(t.Name, 11, "mode %s lists unknown flag %s", m.Name, f)
			}
		}
		for _, f := range m.Required {
			if !contains(m.Flags, f) {
				add(t.Name, 11, "mode %s requires %s but does not list it in flags", m.Name, f)
			}
		}
		for _, f := range m.Fixed {
			if fl := t.FlagByToken(f); fl == nil || fl.Kind != "bool" {
				add(t.Name, 11, "mode %s fixed flag %s must be a known bool flag", m.Name, f)
			}
		}
		if m.Bin != "" {
			ok := false
			for _, b := range t.Install.Bins {
				ok = ok || b.Name == m.Bin
			}
			if !ok {
				add(t.Name, 11, "mode %s bin %q is not in install.bins", m.Name, m.Bin)
			}
		}
		for _, a := range m.Args {
			found := false
			for _, x := range t.Args {
				if x.Name == a {
					found = true
				}
			}
			if !found {
				add(t.Name, 11, "mode %s lists unknown arg %s", m.Name, a)
			}
		}
	}
}

func checkExamples(t *Tool, add adder) {
	for _, e := range t.Examples {
		if e.Title == "" {
			add(t.Name, 9, "example has no title")
		}
		if e.Argv == nil {
			add(t.Name, 9, "example %q has no argv (use [] to run with no arguments)", e.Title)
		}
		for _, a := range e.Argv {
			if !strings.HasPrefix(a, "-") {
				continue
			}
			if t.FlagByToken(a) == nil {
				add(t.Name, 9, "example %q uses unknown flag %s", e.Title, a)
			}
		}
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
