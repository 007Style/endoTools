package launch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

func testManifest() *manifest.Manifest {
	return &manifest.Manifest{Tools: []manifest.Tool{
		{Name: "lsx", Install: manifest.Install{Kind: manifest.KindArchive, Bins: []manifest.Bin{{Name: "lsx"}}}},
		{Name: "qcrypt", Install: manifest.Install{Kind: manifest.KindArchive,
			Bins: []manifest.Bin{{Name: "qencrypt"}, {Name: "qdecrypt"}}}},
		{Name: "beeMon", Install: manifest.Install{Kind: manifest.KindDMG, App: "beeMon.app"}},
	}}
}

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func home(t *testing.T) *state.Home {
	t.Helper()
	h, err := state.Open(filepath.Join(t.TempDir(), "h"))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLookup(t *testing.T) {
	m := testManifest()
	if tl, cmd, err := Lookup(m, "qcrypt"); err != nil || tl.Name != "qcrypt" || cmd != "qencrypt" {
		t.Errorf("by tool name: %v %q %v", tl, cmd, err)
	}
	if tl, cmd, err := Lookup(m, "qdecrypt"); err != nil || tl.Name != "qcrypt" || cmd != "qdecrypt" {
		t.Errorf("by command name: %v %q %v", tl, cmd, err)
	}
	if _, _, err := Lookup(m, "nope"); !errors.Is(err, ErrUnknownTool) {
		t.Errorf("err = %v", err)
	}
}

func TestResolvePrefersEndyBinOverPath(t *testing.T) {
	h := home(t)
	sys := t.TempDir()
	script(t, sys, "lsx", "echo system")
	t.Setenv("PATH", sys)
	own := script(t, t.TempDir(), "lsx", "echo own")
	os.Symlink(own, filepath.Join(h.Bin(), "lsx"))

	p, err := Resolve(h, "lsx")
	if err != nil || p != filepath.Join(h.Bin(), "lsx") {
		t.Fatalf("Resolve = %q, %v", p, err)
	}
}

func TestResolveFallsBackToPath(t *testing.T) {
	h := home(t)
	sys := t.TempDir()
	want := script(t, sys, "lsx", "echo system")
	t.Setenv("PATH", sys)
	if p, err := Resolve(h, "lsx"); err != nil || p != want {
		t.Fatalf("Resolve = %q, %v", p, err)
	}
}

func TestResolveMissingAndBroken(t *testing.T) {
	h := home(t)
	t.Setenv("PATH", t.TempDir())
	if _, err := Resolve(h, "lsx"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	os.Symlink("/no/such/file", filepath.Join(h.Bin(), "lsx"))
	if _, err := Resolve(h, "lsx"); !errors.Is(err, ErrBroken) {
		t.Errorf("broken: %v", err)
	}
}

func TestBuildAndChildWithSpacesInPath(t *testing.T) {
	h := home(t)
	t.Setenv("PATH", t.TempDir())
	dir := filepath.Join(t.TempDir(), "has spaces")
	os.MkdirAll(dir, 0o755)
	bin := script(t, dir, "lsx", `echo "args:$#:$1"; exit 3`)
	os.Symlink(bin, filepath.Join(h.Bin(), "lsx"))

	req, path, err := Build(h, testManifest(), "", "lsx", []string{"two words", "-w"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(req.Argv, "|") != "lsx|two words|-w" {
		t.Errorf("argv = %q", req.Argv)
	}
	var out bytes.Buffer
	code, err := Child(context.Background(), path, req.Argv, strings.NewReader(""), &out, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code != 3 {
		t.Errorf("exit code %d, want the tool's own 3", code)
	}
	if strings.TrimSpace(out.String()) != "args:2:two words" {
		t.Errorf("output %q", out.String())
	}
}

func TestChildCannotStart(t *testing.T) {
	_, err := Child(context.Background(), "/no/such/tool", []string{"x"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Error("a missing executable must be an error, not an exit code")
	}
}

func TestBuildApp(t *testing.T) {
	h := home(t)
	apps := t.TempDir()
	if _, _, err := Build(h, testManifest(), apps, "beeMon", nil, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("app missing: %v", err)
	}
	os.MkdirAll(filepath.Join(apps, "beeMon.app"), 0o755)
	req, _, err := Build(h, testManifest(), apps, "beeMon", nil, false)
	if err != nil || req.Argv[0] != "open" || req.Argv[2] != filepath.Join(apps, "beeMon.app") {
		t.Errorf("req = %+v, err %v", req, err)
	}
	if _, _, err := Build(h, testManifest(), apps, "beeMon", []string{"-x"}, false); err == nil {
		t.Error("an app must refuse arguments")
	}
}

func TestRecordWritesHistory(t *testing.T) {
	h := home(t)
	if err := Record(h, Request{Tool: "lsx", Version: "1.0.0", Argv: []string{"lsx", "two words"}}); err != nil {
		t.Fatal(err)
	}
	es, _ := h.History(0)
	if len(es) != 1 || es[0].Tool != "lsx" || es[0].Command != "lsx 'two words'" {
		t.Errorf("history = %+v", es)
	}
}

func secretTool() *manifest.Tool {
	return &manifest.Tool{Name: "lsx", Install: manifest.Install{Kind: manifest.KindArchive,
		Bins: []manifest.Bin{{Name: "lsx"}, {Name: "lsx2"}}},
		Flags: []manifest.Flag{{Flag: "-p", Aliases: []string{"--pass"}, Kind: "string", Arg: "PASS", Secret: true},
			{Flag: "-n", Kind: "int", Arg: "N"}}}
}

func TestSecretsAreMaskedByIndexAndStripped(t *testing.T) {
	tool := secretTool()
	argv := []string{"lsx", "-n", "3", "--pass", "hunter2", "-p", "x", "file"}
	if got := secretIndexes(tool, argv); len(got) != 2 || got[0] != 4 || got[1] != 6 {
		t.Fatalf("indexes = %v", got)
	}
	r := Request{Argv: argv, Secret: secretIndexes(tool, argv)}
	if got := strings.Join(r.Shown(), " "); got != "lsx -n 3 --pass ••• -p ••• file" {
		t.Errorf("shown = %s", got)
	}
	if argv[4] != "hunter2" {
		t.Error("Shown changed the real argv")
	}
	if got := strings.Join(StripSecrets(tool, argv[1:]), " "); got != "-n 3 file" {
		t.Errorf("stripped = %s", got)
	}
}

func TestASecretFlagWithNoValueIsLeftAlone(t *testing.T) {
	tool := secretTool()
	if got := secretIndexes(tool, []string{"lsx", "-p"}); len(got) != 0 {
		t.Errorf("indexes = %v", got)
	}
}

func TestBuildBinPicksAnOwnCommandAndRefusesOthers(t *testing.T) {
	h := home(t)
	m := &manifest.Manifest{Tools: []manifest.Tool{*secretTool()}}
	dir := t.TempDir()
	for _, n := range []string{"lsx", "lsx2"} {
		if err := os.Symlink(script(t, dir, n, "exit 0"), filepath.Join(h.Bin(), n)); err != nil {
			t.Fatal(err)
		}
	}
	req, _, err := BuildBin(h, m, "", "lsx", "lsx2", []string{"-n", "1"}, false)
	if err != nil || req.Argv[0] != "lsx2" {
		t.Fatalf("req %+v err %v", req, err)
	}
	if _, _, err := BuildBin(h, m, "", "lsx", "sh", nil, false); err == nil {
		t.Error("a command the tool does not own must be refused")
	}
	if req, _, err := BuildBin(h, m, "", "lsx", "", nil, false); err != nil || req.Argv[0] != "lsx" {
		t.Errorf("default bin: %+v %v", req, err)
	}
}
