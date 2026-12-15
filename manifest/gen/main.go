// Command gen builds manifest/manifest.json from manifest/catalog.json, the
// _factory specs and the captured help text. See design section 3.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/007Style/endoTools/internal/gen"
	"github.com/007Style/endoTools/internal/manifest"
)

func main() {
	root := flag.String("root", ".", "endoTools repository root")
	specs := flag.String("specs", "../_factory/specs", "directory of _factory spec files")
	out := flag.String("o", "manifest/manifest.json", "output file")
	stamp := flag.String("stamp", "", "generated timestamp (default: now, UTC)")
	quiet := flag.Bool("q", false, "do not list dropped example commands")
	newName := flag.String("new", "", "scaffold manifest/catalog.d/NAME.json for a new tool, then exit")
	title := flag.String("title", "", "with -new: the tool's short title")
	cat := flag.String("category", "Utilities", "with -new: the category")
	flag.Parse()

	if *newName != "" {
		if err := scaffold(*root, *specs, *newName, *title, *cat); err != nil {
			fmt.Fprintln(os.Stderr, "gen:", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*root, *specs, *out, *stamp, *quiet); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(root, specDir, out, stamp string, quiet bool) error {
	cat, err := gen.LoadCatalogDir(filepath.Join(root, "manifest", "catalog.json"), filepath.Join(root, "manifest", "catalog.d"))
	if err != nil {
		return err
	}
	sp, err := gen.LoadSpecs(specDir)
	if err != nil {
		return err
	}
	if stamp == "" {
		stamp = time.Now().UTC().Format(time.RFC3339)
	}
	m, rep, err := gen.Build(cat, gen.Inputs{
		Specs:        sp,
		HelpDir:      filepath.Join(root, "manifest", "help"),
		OverridesDir: filepath.Join(root, "manifest", "overrides"),
	}, stamp)
	if err != nil {
		return err
	}
	if !quiet {
		for _, d := range rep.Dropped {
			fmt.Fprintln(os.Stderr, "dropped example:", d)
		}
	}
	if ps := manifest.Validate(m, manifest.Options{}); len(ps) > 0 {
		for _, p := range ps {
			fmt.Fprintln(os.Stderr, "lint:", p)
		}
		return fmt.Errorf("%d lint problem(s); manifest not written", len(ps))
	}
	dst := filepath.Join(root, out)
	// Keep the old timestamp when nothing else changed, so a re-run leaves no diff.
	if old, err := manifest.Load(dst); err == nil {
		oldStamp := old.Generated
		old.Generated, m.Generated = "", ""
		ob, _ := manifest.Encode(old)
		nb, _ := manifest.Encode(m)
		if string(ob) == string(nb) {
			fmt.Printf("%s is up to date: %d tools\n", out, len(m.Tools))
			return nil
		}
		_ = oldStamp
		m.Generated = stamp
	}
	b, err := manifest.Encode(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s: %d tools, %d categories\n", out, len(m.Tools), len(m.Categories))
	return nil
}

// scaffold writes manifest/catalog.d/<name>.json. It uses the tool's
// _factory spec when there is one, and says what to do next.
func scaffold(root, specDir, name, title, category string) error {
	cat, err := gen.LoadCatalogDir(filepath.Join(root, "manifest", "catalog.json"), filepath.Join(root, "manifest", "catalog.d"))
	if err != nil {
		return err
	}
	for _, e := range cat.Entries {
		if e.Name == name {
			return fmt.Errorf("%s is already in the catalog", name)
		}
	}
	okCat := false
	for _, c := range cat.Categories {
		okCat = okCat || c == category
	}
	if !okCat {
		return fmt.Errorf("category %q is not one of %v", category, cat.Categories)
	}
	if title == "" {
		return fmt.Errorf("-title is required, for example -title \"Disk space and health\"")
	}
	_, specErr := os.Stat(filepath.Join(specDir, name+".json"))
	e := gen.NewEntry(name, title, category, specErr == nil)
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	dst := filepath.Join(root, "manifest", "catalog.d", name+".json")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", filepath.Join("manifest", "catalog.d", name+".json"))
	if specErr != nil {
		fmt.Printf("no spec at %s: save the tool's -h output as manifest/help/%s.txt and add \"help\": [%q] to the file, or write flags by hand\n", filepath.Join(specDir, name+".json"), name, name)
	}
	fmt.Println("next: go run ./manifest/gen && go run ./cmd/endy lint && go test ./... && go build ./cmd/endy")
	return nil
}
