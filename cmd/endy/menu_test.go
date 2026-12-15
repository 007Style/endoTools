package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/launch"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/tui"
)

func TestWantPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	if p, _ := wantPlain(false, 120, 40); p {
		t.Error("a big terminal should get the full menu")
	}
	if p, _ := wantPlain(true, 120, 40); !p {
		t.Error("--plain ignored")
	}
	if p, why := wantPlain(false, 79, 24); !p || !strings.Contains(why, "79x24") {
		t.Errorf("narrow: %v %q", p, why)
	}
	if p, _ := wantPlain(false, 80, 23); !p {
		t.Error("short terminal should be plain")
	}
	if p, _ := wantPlain(false, 0, 0); p {
		t.Error("an unknown size must not force plain")
	}
	t.Setenv("NO_COLOR", "1")
	if p, why := wantPlain(false, 120, 40); !p || !strings.Contains(why, "NO_COLOR") {
		t.Errorf("NO_COLOR: %v %q", p, why)
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if p, _ := wantPlain(false, 120, 40); !p {
		t.Error("TERM=dumb should be plain")
	}
}

func TestMenuRefusesWithoutATerminal(t *testing.T) {
	old := isTTY
	isTTY = func(*os.File) bool { return false }
	defer func() { isTTY = old }()
	r := newRig(t, tool("lsx", "1.0.0", false))
	for _, args := range [][]string{{}, {"menu"}, {"--plain"}} {
		if c := r.do(args...); c != exitUsage {
			t.Errorf("%v: exit %d", args, c)
		}
		if e := r.err.String(); !strings.Contains(e, "needs a terminal") || !strings.Contains(e, "endy list") || !strings.Contains(e, "endy run") {
			t.Errorf("%v: hint = %q", args, e)
		}
	}
	if c := r.do("menu", "--theme", "neon"); c != exitUsage || !strings.Contains(r.err.String(), "unknown theme") {
		t.Errorf("bad theme: %d %q", c, r.err)
	}
}

func menuRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, tool("lsx", "1.0.0", false), tool("lsy", "1.0.0", false))
	r.e.m.Categories = []string{"Network", "Storage"}
	r.e.m.Tools[0].Category, r.e.m.Tools[1].Category = "Network", "Storage"
	r.e.m.Tools[0].Examples = []manifest.Example{{Title: "Check it", Argv: []string{"-w"}}}
	return r
}

func TestPlainMenuChoosesAScenarioAndAsksToConfirm(t *testing.T) {
	r := menuRig(t)
	if c := r.do("install", "lsx"); c != 0 {
		t.Fatal(r.err)
	}
	h, _ := r.e.openHome()
	var out strings.Builder
	// category 1 (Network) → tool 1 (lsx) → scenario 1 → Enter accepts the default Y
	res, err := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n1\n\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || res.Tool != "lsx" || strings.Join(res.Args, " ") != "-w" {
		t.Fatalf("result %+v\n%s", res, out.String())
	}
	for _, want := range []string{"endoTools", "1) Network", "2) Storage", "lsx", "Command: lsx -w", "Run? [Y/n]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPlainMenuDeclineGoesBackAndQuitReturnsNil(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	// choose, decline, back out of the tool list, quit
	res, err := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n1\nn\nb\nq\n"), &out)
	if err != nil || res != nil {
		t.Errorf("res %+v err %v\n%s", res, err, out.String())
	}
}

func TestPlainMenuNotInstalledPointsAtInstall(t *testing.T) {
	r := menuRig(t)
	h, _ := r.e.openHome()
	var out strings.Builder
	res, _ := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\nb\nq\n"), &out)
	if res != nil || !strings.Contains(out.String(), "endy install lsx") {
		t.Errorf("res %+v\n%s", res, out.String())
	}
}

func TestPlainMenuSearchBadInputAndEOF(t *testing.T) {
	r := menuRig(t)
	h, _ := r.e.openHome()
	var out strings.Builder
	res, err := r.e.plainMenu(r.e.m, h, strings.NewReader("99\nxyz\n/zzzz\n/lsy\nb\n"), &out) // then EOF
	if err != nil || res != nil {
		t.Errorf("res %+v err %v", res, err)
	}
	for _, want := range []string{"Not a choice", "No tool matches", "lsy"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPlainMenuTypedArgumentsAreQuoted(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	res, _ := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n-a -n 5\ny\n"), &out)
	if res == nil || strings.Join(res.Args, "|") != "-a|-n|5" {
		t.Errorf("res %+v", res)
	}
}

func TestHandOffExecsAfterRecordingHistory(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	var path string
	var argv []string
	r.e.exec = func(p string, a []string) error { path, argv = p, a; return errors.New("stop") }
	r.out.Reset()
	r.e.handOff(&tui.Run{Tool: "lsx", Args: []string{"-w", "a b"}}, false)
	if !strings.HasSuffix(path, filepath.Join("bin", "lsx")) || strings.Join(argv, "|") != "lsx|-w|a b" {
		t.Errorf("exec(%q, %q)", path, argv)
	}
	if !strings.Contains(r.out.String(), "$ lsx -w 'a b'") {
		t.Errorf("the command was not echoed: %q", r.out)
	}
	h, _ := r.e.openHome()
	if es, _ := h.History(0); len(es) != 1 || es[0].Command != "lsx -w 'a b'" {
		t.Errorf("history = %+v", es)
	}
}

func TestHandOffMissingToolSaysSo(t *testing.T) {
	r := menuRig(t)
	if c := r.e.handOff(&tui.Run{Tool: "lsx"}, false); c != exitMissing {
		t.Errorf("exit %d", c)
	}
	if !errors.Is(launch.ErrNotFound, launch.ErrNotFound) || !strings.Contains(r.err.String(), "lsx") {
		t.Errorf("stderr %q", r.err)
	}
}

func TestAtoiOr(t *testing.T) {
	for in, want := range map[string]int{"12": 12, "": 7, "1x": 7, "-3": 7, "0": 0} {
		if got := atoiOr(in, 7); got != want {
			t.Errorf("atoiOr(%q) = %d, want %d", in, got, want)
		}
	}
}
