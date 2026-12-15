package main

import (
	"errors"
	"os"
	"os/exec"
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
	r.e.m.Tools[0].Flags = []manifest.Flag{
		{Flag: "-w", Kind: "bool", Help: "warn only"},
		{Flag: "-a", Kind: "bool", Help: "include all"},
		{Flag: "-n", Kind: "int", Arg: "N", Help: "how many", Min: ip(1), Max: ip(100)},
		{Flag: "-c", Kind: "string", Arg: "TEXT", Help: "contains"},
		{Flag: "-p", Kind: "string", Arg: "PASS", Help: "password", Secret: true}}
	r.e.m.Tools[0].Args = []manifest.Arg{{Name: "FILE", Kind: "path", Variadic: true}}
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

func ip(n int) *int { return &n }

// Choosing "Choose the options yourself" asks one question per row.
func TestPlainFormAsksOneQuestionPerRow(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	// cat 1, tool 1, scenario 2 (the blank form), then answers for rows:
	// -w y, -a (Enter = no), -n 500 (too big, asked again) then 5, -c "my text", -p secret, FILE "a b.pem", then run
	in := "1\n1\n2\ny\n\n500\n5\nmy text\nhunter2\n\"a b.pem\"\ny\n"
	res, err := r.e.plainMenu(r.e.m, h, strings.NewReader(in), &out)
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || strings.Join(res.Args, "|") != "-w|-n|5|-c|my text|-p|hunter2|a b.pem" {
		t.Fatalf("res %+v\n%s", res, out.String())
	}
	for _, want := range []string{"-n N [", "must be at most 100", "-p PASS [", "Command: lsx -w -n 5 -c 'my text' -p ••• 'a b.pem'", "Run? [Y/n]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "hunter2") {
		t.Errorf("the secret was printed:\n%s", out.String())
	}
}

func TestPlainFormDeclineGoesBack(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	res, _ := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n1\nn\nb\nq\n"), &out)
	if res != nil {
		t.Errorf("res %+v", res)
	}
}

func TestPlainFormRepeatsAWrongYesNoAnswer(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	res, _ := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n2\nmaybe\ny\n\n\n\n\n\ny\n"), &out)
	if res == nil || strings.Join(res.Args, "|") != "-w" || !strings.Contains(out.String(), "answer y or n") {
		t.Errorf("res %+v\n%s", res, out.String())
	}
}

func TestPlainFormLastTimeIsOfferedAndSecretsAreNotSaved(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	var out strings.Builder
	run := &tui.Run{Tool: "lsx", Args: []string{"-n", "7", "-p", "hunter2", "f.pem"}}
	r.e.remember(r.e.m, h, run)
	st, _ := h.Load()
	if _, argv, ok := st.Last("lsx"); !ok || strings.Join(argv, "|") != "-n|7|f.pem" {
		t.Fatalf("last = %v", argv)
	}
	if b, _ := os.ReadFile(h.StatePath()); strings.Contains(string(b), "hunter2") {
		t.Fatalf("a secret reached state.json:\n%s", b)
	}
	// "Last time" is scenario 1 and fills the form
	res, _ := r.e.plainMenu(r.e.m, h, strings.NewReader("1\n1\n1\n\n"), &out)
	if res == nil || strings.Join(res.Args, "|") != "-n|7|f.pem" || !strings.Contains(out.String(), "Last time") {
		t.Errorf("res %+v\n%s", res, out.String())
	}
}

func TestRememberFlagsOffSavesNothing(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	os.WriteFile(h.ConfigPath(), []byte("remember_flags = false\n"), 0o644)
	r.e.remember(r.e.m, h, &tui.Run{Tool: "lsx", Args: []string{"-w"}})
	if st, _ := h.Load(); len(st.LastArgs) != 0 {
		t.Errorf("last args = %v", st.LastArgs)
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

func TestHandOffMasksSecretsInHistoryAndTheEchoButPassesTheRealValue(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	var argv []string
	r.e.exec = func(p string, a []string) error { argv = a; return errors.New("stop") }
	r.out.Reset()
	r.e.handOff(&tui.Run{Tool: "lsx", Args: []string{"-n", "3", "-p", "hunter2", "my file.pem"}}, false)
	if strings.Join(argv, "|") != "lsx|-n|3|-p|hunter2|my file.pem" {
		t.Errorf("the tool must get the real value: %q", argv)
	}
	if !strings.Contains(r.out.String(), "$ lsx -n 3 -p ••• 'my file.pem'") || strings.Contains(r.out.String(), "hunter2") {
		t.Errorf("echo = %q", r.out)
	}
	h, _ := r.e.openHome()
	es, _ := h.History(0)
	if len(es) != 1 || es[0].Command != "lsx -n 3 -p ••• 'my file.pem'" {
		t.Errorf("history = %+v", es)
	}
	if b, _ := os.ReadFile(h.HistoryPath()); strings.Contains(string(b), "hunter2") {
		t.Errorf("history.log holds the secret: %s", b)
	}
	if b, _ := os.ReadFile(h.StatePath()); strings.Contains(string(b), "hunter2") {
		t.Errorf("state.json holds the secret: %s", b)
	}
	st, _ := h.Load()
	if _, last, ok := st.Last("lsx"); !ok || strings.Join(last, "|") != "-n|3|my file.pem" {
		t.Errorf("last = %q", last)
	}
}

func TestHandOffWithSudoKeepsTheMaskAligned(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	if _, err := exec.LookPath("sudo"); err != nil {
		t.Skip("no sudo here")
	}
	var argv []string
	r.e.exec = func(p string, a []string) error { argv = a; return errors.New("stop") }
	r.out.Reset()
	r.e.handOff(&tui.Run{Tool: "lsx", Sudo: true, Args: []string{"-p", "hunter2"}}, false)
	if len(argv) < 4 || argv[0] != "sudo" || argv[len(argv)-1] != "hunter2" {
		t.Fatalf("argv = %q", argv)
	}
	if strings.Contains(r.out.String(), "hunter2") || !strings.Contains(r.out.String(), "-p •••") {
		t.Errorf("echo = %q", r.out)
	}
}

func TestHandOffRunsTheModesOwnCommand(t *testing.T) {
	r := menuRig(t)
	r.e.m.Tools[0].Install.Bins = []manifest.Bin{{Path: "lsx", Name: "lsx"}, {Path: "lsx", Name: "lsx-two"}}
	n, b := asset("lsx", "1.0.0", "echo hi")
	r.src.files[n] = b
	if c := r.do("install", "lsx"); c != 0 {
		t.Fatal(r.err)
	}
	var argv []string
	r.e.exec = func(p string, a []string) error { argv = a; return errors.New("stop") }
	r.e.handOff(&tui.Run{Tool: "lsx", Bin: "lsx-two", Args: []string{"-w"}}, false)
	if len(argv) == 0 || argv[0] != "lsx-two" {
		t.Errorf("argv = %q", argv)
	}
	r.err.Reset()
	if c := r.e.handOff(&tui.Run{Tool: "lsx", Bin: "rm"}, false); c == 0 || !strings.Contains(r.err.String(), `no command "rm"`) {
		t.Errorf("a bin the tool does not own must be refused: %d %q", c, r.err)
	}
}

func TestHandOffMissingToolOffersToInstall(t *testing.T) {
	r := menuRig(t)
	if c := r.e.handOff(&tui.Run{Tool: "lsx"}, false); c != exitMissing || !strings.Contains(r.err.String(), "endy install lsx") {
		t.Errorf("exit %d: %q", c, r.err)
	}
}

func TestHandOffStayAndExecAgreeOnWhatTheyRecord(t *testing.T) {
	r := menuRig(t)
	r.do("install", "lsx")
	r.e.exec = func(string, []string) error { return errors.New("stop") }
	r.e.handOff(&tui.Run{Tool: "lsx", Args: []string{"-p", "s3"}}, false)
	r.e.handOff(&tui.Run{Tool: "lsx", Args: []string{"-p", "s3"}}, true)
	h, _ := r.e.openHome()
	es, _ := h.History(0)
	if len(es) != 2 || es[0].Command != es[1].Command || strings.Contains(es[0].Command, "s3") {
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
