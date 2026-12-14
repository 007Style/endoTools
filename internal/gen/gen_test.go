package gen

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
)

func help(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "manifest", "help", name+".txt"))
	if err != nil {
		t.Skipf("no help file: %v", err)
	}
	return string(b)
}

func flagsOf(t *testing.T, name string) map[string]manifest.Flag {
	t.Helper()
	m := map[string]manifest.Flag{}
	for _, r := range ScanOptions(help(t, name)) {
		if f, ok := FlagFromRow(r.Left, r.Help); ok {
			m[f.Flag] = f
		}
	}
	return m
}

func TestShellOptionsBlock(t *testing.T) {
	f := flagsOf(t, "lsfd")
	if len(f) != 12 {
		t.Fatalf("lsfd: want 12 flags, got %d: %v", len(f), SortedKeys(f))
	}
	if f["-p"].Kind != "int" && f["-p"].Kind != "pid" {
		t.Errorf("-p kind %q", f["-p"].Kind)
	}
	if f["-p"].Kind != "pid" {
		t.Errorf("-p PID should be pid, got %q", f["-p"].Kind)
	}
	if f["-w"].Kind != "path" || f["-D"].Kind != "path" {
		t.Errorf("-w/-D should be path: %q %q", f["-w"].Kind, f["-D"].Kind)
	}
	if f["-a"].Kind != "bool" || f["-n"].Kind != "bool" {
		t.Errorf("bool flags wrong")
	}
	if !f["-h"].Hidden || !f["-V"].Hidden {
		t.Errorf("meta flags must be hidden")
	}
	if f["-c"].Kind != "string" {
		t.Errorf("-c NAME should be string, got %q", f["-c"].Kind)
	}
}

func TestLongFlagWithAliasAndDefault(t *testing.T) {
	f := flagsOf(t, "endoshell")
	th, ok := f["--theme"]
	if !ok {
		t.Fatalf("--theme missing: %v", SortedKeys(f))
	}
	if !reflect.DeepEqual(th.Aliases, []string{"-t"}) || th.Kind != "string" || th.Arg != "THEME" {
		t.Errorf("theme: %+v", th)
	}
	if f["--no-splash"].Kind != "bool" {
		t.Errorf("--no-splash: %+v", f["--no-splash"])
	}
	if !f["--help"].Hidden || !f["--version"].Hidden {
		t.Errorf("clap meta flags must be hidden")
	}
}

func TestSetValuedAndWrappedArgparse(t *testing.T) {
	f := flagsOf(t, "dtop")
	r, ok := f["--refresh"]
	if !ok {
		t.Fatalf("--refresh missing: %v", SortedKeys(f))
	}
	want := []string{"2", "5", "10", "30", "60", "120", "300"}
	if r.Kind != "enum" || !reflect.DeepEqual(r.Choices, want) || r.Default != "10" {
		t.Errorf("refresh: %+v", r)
	}
	if !reflect.DeepEqual(r.Aliases, []string{"-r"}) {
		t.Errorf("refresh aliases: %v", r.Aliases)
	}
	// The help says "default: best for this OS", which is not a choice, so no default.
	b := f["--backend"]
	if b.Kind != "enum" || !reflect.DeepEqual(b.Choices, []string{"auto", "psutil"}) || b.Default != "" {
		t.Errorf("backend: %+v", b)
	}
	if f["--demo"].Kind != "bool" || f["--doctor"].Kind != "bool" {
		t.Errorf("bools wrong")
	}
}

func TestMultiValueArgparse(t *testing.T) {
	f := flagsOf(t, "gitPulse")
	r := f["--repos"]
	if !r.Multi || r.Kind != "path" || r.Default != "." {
		t.Errorf("repos: %+v", r)
	}
	if f["--depth"].Kind != "int" || f["--depth"].Default != "2" {
		t.Errorf("depth: %+v", f["--depth"])
	}
	if f["--stale-days"].Kind != "int" || f["--stale-days"].Default != "90" {
		t.Errorf("stale-days: %+v", f["--stale-days"])
	}
}

func TestChoicesInBraces(t *testing.T) {
	f := flagsOf(t, "qrTxtGen")
	e := f["--error"]
	if e.Kind != "enum" || !reflect.DeepEqual(e.Choices, []string{"L", "M", "Q", "H"}) {
		t.Errorf("error: %+v", e)
	}
	if f["--save"].Kind != "path" {
		t.Errorf("--save: %+v", f["--save"])
	}
}

func TestLongOptionsWithRangeAndAngleArgs(t *testing.T) {
	f := flagsOf(t, "cowntdown")
	g := f["--glitch"]
	if g.Kind != "int" || g.Min == nil || *g.Min != 0 || *g.Max != 100 {
		t.Errorf("glitch: %+v", g)
	}
	if f["--scale"].Kind != "int" || f["--fps"].Kind != "int" || f["--fps"].Default != "10" {
		t.Errorf("scale/fps: %+v %+v", f["--scale"], f["--fps"])
	}
	if f["--explode"].Kind != "bool" || f["--rainbow"].Kind != "bool" {
		t.Errorf("bools")
	}
	if f["--color"].Kind != "string" {
		t.Errorf("color: %+v", f["--color"])
	}
}

func TestNetPing(t *testing.T) {
	f := flagsOf(t, "netPing")
	if f["--interval"].Kind != "int" && f["--interval"].Arg == "" {
		t.Errorf("interval: %+v", f["--interval"])
	}
	if f["--hosts-file"].Kind != "path" {
		t.Errorf("hosts-file: %+v", f["--hosts-file"])
	}
	if f["--live"].Kind != "bool" {
		t.Errorf("live")
	}
}

func TestPiKillFlagsAreBools(t *testing.T) {
	f := flagsOf(t, "piKill")
	for _, k := range []string{"-f", "-t", "-tt", "-ttt", "-tttt"} {
		if f[k].Kind != "bool" {
			t.Errorf("%s: %+v", k, f[k])
		}
	}
}

func TestQcrypt(t *testing.T) {
	f := flagsOf(t, "qencrypt")
	if f["-s"].Kind != "int" || f["-p"].Kind != "string" || f["-o"].Kind != "string" {
		t.Errorf("qencrypt: %+v %+v %+v", f["-s"], f["-p"], f["-o"])
	}
}

func TestArgs(t *testing.T) {
	a := ScanArgs(help(t, "lsyou"))
	if len(a) != 2 || a[0].Name != "USERNAME" || !a[0].Required || a[1].Name != "DIR" || a[1].Required {
		t.Fatalf("lsyou args: %+v", a)
	}
	if a[1].Kind != "path" {
		t.Errorf("DIR kind %q", a[1].Kind)
	}
	if got := ScanArgs(help(t, "lsfd")); len(got) != 0 {
		t.Errorf("lsfd has no ARGUMENTS block, got %+v", got)
	}
}

func TestUsage(t *testing.T) {
	cases := map[string]string{
		"lsme":    "lsme [-h] [-r] [DIR]",
		"lsfd":    "lsfd [-h] [-V] [-a] [-n] [-r] [-s] [-p PID] [-c NAME] [-u USER] [-t TYPE] [-w PATH] [-D DIR]",
		"netPing": "netping [OPTIONS] [host ...]",
	}
	for tool, want := range cases {
		if got := ExtractUsage(help(t, tool), tool); got != want {
			t.Errorf("%s usage:\n got %q\nwant %q", tool, got, want)
		}
	}
	if got := ExtractUsage(help(t, "lsenv"), "lsenv"); got == "" || got[:5] != "lsenv" {
		t.Errorf("lsenv usage %q", got)
	}
}

func TestSplitCommand(t *testing.T) {
	ok := []struct {
		in   string
		argv []string
		sudo bool
	}{
		{"lsdisk -w", []string{"-w"}, false},
		{"lsdisk -io 5", []string{"-io", "5"}, false},
		{"sudo lsunix -c", []string{"-c"}, true},
		{`lsfd -w "/Volumes/My Disk"`, []string{"-w", "/Volumes/My Disk"}, false},
		{"lsdisk", nil, false},
	}
	for _, c := range ok {
		argv, sudo, good := SplitCommand(c.in, firstWord(c.in))
		if !good || sudo != c.sudo || len(argv) != len(c.argv) || (len(argv) > 0 && !reflect.DeepEqual(argv, c.argv)) {
			t.Errorf("%q: argv=%v sudo=%v ok=%v", c.in, argv, sudo, good)
		}
	}
	bad := []string{"lsdisk -q && echo hi", "lsdisk | head", "lsdisk $HOME", "lsdisk `x`", "lsdisk > f", "lsdisk 'unclosed", "cp a b"}
	for _, in := range bad {
		if _, _, good := SplitCommand(in, "lsdisk"); good {
			t.Errorf("%q must be refused", in)
		}
	}
	if _, _, good := SplitCommand("lsfd -p 1", "lslimit"); good {
		t.Error("a different program must be refused")
	}
}

func firstWord(s string) string {
	for i, r := range s {
		if r == ' ' {
			w := s[:i]
			if w == "sudo" {
				return firstWord(s[i+1:])
			}
			return w
		}
	}
	return s
}
