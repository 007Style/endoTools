// Command gen builds manifest/manifest.json from manifest/catalog.json, the
// _factory specs and the captured help text. See design section 3.
package main

import (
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
	flag.Parse()

	if err := run(*root, *specs, *out, *stamp, *quiet); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(root, specDir, out, stamp string, quiet bool) error {
	cat, err := gen.LoadCatalog(filepath.Join(root, "manifest", "catalog.json"))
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
