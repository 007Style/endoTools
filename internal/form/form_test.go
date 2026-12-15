package form

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
)

func ip(n int) *int { return &n }

// disk is a tool with one flag of most kinds, a positional and no modes.
func disk() *manifest.Tool {
	return &manifest.Tool{Name: "lsdisk", Install: manifest.Install{Bins: []manifest.Bin{{Name: "lsdisk"}}},
		Flags: []manifest.Flag{
			{Flag: "-V", Kind: "bool", Hidden: true},
			{Flag: "-v", Kind: "bool", Help: "verbose"},
			{Flag: "-full", Kind: "int", Arg: "PCT", Min: ip(1), Max: ip(100), Default: "90"},
			{Flag: "-w", Kind: "bool", Aliases: []string{"--warn"}},
			{Flag: "-t", Kind: "duration", Arg: "DUR"},
			{Flag: "-p", Kind: "port", Arg: "PORT"},
			{Flag: "-pid", Kind: "pid", Arg: "PID"},
			{Flag: "-sort", Kind: "enum", Choices: []string{"name", "size"}},
			{Flag: "-c", Kind: "string", Arg: "TEXT"},
			{Flag: "--pass", Kind: "string", Arg: "PASS", Secret: true},
			{Flag: "-mac", Kind: "bool", OS: []string{"macos"}},
			{Flag: "-r", Aliases: []string{"--repos"}, Kind: "path", Arg: "DIR", Multi: true},
			{Flag: "-e", Kind: "string", Arg: "EXPR", Repeatable: true},
			{Flag: "-a", Kind: "bool", Requires: []string{"-w"}, Conflicts: []string{"-v"}},
		},
		Args: []manifest.Arg{{Name: "FILE", Kind: "path", Variadic: true}}}
}

func mustNew(t *testing.T, tool *manifest.Tool, mode, goos string) *Spec {
	t.Helper()
	s, err := New(tool, mode, goos)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFieldOrderIsBoolsThenValuesThenArgs(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	var keys []string
	for _, f := range s.Fields {
		keys = append(keys, f.Key)
	}
	want := "-v,-w,-a,-full,-t,-p,-pid,-sort,-c,--pass,-r,-e,FILE"
	if got := strings.Join(keys, ","); got != want {
		t.Errorf("order\n got %s\nwant %s", got, want)
	}
}

func TestHiddenAndOtherPlatformFlagsAreLeftOut(t *testing.T) {
	linux := mustNew(t, disk(), "", "linux")
	if linux.Index("-V") >= 0 || linux.Index("-mac") >= 0 {
		t.Error("hidden flag or a macOS-only flag is on a Linux form")
	}
	mac := mustNew(t, disk(), "", "macos")
	if mac.Index("-mac") < 0 {
		t.Error("macOS-only flag missing on macOS")
	}
}

func TestArgvOrderQuotingAndSecrets(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	v := Values{"-w": "true", "-full": "70", "-c": "my disk", "--pass": "s3 cret", "FILE": `a.pem "b c.pem"`}
	args, secret := s.Argv(v)
	want := []string{"-w", "-full", "70", "-c", "my disk", "--pass", "s3 cret", "a.pem", "b c.pem"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("argv = %q", args)
	}
	if !reflect.DeepEqual(secret, []int{6}) {
		t.Errorf("secret = %v", secret)
	}
	p := s.Preview(v, true)
	if p != "sudo lsdisk -w -full 70 -c 'my disk' --pass ••• a.pem 'b c.pem'" {
		t.Errorf("preview = %s", p)
	}
	if strings.Contains(p, "s3") {
		t.Error("the secret is in the preview")
	}
}

func TestRepeatableAndMultiFlags(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	args, _ := s.Argv(Values{"-r": "a b", "-e": "x 'y z'"})
	want := []string{"-r", "a", "b", "-e", "x", "-e", "y z"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("argv = %q, want %q", args, want)
	}
}

func TestSpacesInPathsSurviveToTheShellLine(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	v := Values{"FILE": `"/Users/me/My Certs/a.pem"`}
	if got := s.Preview(v, false); got != "lsdisk '/Users/me/My Certs/a.pem'" {
		t.Errorf("preview = %s", got)
	}
	if args, _ := s.Argv(v); len(args) != 1 || args[0] != "/Users/me/My Certs/a.pem" {
		t.Errorf("argv = %q", args)
	}
}

func TestValidateEveryKind(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	cases := []struct {
		key, val, want string // want "" means valid
	}{
		{"-full", "70", ""}, {"-full", "0", "at least 1"}, {"-full", "101", "at most 100"},
		{"-full", "x", "whole number"}, {"-full", "7.5", "whole number"},
		{"-t", "30s", ""}, {"-t", "1h30m", ""}, {"-t", "2d", ""}, {"-t", "soon", "duration"}, {"-t", "5", ""},
		{"-p", "443", ""}, {"-p", "0", "port number"}, {"-p", "70000", "port number"}, {"-p", "http", "port number"},
		{"-pid", "1234", ""}, {"-pid", "1,2,3", ""}, {"-pid", "-4", "process id"}, {"-pid", "abc", "process id"},
		{"-sort", "size", ""}, {"-sort", "age", "one of: name, size"},
		{"-c", "anything goes", ""}, {"-c", "a\nb", "line break"},
		{"FILE", "-rf", "starts with -"}, {"FILE", "ok.pem", ""},
		{"-r", "'unclosed", "quote is not closed"},
	}
	for _, c := range cases {
		errs := s.Validate(Values{c.key: c.val})
		got := ""
		for _, e := range errs {
			if e.Key == c.key {
				got = e.Msg
			}
		}
		if c.want == "" && got != "" {
			t.Errorf("%s=%q should be valid, got %q", c.key, c.val, got)
		}
		if c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s=%q: got %q, want it to mention %q", c.key, c.val, got, c.want)
		}
	}
}

func TestEmptyValuesAreNotErrorsUnlessRequired(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	if errs := s.Validate(Values{"-full": "  ", "-sort": ""}); len(errs) != 0 {
		t.Errorf("blank optional fields: %v", errs)
	}
}

func TestRequiresAndConflicts(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	errs := s.Validate(Values{"-a": "true"})
	if len(errs) != 1 || !strings.Contains(errs[0].Msg, "needs -w") {
		t.Errorf("requires: %v", errs)
	}
	errs = s.Validate(Values{"-a": "true", "-w": "true", "-v": "true"})
	if len(errs) != 1 || !strings.Contains(errs[0].Msg, "cannot be used with -v") {
		t.Errorf("conflicts: %v", errs)
	}
	if errs = s.Validate(Values{"-a": "true", "-w": "true"}); len(errs) != 0 {
		t.Errorf("valid combination: %v", errs)
	}
}

func TestSplitAndJoinRoundTrip(t *testing.T) {
	for _, in := range [][]string{{"a", "b"}, {"a b", "c"}, {"it's", `say "hi"`}, {""}, {"-x", "$HOME", "a;b"}, {"back\\slash"}} {
		got, err := Split(Join(in))
		if err != nil || !reflect.DeepEqual(got, in) {
			t.Errorf("%q -> %q -> %q (%v)", in, Join(in), got, err)
		}
	}
	if got, _ := Split("  a   b  "); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("spaces: %q", got)
	}
	if _, err := Split(`"open`); err == nil {
		t.Error("an open quote must be an error")
	}
}

func TestSeedMapsAliasesValuesAndPositionals(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	v, notes := s.Seed([]string{"--warn", "-full", "70", "--repos", "a", "b", "-e", "x", "-e", "y", "f1", "f2"})
	if len(notes) != 0 {
		t.Errorf("notes = %v", notes)
	}
	want := Values{"-w": "true", "-full": "70", "-r": "a b", "-e": "x y", "FILE": "f1 f2"}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("values\n got %v\nwant %v", v, want)
	}
}

func TestSeedReportsWhatItCannotPlace(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	_, notes := s.Seed([]string{"-bogus", "-mac", "-full"})
	joined := strings.Join(notes, "|")
	for _, w := range []string{"unknown option -bogus", "-full has no value"} {
		if !strings.Contains(joined, w) {
			t.Errorf("notes %q lack %q", joined, w)
		}
	}
}

func TestSeedDoubleDashEndsOptions(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	v, _ := s.Seed([]string{"-w", "--", "-odd"})
	if v["FILE"] != "-odd" {
		t.Errorf("values = %v", v)
	}
}

func TestSecretsAreNotSaved(t *testing.T) {
	s := mustNew(t, disk(), "", "linux")
	v := s.WithoutSecrets(Values{"--pass": "x", "-c": "y"})
	if _, ok := v["--pass"]; ok || v["-c"] != "y" {
		t.Errorf("values = %v", v)
	}
}

// ── modes ──────────────────────────────────────────────────────────────

func multi() *manifest.Tool {
	return &manifest.Tool{Name: "lsdns",
		Install: manifest.Install{Bins: []manifest.Bin{{Name: "qencrypt"}, {Name: "qdecrypt"}}},
		Flags: []manifest.Flag{
			{Flag: "-e", Kind: "bool"}, {Flag: "-w", Kind: "bool"}, {Flag: "-n", Kind: "bool"},
			{Flag: "-f", Kind: "path", Arg: "FILE"}, {Flag: "-l", Kind: "duration", Arg: "DUR"}},
		Args: []manifest.Arg{{Name: "HOST", Kind: "host", Required: true}},
		Modes: []manifest.Mode{
			{Name: "summary", Flags: []string{"-l"}},
			{Name: "watch", Flags: []string{"-l"}, Fixed: []string{"-w"}},
			{Name: "names", Flags: []string{"-l"}, Fixed: []string{"-n"}, Sudo: true},
			{Name: "file", Flags: []string{"-f", "-e"}, Required: []string{"-f"}},
			{Name: "probe", Flags: []string{"-l"}, Args: []string{"HOST"}, Bin: "qdecrypt"},
		}}
}

func TestModeFixedFlagsAreAddedAndNotRows(t *testing.T) {
	s := mustNew(t, multi(), "watch", "linux")
	if s.Index("-w") >= 0 {
		t.Error("a fixed flag is a row")
	}
	if got := s.Preview(Values{"-l": "5m"}, false); got != "qencrypt -w -l 5m" {
		t.Errorf("preview = %s", got)
	}
}

func TestModeRequiredFlagAndBinAndSudo(t *testing.T) {
	file := mustNew(t, multi(), "file", "linux")
	if errs := file.Validate(Values{}); len(errs) != 1 || errs[0].Msg != "required" || errs[0].Key != "-f" {
		t.Errorf("errs = %v", errs)
	}
	if errs := file.Validate(Values{"-f": "x.log"}); len(errs) != 0 {
		t.Errorf("errs = %v", errs)
	}
	if mustNew(t, multi(), "probe", "linux").Bin() != "qdecrypt" {
		t.Error("mode bin ignored")
	}
	if !mustNew(t, multi(), "names", "linux").NeedsSudo() || mustNew(t, multi(), "summary", "linux").NeedsSudo() {
		t.Error("mode sudo wrong")
	}
}

func TestModeOnlyShowsItsOwnFlagsAndArgs(t *testing.T) {
	s := mustNew(t, multi(), "summary", "linux")
	if s.Index("-f") >= 0 || s.Index("HOST") >= 0 {
		t.Error("another mode's field is shown")
	}
	if mustNew(t, multi(), "probe", "linux").Index("HOST") < 0 {
		t.Error("mode arg missing")
	}
}

func TestUnknownModeIsAnError(t *testing.T) {
	if _, err := New(multi(), "nope", "linux"); err == nil {
		t.Error("expected an error")
	}
	if _, err := New(disk(), "x", "linux"); err == nil {
		t.Error("a tool with no modes has no mode x")
	}
}

func TestFitPicksTheModeThatExplainsTheArgv(t *testing.T) {
	cases := map[string][]string{
		"summary": {"-l", "1h"},
		"watch":   {"-w"},
		"names":   {"-n"},
		"file":    {"-f", "dns.log"},
	}
	for want, argv := range cases {
		s, v, notes := Fit(multi(), argv, "linux")
		if s.ModeName() != want || len(notes) != 0 {
			t.Errorf("%v -> mode %s notes %v", argv, s.ModeName(), notes)
		}
		if got, _ := s.Argv(v); !reflect.DeepEqual(got, argv) {
			t.Errorf("%v round-trips to %v", argv, got)
		}
	}
}

func TestCarryKeepsOnlyWhatStillApplies(t *testing.T) {
	a := mustNew(t, multi(), "summary", "linux")
	b := mustNew(t, multi(), "file", "linux")
	got := b.Carry(a.Carry(Values{"-l": "5m", "-f": "x"}))
	if len(got) != 0 {
		t.Errorf("carry = %v", got)
	}
}

// ── the real manifest ──────────────────────────────────────────────────

func realManifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Load(filepath.Join("..", "..", "manifest", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// An example is something a person will press Enter on. It must fill the form
// without losing a token, and the form must give the same command back.
func TestEveryExampleRoundTripsThroughItsForm(t *testing.T) {
	m := realManifest(t)
	n := 0
	for i := range m.Tools {
		tool := &m.Tools[i]
		for _, ex := range tool.Examples {
			n++
			s, v, notes := Fit(tool, ex.Argv, "macos")
			if len(notes) != 0 {
				t.Errorf("%s %q: %v", tool.Name, ex.Title, notes)
				continue
			}
			got, _ := s.Argv(v)
			if !sameCommand(tool, ex.Argv, got) {
				t.Errorf("%s %q: argv %q came back as %q (mode %s)", tool.Name, ex.Title, ex.Argv, got, s.ModeName())
			}
		}
	}
	if n == 0 {
		t.Fatal("no examples were checked")
	}
	t.Logf("%d examples round-trip", n)
}

// sameCommand compares two argvs ignoring the order the form puts them in and
// which alias was typed. It compares what the tool will see.
func sameCommand(t *manifest.Tool, a, b []string) bool {
	norm := func(argv []string) []string {
		var out []string
		for i := 0; i < len(argv); i++ {
			tok := argv[i]
			if f := t.FlagByToken(tok); f != nil && strings.HasPrefix(tok, "-") {
				tok = f.Flag
				if f.Kind != "bool" && i+1 < len(argv) {
					i++
					tok += "\x00" + argv[i]
				}
			}
			out = append(out, tok)
		}
		sortStrings(out)
		return out
	}
	return reflect.DeepEqual(norm(a), norm(b))
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Every mode of every tool must build a form, and filling its required rows
// must make it valid.
func TestEveryModeBuildsAndRunsOnceItsRequiredRowsAreFilled(t *testing.T) {
	m := realManifest(t)
	for i := range m.Tools {
		tool := &m.Tools[i]
		modes := []string{""}
		if len(tool.Modes) > 0 {
			modes = nil
			for _, md := range tool.Modes {
				modes = append(modes, md.Name)
			}
		}
		for _, mode := range modes {
			for _, goos := range manifest.OSes {
				s, err := New(tool, mode, goos)
				if err != nil {
					t.Errorf("%s/%s: %v", tool.Name, mode, err)
					continue
				}
				v := Values{}
				for _, f := range s.Fields {
					if f.Required {
						v[f.Key] = sample(f)
					}
				}
				if errs := s.Validate(v); len(errs) != 0 {
					t.Errorf("%s/%s on %s: %v with %v", tool.Name, mode, goos, errs, v)
				}
				if cmd := s.Preview(v, false); !strings.HasPrefix(cmd, s.Bin()) {
					t.Errorf("%s/%s: preview %q", tool.Name, mode, cmd)
				}
			}
		}
	}
}

// Every optional value row, filled with a sample that fits its kind, is valid.
func TestEveryFlagAcceptsASampleOfItsKind(t *testing.T) {
	m := realManifest(t)
	for i := range m.Tools {
		tool := &m.Tools[i]
		s, err := New(tool, "", "macos")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range s.Fields {
			if f.IsBool() {
				continue
			}
			if errs := s.Validate(Values{f.Key: sample(f)}); hasKey(errs, f.Key) {
				t.Errorf("%s %s (%s): sample %q rejected: %v", tool.Name, f.Key, f.Kind, sample(f), errs)
			}
		}
	}
}

func hasKey(errs []FieldError, key string) bool {
	for _, e := range errs {
		if e.Key == key {
			return true
		}
	}
	return false
}

// sample is a value that suits a field's kind, for tests.
func sample(f Field) string {
	switch f.Kind {
	case "int", "float":
		if f.Min != nil {
			return itoa(*f.Min)
		}
		return "1"
	case "port":
		return "443"
	case "pid":
		return "1234"
	case "duration":
		return "5s"
	case "enum":
		return f.Choices[0]
	case "host":
		return "example.com"
	case "path":
		return "some/file"
	}
	return "text"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}

func TestNoFileIOInThisPackage(t *testing.T) {
	// The package's own sources must not import os, os/exec or net.
	ents, _ := os.ReadDir(".")
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(e.Name())
		for _, bad := range []string{`"os"`, `"os/exec"`, `"net"`, `"net/http"`} {
			if strings.Contains(string(b), "\t"+bad+"\n") {
				t.Errorf("%s imports %s", e.Name(), bad)
			}
		}
	}
}
