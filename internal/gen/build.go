package gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
)

// Catalog is the hand-written input: one entry per tool, plus bundle facts.
type Catalog struct {
	Bundle     string   `json:"bundle"`
	Categories []string `json:"categories"`
	Entries    []Entry  `json:"tools"`
}

// Entry is what a human writes for one tool. Everything it leaves empty is
// filled from the spec or the captured help text. Anything it sets wins.
type Entry struct {
	Name          string             `json:"name"`
	Title         string             `json:"title"`
	Category      string             `json:"category"`
	Emoji         string             `json:"emoji,omitempty"`
	Summary       string             `json:"summary,omitempty"`
	Description   string             `json:"description,omitempty"`
	Lang          string             `json:"lang"`
	Kind          string             `json:"kind,omitempty"`
	Repo          string             `json:"repo,omitempty"`
	Version       string             `json:"version"`
	Usage         string             `json:"usage,omitempty"`
	Spec          bool               `json:"spec,omitempty"`
	Help          []string           `json:"help,omitempty"`
	Preset        string             `json:"preset,omitempty"`
	Install       json.RawMessage    `json:"install,omitempty"`
	Platforms     map[string]string  `json:"platforms,omitempty"`
	PlatformNotes map[string]string  `json:"platform_notes,omitempty"`
	Flags         []manifest.Flag    `json:"flags,omitempty"`
	Args          []manifest.Arg     `json:"args,omitempty"`
	Modes         []manifest.Mode    `json:"modes,omitempty"`
	Examples      []manifest.Example `json:"examples,omitempty"`
	Traits        *manifest.Traits   `json:"traits,omitempty"`
	Health        []string           `json:"health,omitempty"`
	SeeAlso       []string           `json:"see_also,omitempty"`
	Notes         string             `json:"notes,omitempty"`
	Homepage      string             `json:"homepage,omitempty"`
}

// LoadCatalog reads the catalog, rejecting unknown keys.
func LoadCatalog(path string) (*Catalog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var c Catalog
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

// LoadCatalogDir reads catalog.json and then every *.json file in dir, one
// Entry per file, in name order. This is how a new tool is added without
// touching the big file (docs/adding-a-tool.md). A name used twice is an error.
func LoadCatalogDir(path, dir string) (*Catalog, error) {
	c, err := LoadCatalog(path)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	seen := map[string]bool{}
	for _, e := range c.Entries {
		seen[e.Name] = true
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		var e Entry
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if e.Name == "" || strings.TrimSuffix(filepath.Base(f), ".json") != e.Name {
			return nil, fmt.Errorf("%s: file name must be <name>.json and match the entry's name (%q)", f, e.Name)
		}
		if seen[e.Name] {
			return nil, fmt.Errorf("%s: tool %q is already in the catalog", f, e.Name)
		}
		seen[e.Name] = true
		c.Entries = append(c.Entries, e)
	}
	return c, nil
}

// NewEntry is the starting point for a new tool: a Go tool with a _factory
// spec, the common case. The caller writes it to catalog.d/<name>.json.
func NewEntry(name, title, category string, hasSpec bool) Entry {
	return Entry{Name: name, Title: title, Category: category, Lang: "go",
		Version: "1.0.0", Preset: "go", Spec: hasSpec}
}

// Inputs are the directories the builder reads.
type Inputs struct {
	Specs        map[string]*Spec
	HelpDir      string
	OverridesDir string
	AllowOwners  []string
	DefaultKind  string
	DefaultOwner string
}

// Report collects what the builder noticed and could not use.
type Report struct {
	Dropped []string // example commands that did not convert
	Notes   []string
}

func installPreset(name, preset string) (manifest.Install, error) {
	switch preset {
	case "go":
		return manifest.Install{Kind: manifest.KindArchive,
			Asset:     "{name}-{version}-{os}-{arch}.{ext}",
			Checksums: "SHA256SUMS.txt",
			OSNames:   map[string]string{"macos": "darwin"},
			Bins:      []manifest.Bin{{Path: "{base}/{name}{exe}", Name: name}}}, nil
	case "shell":
		return manifest.Install{Kind: manifest.KindBare, Asset: "{name}",
			Checksums: "SHA256SUMS.txt", Bins: []manifest.Bin{{Name: name}}}, nil
	case "dmg":
		return manifest.Install{Kind: manifest.KindDMG, Checksums: "digest"}, nil
	case "":
		return manifest.Install{}, nil
	}
	return manifest.Install{}, fmt.Errorf("unknown preset %q", preset)
}

// BuildTool assembles one tool from its entry and the inputs.
func BuildTool(e Entry, in Inputs, rep *Report) (manifest.Tool, error) {
	t := manifest.Tool{
		Name: e.Name, Title: e.Title, Category: e.Category, Emoji: e.Emoji,
		Summary: e.Summary, Description: e.Description, Lang: e.Lang, Kind: e.Kind,
		Repo: e.Repo, Version: e.Version, Usage: e.Usage, Traits: e.Traits,
		Health: e.Health, SeeAlso: e.SeeAlso, Notes: e.Notes, Homepage: e.Homepage,
		Platforms: map[string]string{}, Flags: []manifest.Flag{},
	}
	if t.Kind == "" {
		t.Kind = "cli"
	}
	if t.Repo == "" {
		t.Repo = in.DefaultOwner + "/" + e.Name
	}

	// Install: preset first, then the entry's own fields on top.
	inst, err := installPreset(e.Name, e.Preset)
	if err != nil {
		return t, fmt.Errorf("%s: %w", e.Name, err)
	}
	if len(e.Install) > 0 {
		dec := json.NewDecoder(bytes.NewReader(e.Install))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&inst); err != nil {
			return t, fmt.Errorf("%s: install: %w", e.Name, err)
		}
	}
	t.Install = inst

	// Spec first, so help-derived and hand-written data can refine it.
	if e.Spec {
		s := in.Specs[e.Name]
		if s == nil {
			return t, fmt.Errorf("%s: spec: true but no _factory spec found", e.Name)
		}
		if t.Emoji == "" {
			t.Emoji = s.Emoji
		}
		if t.Summary == "" {
			t.Summary = StripMD(s.Subtitle)
		}
		if t.Description == "" {
			t.Description = PlainLinks(s.Summary)
		}
		if t.Usage == "" {
			t.Usage = s.Usage
		}
		fl, args := SpecFlags(s.Flags)
		t.Flags, t.Args = fl, args
		lv, notes := SpecPlatforms(s.Platforms)
		t.Platforms = lv
		t.PlatformNotes = notes
		if len(t.SeeAlso) == 0 {
			t.SeeAlso = s.SeeAlso
		}
	}

	// Captured help text, one file per binary.
	for i, h := range e.Help {
		b, err := os.ReadFile(filepath.Join(in.HelpDir, h+".txt"))
		if err != nil {
			return t, fmt.Errorf("%s: help: %w", e.Name, err)
		}
		text := string(b)
		for _, r := range ScanOptions(text) {
			if f, ok := FlagFromRow(r.Left, r.Help); ok && t.FlagByToken(f.Flag) == nil {
				t.Flags = append(t.Flags, f)
			}
		}
		for _, a := range ScanArgs(text) {
			if !hasArg(t.Args, a.Name) {
				t.Args = append(t.Args, a)
			}
		}
		if i == 0 && t.Usage == "" {
			t.Usage = ExtractUsage(text, h)
		}
	}

	// Hand-written pieces win over everything parsed.
	for _, f := range e.Flags {
		replaceOrAppendFlag(&t, f)
	}
	for _, a := range e.Args {
		if i := argIndex(t.Args, a.Name); i >= 0 {
			t.Args[i] = a
		} else {
			t.Args = append(t.Args, a)
		}
	}
	for k, v := range e.Platforms {
		t.Platforms[k] = v
	}
	if len(e.PlatformNotes) > 0 {
		if t.PlatformNotes == nil {
			t.PlatformNotes = map[string]string{}
		}
		for k, v := range e.PlatformNotes {
			t.PlatformNotes[k] = v
		}
	}
	t.Modes = e.Modes
	for i := range t.Modes {
		if t.Modes[i].Flags == nil {
			t.Modes[i].Flags = []string{}
		}
		if t.Modes[i].Args == nil {
			t.Modes[i].Args = []string{}
		}
	}

	// Overrides patch individual flags without touching the sources.
	if err := applyOverrides(&t, in.OverridesDir); err != nil {
		return t, err
	}

	// Examples need the final flag list, so they come last.
	if e.Spec {
		s := in.Specs[e.Name]
		ex, dropped := SpecExamples(&t, s)
		t.Examples = append(t.Examples, ex...)
		for _, d := range dropped {
			rep.Dropped = append(rep.Dropped, e.Name+": "+d)
		}
		if n := SpecNotes(&t, s); len(n) > 0 && t.Notes == "" {
			t.Notes = strings.Join(n, "\n")
		}
	}
	for _, h := range e.Help {
		b, _ := os.ReadFile(filepath.Join(in.HelpDir, h+".txt"))
		ex, dropped := ScanExamples(&t, string(b))
		t.Examples = append(t.Examples, ex...)
		for _, d := range dropped {
			rep.Dropped = append(rep.Dropped, e.Name+": "+d)
		}
	}
	t.Examples = append(t.Examples, e.Examples...)
	t.Examples = dedupeExamples(t.Examples)
	return t, nil
}

func hasArg(a []manifest.Arg, n string) bool { return argIndex(a, n) >= 0 }

func argIndex(a []manifest.Arg, n string) int {
	for i := range a {
		if a[i].Name == n {
			return i
		}
	}
	return -1
}

func replaceOrAppendFlag(t *manifest.Tool, f manifest.Flag) {
	for i := range t.Flags {
		if t.Flags[i].Flag == f.Flag {
			t.Flags[i] = f
			return
		}
	}
	t.Flags = append(t.Flags, f)
}

func dedupeExamples(in []manifest.Example) []manifest.Example {
	seen := map[string]bool{}
	var out []manifest.Example
	for _, e := range in {
		k := strings.Join(e.Argv, "\x00")
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

// Overrides is manifest/overrides/<tool>.json: partial flag objects keyed by
// the flag's primary token. Present keys replace, absent keys are untouched.
type Overrides struct {
	Flags map[string]json.RawMessage `json:"flags"`
}

func applyOverrides(t *manifest.Tool, dir string) error {
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, t.Name+".json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var o Overrides
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return fmt.Errorf("%s override: %w", t.Name, err)
	}
	for _, tok := range SortedKeys(o.Flags) {
		f := t.FlagByToken(tok)
		if f == nil {
			return fmt.Errorf("%s override: no flag %s to patch", t.Name, tok)
		}
		d := json.NewDecoder(bytes.NewReader(o.Flags[tok]))
		d.DisallowUnknownFields()
		if err := d.Decode(f); err != nil {
			return fmt.Errorf("%s override %s: %w", t.Name, tok, err)
		}
	}
	return nil
}

// Build turns a catalog into a manifest. Order follows the catalog.
func Build(c *Catalog, in Inputs, stamp string) (*manifest.Manifest, *Report, error) {
	if in.DefaultOwner == "" {
		in.DefaultOwner = "007Style"
	}
	m := &manifest.Manifest{Schema: manifest.SchemaVersion, Bundle: c.Bundle,
		Generated: stamp, Categories: c.Categories}
	rep := &Report{}
	for _, e := range c.Entries {
		t, err := BuildTool(e, in, rep)
		if err != nil {
			return nil, rep, err
		}
		m.Tools = append(m.Tools, t)
	}
	return m, rep, nil
}
