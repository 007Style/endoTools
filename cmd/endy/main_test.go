package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
)

func do(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	c := run(args, &o, &e)
	return c, o.String(), e.String()
}

func TestBuiltInManifestLintsClean(t *testing.T) {
	if c, out, errs := do("lint"); c != 0 {
		t.Fatalf("exit %d\n%s%s", c, out, errs)
	}
}

func TestListAndInfo(t *testing.T) {
	c, out, _ := do("list", "-c", "apps")
	if c != 0 || strings.Count(out, "\n") != 13 {
		t.Fatalf("apps: exit %d, %d lines", c, strings.Count(out, "\n"))
	}
	c, out, _ = do("info", "lsdisk")
	if c != 0 || !strings.Contains(out, "-full PCT") || !strings.Contains(out, "lsdisk -w") {
		t.Fatalf("info lsdisk:\n%s", out)
	}
	if c, _, errs := do("info", "nosuch"); c != 1 || !strings.Contains(errs, "no tool named") {
		t.Fatalf("missing tool: %d %q", c, errs)
	}
	if c, _, _ := do("list", "-c", "Nope"); c != 1 {
		t.Fatalf("empty list should exit 1, got %d", c)
	}
}

func TestVersionCarriesTagline(t *testing.T) {
	for _, flag := range []string{"version", "-V", "--version", "-v"} {
		c, out, _ := do(flag)
		if c != 0 {
			t.Errorf("%s exit code: %d", flag, c)
		}
		if !strings.HasPrefix(out, "endy 1.0.0\n") {
			t.Errorf("%s prefix: %q", flag, out)
		}
		if !strings.HasSuffix(strings.TrimSpace(out), manifest.Tagline) || strings.Contains(out, "…") || strings.Contains(out, "...") {
			t.Fatalf("%s output: %q", flag, out)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	if c, _, _ := do(); c != 2 {
		t.Fatalf("no args: %d", c)
	}
	if c, _, errs := do("frobnicate"); c != 2 || !strings.Contains(errs, "unknown command") {
		t.Fatalf("unknown: %d %q", c, errs)
	}
}

func TestEveryToolHasAnInfoScreen(t *testing.T) {
	_, list, _ := do("list")
	for _, ln := range strings.Split(strings.TrimSpace(list), "\n") {
		name := strings.Fields(ln)[0]
		if c, out, errs := do("info", name); c != 0 || out == "" {
			t.Errorf("info %s: exit %d %s", name, c, errs)
		}
	}
}
