package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

func setup(t *testing.T) (Input, *state.Home) {
	t.Helper()
	h, err := state.Open(filepath.Join(t.TempDir(), "h"))
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{Bundle: "1.0.0", Tools: []manifest.Tool{
		{Name: "lsx", Version: "1.0.0", Install: manifest.Install{Kind: manifest.KindArchive}},
		{Name: "py", Version: "1.0.0", Install: manifest.Install{Kind: manifest.KindWheel, Python: ">=3.10"}},
		{Name: "beeMon", Version: "1.0.0", Install: manifest.Install{Kind: manifest.KindDMG, App: "beeMon.app"}},
	}}
	return Input{Home: h, Manifest: m, Config: state.DefaultConfig(), Version: "1.0.0",
		Path: "/usr/bin" + string(os.PathListSeparator) + h.Bin(), AppsDir: t.TempDir()}, h
}

func install(t *testing.T, h *state.Home, name, ver, bin string, verified bool) {
	t.Helper()
	vd := h.Version(name, ver)
	os.MkdirAll(vd, 0o755)
	os.WriteFile(filepath.Join(vd, bin), []byte("#!/bin/sh\n"), 0o755)
	os.Symlink(ver, h.Current(name))
	os.Symlink(filepath.Join("..", "tools", name, "current", bin), filepath.Join(h.Bin(), bin))
	st, _ := h.Load()
	st.Installed[name] = state.Installed{Version: ver, Verified: verified, Bins: []string{bin}}
	h.Save(st)
}

func find(ls []Line, sub string) *Line {
	for i := range ls {
		if strings.Contains(ls[i].Msg, sub) {
			return &ls[i]
		}
	}
	return nil
}

func TestHealthyHome(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", true)
	ls := Run(context.Background(), in)
	if p, w := Count(ls); p != 0 || w != 0 {
		t.Errorf("%d problems %d warnings: %+v", p, w, ls)
	}
	if find(ls, "1 tools installed, all links resolve") == nil {
		t.Errorf("no summary line: %+v", ls)
	}
}

func TestEmptyHome(t *testing.T) {
	in, _ := setup(t)
	if find(Run(context.Background(), in), "no tools installed yet") == nil {
		t.Error("an empty home should say so, not claim 0 tools resolve")
	}
}

func TestBrokenLink(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", true)
	os.RemoveAll(h.Version("lsx", "1.0.0"))
	ls := Run(context.Background(), in)
	if p, _ := Count(ls); p != 1 || find(ls, "lsx does not resolve") == nil {
		t.Errorf("%+v", ls)
	}
}

func TestStateAndCurrentDisagree(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", true)
	st, _ := h.Load()
	rec := st.Installed["lsx"]
	rec.Version = "0.9.0"
	st.Installed["lsx"] = rec
	h.Save(st)
	if p, _ := Count(Run(context.Background(), in)); p != 1 {
		t.Errorf("want 1 problem")
	}
}

func TestShadowedByEarlierPathDir(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", true)
	sys := t.TempDir()
	os.WriteFile(filepath.Join(sys, "lsx"), []byte("#!/bin/sh\n"), 0o755)
	in.Path = sys + string(os.PathListSeparator) + h.Bin()
	ls := Run(context.Background(), in)
	l := find(ls, "lsx is shadowed by "+filepath.Join(sys, "lsx"))
	if l == nil || l.Level != Warn || !strings.Contains(l.Hint, "endy run lsx") {
		t.Errorf("%+v", ls)
	}
}

func TestNotShadowedWhenBinComesFirst(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", true)
	sys := t.TempDir()
	os.WriteFile(filepath.Join(sys, "lsx"), []byte("#!/bin/sh\n"), 0o755)
	in.Path = h.Bin() + string(os.PathListSeparator) + sys
	if find(Run(context.Background(), in), "shadowed") != nil {
		t.Error("a later copy does not shadow")
	}
}

func TestBinNotOnPath(t *testing.T) {
	in, _ := setup(t)
	in.Path = "/usr/bin"
	if l := find(Run(context.Background(), in), "is not on PATH"); l == nil || l.Level != Warn {
		t.Error("want a warning")
	}
}

func TestUnverifiedAndUnknownAndAllowRepo(t *testing.T) {
	in, h := setup(t)
	install(t, h, "lsx", "1.0.0", "lsx", false)
	in.Config.Unknown = []string{"colour"}
	in.Config.AllowRepoOwners = []string{"someone"}
	ls := Run(context.Background(), in)
	for _, want := range []string{"lsx: not verified", "unknown setting colour", "allow_repo_owners is set: someone"} {
		if l := find(ls, want); l == nil || l.Level != Warn {
			t.Errorf("missing warning %q in %+v", want, ls)
		}
	}
}

func TestMissingApp(t *testing.T) {
	in, h := setup(t)
	st, _ := h.Load()
	st.Installed["beeMon"] = state.Installed{Version: "1.0.0", Verified: true}
	h.Save(st)
	if l := find(Run(context.Background(), in), "beeMon.app is gone"); l == nil || l.Level != Problem {
		t.Error("want a problem")
	}
}

func TestPythonAndNetworkChecks(t *testing.T) {
	in, h := setup(t)
	install(t, h, "py", "1.0.0", "py", true)
	in.Python = func(_ context.Context, req string) error {
		return errors.New("python 3.8 is installed but this tool needs " + req)
	}
	in.Network = func(context.Context) error { return errors.New("timeout") }
	ls := Run(context.Background(), in)
	if l := find(ls, "py: python 3.8"); l == nil || l.Level != Problem {
		t.Errorf("python: %+v", ls)
	}
	if l := find(ls, "network"); l == nil || l.Level != Warn {
		t.Errorf("network: %+v", ls)
	}
	in.Network = func(context.Context) error { return nil }
	if l := find(Run(context.Background(), in), "github.com reachable"); l == nil || l.Level != OK {
		t.Error("network ok line missing")
	}
}

func TestDamagedState(t *testing.T) {
	in, h := setup(t)
	os.WriteFile(h.StatePath(), []byte("{nope"), 0o644)
	if p, _ := Count(Run(context.Background(), in)); p != 1 {
		t.Error("damaged state.json should be a problem")
	}
}
