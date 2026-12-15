package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func home(t *testing.T) *Home {
	t.Helper()
	h, err := Open(filepath.Join(t.TempDir(), ".endotools"))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestMissingStateIsEmpty(t *testing.T) {
	s, err := home(t).Load()
	if err != nil || len(s.Installed) != 0 || s.Version != 1 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestStateRoundTripAndNoTempLeftovers(t *testing.T) {
	h := home(t)
	s := New()
	s.Installed["lsdisk"] = Installed{Version: "1.0.0", Verified: true, Bins: []string{"lsdisk"}}
	s.Favourites = []string{"lsdisk"}
	if err := h.Save(s); err != nil {
		t.Fatal(err)
	}
	got, err := h.Load()
	if err != nil || got.Installed["lsdisk"].Version != "1.0.0" || got.Favourites[0] != "lsdisk" {
		t.Fatalf("%+v %v", got, err)
	}
	es, _ := os.ReadDir(h.Root)
	for _, e := range es {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestDamagedAndNewerStateAreRefused(t *testing.T) {
	h := home(t)
	os.WriteFile(h.StatePath(), []byte("{not json"), 0o644)
	if _, err := h.Load(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damaged: %v", err)
	}
	os.WriteFile(h.StatePath(), []byte(`{"version":9}`), 0o644)
	if _, err := h.Load(); err == nil || !strings.Contains(err.Error(), "upgrade endy") {
		t.Fatalf("newer: %v", err)
	}
	// A refused load must not have modified the file.
	if b, _ := os.ReadFile(h.StatePath()); string(b) != `{"version":9}` {
		t.Fatal("state file was rewritten")
	}
}

func TestConfigDefaultsUnknownKeysAndBadTheme(t *testing.T) {
	h := home(t)
	c, err := h.LoadConfig()
	if err != nil || c.Theme != "dark" || !c.Splash || c.UpdateCheckHours != 6 {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	os.WriteFile(h.ConfigPath(), []byte("theme = \"neon\"\nmystery = 3\nstay = true\n"), 0o644)
	c, err = h.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.Theme != "dark" || !c.Stay || !c.Splash {
		t.Fatalf("merge over defaults: %+v", c)
	}
	joined := strings.Join(c.Unknown, "|")
	if !strings.Contains(joined, "mystery") || !strings.Contains(joined, "neon") {
		t.Fatalf("unknown not reported: %v", c.Unknown)
	}
	os.WriteFile(h.ConfigPath(), []byte("theme = = ="), 0o644)
	if _, err := h.LoadConfig(); err == nil {
		t.Fatal("syntax error must be reported")
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{"-w": "-w", "a b": "'a b'", "": "''", "it's": `'it'\''s'`, "$HOME": "'$HOME'", "/a/b.c": "/a/b.c"}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestHistoryAppendOrderAndOneLinePerRecord(t *testing.T) {
	h := home(t)
	h.AppendHistory("lsdisk", "1.0.0", "/tmp", []string{"-full", "70"})
	h.AppendHistory("lsfd", "1.0.0", "/a\tb", []string{"-w", "/My Disk\nx"})
	es, err := h.History(0)
	if err != nil || len(es) != 2 {
		t.Fatalf("%v %v", es, err)
	}
	if es[0].Tool != "lsfd" || es[1].Tool != "lsdisk" {
		t.Fatalf("not newest first: %+v", es)
	}
	if es[1].Command != "-full 70" {
		t.Fatalf("command: %q", es[1].Command)
	}
	if strings.ContainsAny(es[0].Cwd+es[0].Command, "\t\n") {
		t.Fatalf("separators leaked: %+v", es[0])
	}
	if one, _ := h.History(1); len(one) != 1 || one[0].Tool != "lsfd" {
		t.Fatalf("limit: %+v", one)
	}
}

func TestHistoryRotates(t *testing.T) {
	h := home(t)
	big := strings.Repeat("x", historyLimit)
	os.WriteFile(h.HistoryPath(), []byte(big), 0o600)
	h.AppendHistory("lsdisk", "1.0.0", "/", nil)
	if _, err := os.Stat(h.HistoryPath() + ".1"); err != nil {
		t.Fatal("old log not kept")
	}
	if fi, _ := os.Stat(h.HistoryPath()); fi.Size() > 200 {
		t.Fatalf("new log not fresh: %d bytes", fi.Size())
	}
}

func TestSaveTheme(t *testing.T) {
	h, _ := Open(t.TempDir())
	if err := h.SaveTheme("amber"); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.LoadConfig(); c.Theme != "amber" {
		t.Errorf("theme = %q", c.Theme)
	}
	// Other keys, comments and spacing survive a change.
	os.WriteFile(h.ConfigPath(), []byte("# mine\nsplash = false\n  theme   = \"dark\"  # old\nwidgets = [\"clock\"]\n"), 0o644)
	if err := h.SaveTheme("matrix"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(h.ConfigPath())
	for _, want := range []string{"# mine", "splash = false", `theme = "matrix"`, `widgets = ["clock"]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config lost %q:\n%s", want, b)
		}
	}
	if strings.Count(string(b), "theme") != 1 {
		t.Errorf("theme written twice:\n%s", b)
	}
	// A file with no theme line gets one, and keeps everything else.
	os.WriteFile(h.ConfigPath(), []byte("splash = false\n"), 0o644)
	h.SaveTheme("light")
	c, _ := h.LoadConfig()
	if c.Theme != "light" || c.Splash {
		t.Errorf("config = %+v", c)
	}
	if err := h.SaveTheme("neon"); err == nil {
		t.Error("an unknown theme was accepted")
	}
}

func TestLastArgsRoundTripAndForget(t *testing.T) {
	s := New()
	s.SetLast("lsdns", "watch", []string{"-c", "chrome"})
	if mode, argv, ok := s.Last("lsdns"); !ok || mode != "watch" || strings.Join(argv, " ") != "-c chrome" {
		t.Fatalf("last = %q %v %v", mode, argv, ok)
	}
	s.SetLast("lsdisk", "", []string{"-w"})
	if mode, _, ok := s.Last("lsdisk"); !ok || mode != "" {
		t.Errorf("mode = %q ok %v", mode, ok)
	}
	// running with nothing forgets, so "no arguments" is not offered back
	s.SetLast("lsdns", "", nil)
	if _, _, ok := s.Last("lsdns"); ok || s.LastMode["lsdns"] != "" {
		t.Error("an empty run should clear the entry and its mode")
	}
	// and survives a save and a load
	h := home(t)
	if err := h.Save(s); err != nil {
		t.Fatal(err)
	}
	got, _ := h.Load()
	if _, argv, ok := got.Last("lsdisk"); !ok || strings.Join(argv, " ") != "-w" {
		t.Errorf("after reload: %v %v", argv, ok)
	}
}

func TestQuoteLeavesTheMaskAlone(t *testing.T) {
	if got := QuoteArgv([]string{"-p", Mask, "a b"}); got != "-p ••• 'a b'" {
		t.Errorf("got %s", got)
	}
}
