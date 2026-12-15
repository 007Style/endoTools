package manifest

import (
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/platform"
)

func ptr(i int) *int { return &i }

// good returns a manifest that must validate with no problems.
func good() *Manifest {
	return &Manifest{
		Schema: 1, Bundle: "1.0.0",
		Categories: []string{"Storage", "Apps"},
		Tools: []Tool{{
			Name: "lsdisk", Title: "Disk space", Category: "Storage", Summary: "Every mounted disk",
			Lang: "go", Kind: "cli", Repo: "007Style/lsdisk", Version: "1.0.0",
			Platforms: map[string]string{"macos": Full, "linux": Full, "windows": Partial},
			Install: Install{Kind: KindArchive, Asset: "{name}-{version}-{os}-{arch}.{ext}",
				Checksums: "SHA256SUMS.txt", OSNames: map[string]string{"macos": "darwin"},
				Bins: []Bin{{Path: "{base}/{name}{exe}", Name: "lsdisk"}}},
			Usage: "lsdisk [-a] [-full PCT]",
			Flags: []Flag{
				{Flag: "-a", Kind: "bool"},
				{Flag: "-full", Kind: "int", Arg: "PCT", Min: ptr(1), Max: ptr(100)},
			},
			Examples: []Example{{Title: "Full", Argv: []string{"-full", "90"}}},
			Traits:   &Traits{ReadOnly: true},
			Health:   []string{"-w"},
		}},
	}
}

func rules(ps []Problem) map[int]bool {
	m := map[int]bool{}
	for _, p := range ps {
		m[p.Rule] = true
	}
	return m
}

func TestGoodManifestIsClean(t *testing.T) {
	if ps := Validate(good(), Options{}); len(ps) != 0 {
		t.Fatalf("unexpected problems: %v", ps)
	}
}

// Each case breaks one thing and names the rule that must notice.
func TestRulesFire(t *testing.T) {
	cases := []struct {
		name string
		rule int
		mut  func(m *Manifest)
	}{
		{"duplicate name", 1, func(m *Manifest) { m.Tools = append(m.Tools, m.Tools[0]) }},
		{"bad name", 1, func(m *Manifest) { m.Tools[0].Name = "has space" }},
		{"see_also missing", 1, func(m *Manifest) { m.Tools[0].SeeAlso = []string{"nope"} }},
		{"undeclared category", 2, func(m *Manifest) { m.Tools[0].Category = "Zzz" }},
		{"duplicate flag", 3, func(m *Manifest) { m.Tools[0].Flags[1].Aliases = []string{"-a"} }},
		{"flag without dash", 3, func(m *Manifest) { m.Tools[0].Flags[0].Flag = "a" }},
		{"requires unknown", 3, func(m *Manifest) { m.Tools[0].Flags[0].Requires = []string{"-zz"} }},
		{"enum one choice", 4, func(m *Manifest) {
			m.Tools[0].Flags = append(m.Tools[0].Flags, Flag{Flag: "-s", Kind: "enum", Choices: []string{"a"}})
		}},
		{"min above max", 4, func(m *Manifest) { m.Tools[0].Flags[1].Min = ptr(200) }},
		{"target on none OS", 5, func(m *Manifest) {
			m.Tools[0].Platforms["windows"] = None
			m.Tools[0].Install.Targets = []string{"windows/amd64"}
		}},
		{"full platform without target", 5, func(m *Manifest) {
			m.Tools[0].Install.Exclude = []string{"linux/amd64", "linux/arm64"}
		}},
		{"unexpanded variable", 5, func(m *Manifest) { m.Tools[0].Install.Asset = "{name}-{what}.zip" }},
		{"gui as archive", 6, func(m *Manifest) { m.Tools[0].Kind = "gui" }},
		{"cli as dmg", 6, func(m *Manifest) {
			m.Tools[0].Install = Install{Kind: KindDMG, Asset: "x.dmg", App: "X.app", Checksums: "digest"}
		}},
		{"missing summary", 7, func(m *Manifest) { m.Tools[0].Summary = "" }},
		{"long summary", 7, func(m *Manifest) { m.Tools[0].Summary = strings.Repeat("x", 101) }},
		{"foreign repo", 8, func(m *Manifest) { m.Tools[0].Repo = "evil/lsdisk" }},
		{"example without argv", 9, func(m *Manifest) { m.Tools[0].Examples[0].Argv = nil }},
		{"example unknown flag", 9, func(m *Manifest) { m.Tools[0].Examples[0].Argv = []string{"-bogus"} }},
		{"health without readonly", 10, func(m *Manifest) { m.Tools[0].Traits = nil }},
		{"mode unknown flag", 11, func(m *Manifest) {
			m.Tools[0].Modes = []Mode{{Name: "a", Title: "A", Flags: []string{"-nope"}}}
		}},
		{"mode fixed not bool", 11, func(m *Manifest) {
			m.Tools[0].Modes = []Mode{{Name: "a", Title: "A", Fixed: []string{"-full"}}}
		}},
		{"mode requires unlisted", 11, func(m *Manifest) {
			m.Tools[0].Modes = []Mode{{Name: "a", Title: "A", Flags: []string{"-a"}, Required: []string{"-full"}}}
		}},
		{"mode bin unknown", 11, func(m *Manifest) {
			m.Tools[0].Modes = []Mode{{Name: "a", Title: "A", Bin: "zzz"}}
		}},
		{"variadic arg not last", 0, func(m *Manifest) {
			m.Tools[0].Args = []Arg{{Name: "A", Kind: "string", Variadic: true}, {Name: "B", Kind: "string"}}
		}},
		{"variadic arg not last in a mode", 11, func(m *Manifest) {
			m.Tools[0].Args = []Arg{{Name: "A", Kind: "string", Variadic: true}, {Name: "B", Kind: "string"}}
			m.Tools[0].Modes = []Mode{{Name: "a", Title: "A", Args: []string{"A", "B"}}}
		}},
		{"secret on int", 0, func(m *Manifest) { m.Tools[0].Flags[1].Secret = true }},
		{"description markup", 12, func(m *Manifest) { m.Tools[0].Description = "# heading" }},
		{"description link", 12, func(m *Manifest) { m.Tools[0].Description = "see [x](http://y)" }},
		{"dmg without checksum", 13, func(m *Manifest) {
			m.Tools[0].Kind = "gui"
			m.Tools[0].Install = Install{Kind: KindDMG, Asset: "x.dmg", App: "X.app"}
		}},
		{"archive without bins", 13, func(m *Manifest) { m.Tools[0].Install.Bins = nil }},
		{"duplicate bins name", 13, func(m *Manifest) {
			m.Tools[0].Install.Bins = append(m.Tools[0].Install.Bins, m.Tools[0].Install.Bins[0])
		}},
		{"bins path escapes", 13, func(m *Manifest) { m.Tools[0].Install.Bins[0].Path = "../x" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := good()
			c.mut(m)
			ps := Validate(m, Options{})
			if !rules(ps)[c.rule] {
				t.Fatalf("rule %d did not fire; got %v", c.rule, ps)
			}
		})
	}
}

// lscert has two usage forms, each with its own variadic argument. That is fine
// when every mode keeps its variadic last, so it is judged per mode.
func TestVariadicArgsAreJudgedPerMode(t *testing.T) {
	m := good()
	m.Tools[0].Args = []Arg{{Name: "HOST", Kind: "host", Variadic: true}, {Name: "FILE", Kind: "path", Variadic: true}}
	m.Tools[0].Modes = []Mode{{Name: "probe", Title: "Probe", Args: []string{"HOST"}}, {Name: "file", Title: "File", Args: []string{"FILE"}}}
	if ps := Validate(m, Options{}); len(ps) != 0 {
		t.Errorf("unexpected problems: %v", ps)
	}
}

func TestAllowRepoOwners(t *testing.T) {
	m := good()
	m.Tools[0].Repo = "friend/lsdisk"
	if ps := Validate(m, Options{AllowRepoOwners: []string{"friend"}}); len(ps) != 0 {
		t.Fatalf("allowed owner rejected: %v", ps)
	}
}

func TestTargets(t *testing.T) {
	m := good()
	tool := &m.Tools[0]
	if got := len(tool.Targets()); got != 6 {
		t.Fatalf("want 6 targets, got %d", got)
	}
	tool.Install.Exclude = []string{"windows/arm64"}
	if got := len(tool.Targets()); got != 5 {
		t.Fatalf("want 5 after exclude, got %d", got)
	}
	tool.Install.Targets = []string{"macos/arm64"}
	tool.Install.Exclude = nil
	ts := tool.Targets()
	if len(ts) != 1 || ts[0] != (platform.Target{OS: "macos", Arch: "arm64"}) {
		t.Fatalf("explicit targets: %v", ts)
	}
	if !tool.Supports(platform.Target{OS: "macos", Arch: "arm64"}) || tool.Supports(platform.Target{OS: "linux", Arch: "amd64"}) {
		t.Fatal("Supports disagrees with Targets")
	}
}

func TestAssetAndBinPaths(t *testing.T) {
	tool := &good().Tools[0]
	mac := platform.Target{OS: "macos", Arch: "arm64"}
	if got := tool.AssetName(mac); got != "lsdisk-1.0.0-darwin-arm64.tar.gz" {
		t.Fatalf("asset: %s", got)
	}
	if got := tool.BinPaths(mac)[0].Path; got != "lsdisk-1.0.0-darwin-arm64/lsdisk" {
		t.Fatalf("bin path: %s", got)
	}
	win := platform.Target{OS: "windows", Arch: "amd64"}
	if got := tool.BinPaths(win)[0].Path; got != "lsdisk-1.0.0-windows-amd64/lsdisk.exe" {
		t.Fatalf("windows bin path: %s", got)
	}
	if got := tool.ReleaseURL(mac); got != "https://github.com/007Style/lsdisk/releases/download/v1.0.0/lsdisk-1.0.0-darwin-arm64.tar.gz" {
		t.Fatalf("url: %s", got)
	}
	if got := tool.ChecksumURL(); !strings.HasSuffix(got, "/v1.0.0/SHA256SUMS.txt") {
		t.Fatalf("checksum url: %s", got)
	}
	tool.Install.Checksums = "digest"
	if tool.ChecksumURL() != "" {
		t.Fatal("digest must give no checksum URL")
	}
	tool.Install.Tag = "v{version}"
	tool.Version = "1.2"
	if tool.Tag() != "v1.2" {
		t.Fatalf("tag: %s", tool.Tag())
	}
}

func TestDecodeRejectsUnknownFieldsAndNewSchema(t *testing.T) {
	if _, err := Decode(strings.NewReader(`{"schema":1,"bundle":"1.0.0","categories":[],"tools":[],"surprise":1}`)); err == nil {
		t.Fatal("unknown field must fail")
	}
	_, err := Decode(strings.NewReader(`{"schema":2,"bundle":"1.0.0","categories":[],"tools":[]}`))
	if err == nil || !strings.Contains(err.Error(), "upgrade endy") {
		t.Fatalf("newer schema: %v", err)
	}
	if _, err := Decode(strings.NewReader(`{"bundle":"1.0.0"}`)); err == nil {
		t.Fatal("missing schema must fail")
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	b, err := Encode(good())
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	if ps := Validate(m, Options{}); len(ps) != 0 {
		t.Fatalf("round trip broke validity: %v", ps)
	}
	if b[len(b)-1] != '\n' {
		t.Fatal("no trailing newline")
	}
}
