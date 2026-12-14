package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
)

const specsDir = "../../../_factory/specs"

func loadSpecsOrSkip(t *testing.T) map[string]*Spec {
	t.Helper()
	if _, err := os.Stat(specsDir); err != nil {
		t.Skip("no _factory/specs next to this repo")
	}
	s, err := LoadSpecs(specsDir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The design doc (section 3.5) records a dry run over the 15 real specs. This
// test keeps the generator honest against those numbers.
func TestSpecDryRunMatchesDesign(t *testing.T) {
	specs := loadSpecsOrSkip(t)
	if len(specs) != 15 {
		t.Fatalf("want 15 specs, got %d", len(specs))
	}
	var rows, hidden, positional, enums, ex, exTotal, withCmd int
	kinds := map[string]int{}
	for name, s := range specs {
		fl, args := SpecFlags(s.Flags)
		rows += len(fl) + len(args)
		positional += len(args)
		tool := &manifest.Tool{Name: name, Flags: fl}
		for _, f := range fl {
			if f.Hidden {
				hidden++
				continue
			}
			kinds[f.Kind]++
			if f.Kind == "enum" {
				enums++
			}
		}
		out, _ := SpecExamples(tool, s)
		ex += len(out)
		exTotal += len(s.Examples)
		for _, sc := range s.Scenarios {
			if len(sc) > 1 && firstCommand(sc[1], name) != "" {
				withCmd++
			}
		}
	}
	if rows != 115 {
		t.Errorf("flag rows: want 115, got %d", rows)
	}
	if hidden != 30 {
		t.Errorf("hidden meta flags: want 30, got %d", hidden)
	}
	if positional != 3 {
		t.Errorf("positional rows: want 3, got %d", positional)
	}
	if kinds["enum"] != 4 {
		t.Errorf("enums: want 4, got %d (%v)", kinds["enum"], kinds)
	}
	if kinds["bool"] != 40 {
		t.Errorf("bool: want 40, got %d (%v)", kinds["bool"], kinds)
	}
	if exTotal != 48 {
		t.Errorf("spec examples: want 48, got %d", exTotal)
	}
	if withCmd != 38 {
		t.Errorf("scenarios with a command: want 38, got %d", withCmd)
	}
	t.Logf("kinds=%v examples built=%d (design: 43-44 of 48, plus scenarios)", kinds, ex)
}

func TestSpecEnumsAreTheFourExpected(t *testing.T) {
	specs := loadSpecsOrSkip(t)
	want := map[string]bool{"brewwhy -sort": true, "cachehog -sort": true, "lscron -s": true, "lskeys -k": true}
	got := map[string]bool{}
	for name, s := range specs {
		fl, _ := SpecFlags(s.Flags)
		for _, f := range fl {
			if f.Kind == "enum" {
				got[name+" "+f.Flag] = true
			}
		}
	}
	for k := range want {
		if !got[k] {
			t.Errorf("missing enum %s; got %v", k, got)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("unexpected enum %s", k)
		}
	}
	// lsboot -k says "e.g." so it is a string with suggestions, not an enum.
	fl, _ := SpecFlags(specs["lsboot"].Flags)
	for _, f := range fl {
		if f.Flag == "-k" && (f.Kind != "string" || len(f.Choices) < 2) {
			t.Errorf("lsboot -k: %+v", f)
		}
	}
}

func TestEverySpecCommandUsesRealFlags(t *testing.T) {
	specs := loadSpecsOrSkip(t)
	for name, s := range specs {
		fl, _ := SpecFlags(s.Flags)
		tool := &manifest.Tool{Name: name, Flags: fl}
		_, dropped := SpecExamples(tool, s)
		for _, d := range dropped {
			if len(d) > 0 && contains2(d, "unknown flag") {
				t.Errorf("%s: %s", name, d)
			}
		}
	}
}

func contains2(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestSpecPlatforms(t *testing.T) {
	specs := loadSpecsOrSkip(t)
	lv, notes := SpecPlatforms(specs["lsrosetta"].Platforms)
	if lv["macos"] != "full" || lv["linux"] != "none" || lv["windows"] != "none" {
		t.Errorf("lsrosetta: %v", lv)
	}
	if notes["macos"] == "" {
		t.Error("macos note missing")
	}
	_ = filepath.Base
}
