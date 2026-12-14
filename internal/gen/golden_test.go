package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
)

// The committed manifest.json must be exactly what the generator makes from
// the committed catalog, help text and specs. If this fails, run
// `go run ./manifest/gen` and commit the result.
func TestCommittedManifestIsCurrent(t *testing.T) {
	specs := loadSpecsOrSkip(t)
	root := filepath.Join("..", "..")
	cat, err := LoadCatalog(filepath.Join(root, "manifest", "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := Build(cat, Inputs{Specs: specs,
		HelpDir:      filepath.Join(root, "manifest", "help"),
		OverridesDir: filepath.Join(root, "manifest", "overrides")}, "")
	if err != nil {
		t.Fatal(err)
	}
	have, err := manifest.Load(filepath.Join(root, "manifest", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	have.Generated = ""
	want, _ := manifest.Encode(m)
	got, _ := manifest.Encode(have)
	if string(want) != string(got) {
		t.Fatal("manifest/manifest.json is stale: run `go run ./manifest/gen` and commit it")
	}
	if ps := manifest.Validate(m, manifest.Options{}); len(ps) > 0 {
		t.Fatalf("generated manifest does not lint: %v", ps)
	}
}

func TestOverridePatchesOneFlagOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.json"),
		[]byte(`{"flags":{"-n":{"kind":"duration","arg":"DUR"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := &manifest.Tool{Name: "x", Flags: []manifest.Flag{
		{Flag: "-n", Kind: "int", Arg: "N", Help: "keep me"},
		{Flag: "-a", Kind: "bool"}}}
	if err := applyOverrides(tool, dir); err != nil {
		t.Fatal(err)
	}
	if f := tool.Flags[0]; f.Kind != "duration" || f.Arg != "DUR" || f.Help != "keep me" {
		t.Fatalf("patched wrongly: %+v", f)
	}
	if tool.Flags[1].Kind != "bool" {
		t.Fatal("untouched flag changed")
	}
	os.WriteFile(filepath.Join(dir, "x.json"), []byte(`{"flags":{"-zz":{"kind":"int"}}}`), 0o644)
	if err := applyOverrides(tool, dir); err == nil {
		t.Fatal("an override for a missing flag must fail")
	}
	os.WriteFile(filepath.Join(dir, "x.json"), []byte(`{"flags":{"-n":{"nonsense":1}}}`), 0o644)
	if err := applyOverrides(tool, dir); err == nil {
		t.Fatal("an override with an unknown field must fail")
	}
}

func TestBuildErrors(t *testing.T) {
	in := Inputs{HelpDir: t.TempDir()}
	for name, e := range map[string]Entry{
		"unknown preset":   {Name: "a", Preset: "nope"},
		"spec missing":     {Name: "a", Spec: true},
		"help file absent": {Name: "a", Help: []string{"ghost"}},
		"bad install json": {Name: "a", Install: []byte(`{"bogus":1}`)},
	} {
		if _, err := BuildTool(e, in, &Report{}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestRepoDefaultsToOwner(t *testing.T) {
	tool, err := BuildTool(Entry{Name: "lsx"}, Inputs{DefaultOwner: "007Style", HelpDir: t.TempDir()}, &Report{})
	if err != nil || tool.Repo != "007Style/lsx" || tool.Kind != "cli" {
		t.Fatalf("%+v %v", tool, err)
	}
}
