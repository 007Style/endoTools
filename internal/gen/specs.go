package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
)

// Spec mirrors the keys of _factory/specs/<tool>.json that the manifest needs.
// The narrative keys (quip, bullets, how, limits, tested, fun_fact) are not
// read, and decoding is lenient on purpose: specs belong to another tool.
type Spec struct {
	Emoji     string              `json:"emoji"`
	Subtitle  string              `json:"subtitle"`
	Summary   string              `json:"summary"`
	Usage     string              `json:"usage"`
	Flags     [][]string          `json:"flags"`
	Examples  [][]string          `json:"examples"`
	Scenarios [][]string          `json:"scenarios"`
	Platforms map[string][]string `json:"platforms"`
	SeeAlso   []string            `json:"see_also"`
}

// LoadSpecs reads every *.json in dir, keyed by tool name.
func LoadSpecs(dir string) (map[string]*Spec, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]*Spec{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var s Spec
		if err := json.Unmarshal(b, &s); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = &s
	}
	return out, nil
}

var posRE = regexp.MustCompile(`^[A-Za-z|\[\]:]+(\.\.\.)?$`)

// SpecFlags converts spec rows into flags and positional args (design 3.1).
func SpecFlags(rows [][]string) ([]manifest.Flag, []manifest.Arg) {
	var fl []manifest.Flag
	var args []manifest.Arg
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		left, help := strings.TrimSpace(r[0]), r[1]
		if !strings.HasPrefix(left, "-") {
			if posRE.MatchString(strings.ReplaceAll(left, " ", "")) {
				name := strings.ReplaceAll(left, "...", "")
				optional := strings.HasPrefix(name, "[")
				if optional {
					name = strings.Trim(name, "[]")
				}
				name = strings.TrimSpace(name)
				k := "string"
				if strings.ContainsAny(name, "|") || strings.HasPrefix(name, "HOST") {
					k = "host"
				}
				// HOST[:PORT] and HOST|IP are one argument, named by its first word.
				if i := strings.IndexAny(name, "[|:"); i > 0 {
					name = name[:i]
				}
				args = append(args, manifest.Arg{Name: name, Kind: k, Help: StripMD(help),
					Variadic: strings.Contains(left, "..."), Required: !optional})
			}
			continue
		}
		// "-V / -h" is two separate flags. "-t, --theme" (one option) is not.
		for _, part := range strings.Split(left, " / ") {
			if f, ok := FlagFromRow(part, help); ok {
				fl = append(fl, f)
			}
		}
	}
	return fl, args
}

// SpecPlatforms converts spec platform entries into levels and notes.
func SpecPlatforms(p map[string][]string) (levels, notes map[string]string) {
	levels, notes = map[string]string{}, map[string]string{}
	for os, v := range p {
		if len(v) == 0 {
			continue
		}
		levels[os] = v[0]
		if len(v) > 1 {
			notes[os] = StripMD(v[1])
		}
	}
	return
}

// SpecExamples builds examples from a spec's examples (title, command, sample
// output) and from the backticked commands in its scenarios. The second result
// lists what was dropped and why, so the generator can report it.
func SpecExamples(t *manifest.Tool, s *Spec) (out []manifest.Example, dropped []string) {
	seen := map[string]bool{}
	add := func(title, cmd, note string) {
		ex, why := ExampleFromCommand(t, title, cmd, note)
		if why != "" {
			dropped = append(dropped, cmd+": "+why)
			return
		}
		key := strings.Join(ex.Argv, "\x00")
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, ex)
	}
	for _, e := range s.Examples {
		if len(e) >= 2 {
			add(cleanTitle(StripMD(e[0])), e[1], "")
		}
	}
	for _, sc := range s.Scenarios {
		if len(sc) < 2 {
			continue
		}
		if cmd := firstCommand(sc[1], t.Name); cmd != "" {
			add(cleanTitle(StripMD(sc[0])), cmd, "")
		}
	}
	return out, dropped
}

// SpecNotes collects scenario advice that has no command. The generator joins
// it into the tool's notes, since an Example without argv is not runnable.
func SpecNotes(t *manifest.Tool, s *Spec) []string {
	var out []string
	for _, sc := range s.Scenarios {
		if len(sc) < 2 || firstCommand(sc[1], t.Name) != "" {
			continue
		}
		out = append(out, cleanTitle(StripMD(sc[0]))+" "+StripMD(sc[1]))
	}
	return out
}

// SortedKeys returns the map keys in order.
func SortedKeys[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}
