package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
)

// fake is an in-memory Backend.
type fake struct {
	mu       sync.Mutex
	m        *manifest.Manifest
	tg       platform.Target
	st       *state.State
	cfg      state.Config
	theme    string
	opened   []string
	installs []string
	removes  []string
	copied   []string
	copyErr  error
	failOn   string
	runErr   error
	gate     chan struct{} // when set, Install waits for it to close
}

var one, hundred = 1, 100

func tl(name, cat, ver string, ex ...manifest.Example) manifest.Tool {
	return manifest.Tool{Name: name, Title: name + " title", Category: cat, Summary: name + " summary", Version: ver,
		Repo: "007Style/" + name, Usage: name + " [-a]", Emoji: "🔧",
		Platforms: map[string]string{"macos": "full", "linux": "full"},
		Install:   manifest.Install{Kind: manifest.KindArchive, Checksums: "digest"}, Examples: ex,
		Flags: []manifest.Flag{{Flag: "-a", Kind: "bool", Help: "include all " + name + " things"}}}
}

func newFake() *fake {
	disk := tl("lsdisk", "Storage", "1.1.0", manifest.Example{Title: "Anything about to fill up?", Argv: []string{"-w"}},
		manifest.Example{Title: "Which disk is busy?", Argv: []string{"-io", "5"}})
	disk.Flags = []manifest.Flag{
		{Flag: "-w", Kind: "bool", Help: "only mounts with problems"},
		{Flag: "-v", Kind: "bool", Help: "show mount options"},
		{Flag: "-full", Kind: "int", Arg: "PCT", Min: &one, Max: &hundred, Default: "90", Help: "full threshold"},
		{Flag: "-io", Kind: "int", Arg: "SECONDS", Help: "sample throughput"},
		{Flag: "-t", Kind: "duration", Arg: "DUR", Help: "timeout"}}
	apps := tl("beeMon", "Apps", "1.0.0")
	apps.Install.Kind = manifest.KindDMG
	macOnly := tl("macy", "Apps", "1.0.0")
	macOnly.Platforms = map[string]string{"macos": "full"}
	f := &fake{
		m: &manifest.Manifest{Bundle: "1.0.0", Categories: []string{"Network", "Storage", "Apps"}, Tools: []manifest.Tool{
			tl("lsports", "Network", "1.0.0"), tl("lstcp", "Network", "1.0.0"),
			disk,
			apps, macOnly}},
		tg:  platform.Target{OS: "linux", Arch: "amd64"},
		st:  state.New(),
		cfg: state.DefaultConfig(),
	}
	f.cfg.Splash = false
	return f
}

func (f *fake) Manifest() *manifest.Manifest { return f.m }
func (f *fake) Target() platform.Target      { return f.tg }
func (f *fake) Version() string              { return "1.0.0" }
func (f *fake) Host() string                 { return "mac.local" }
func (f *fake) Now() time.Time               { return time.Date(2026, 12, 10, 20, 47, 0, 0, time.UTC) }
func (f *fake) Uptime() string               { return "up 3d 4h" }
func (f *fake) Config() state.Config         { return f.cfg }
func (f *fake) SysStats() SysStats {
	return SysStats{
		CPUPercent:  38,
		MemPercent:  71,
		NetHistory:  []int{10, 20, 30, 50, 30, 10, 10, 20, 40, 50, 70, 50, 30, 10},
		DiskHistory: []int{10, 10, 20, 10, 10, 10, 30, 10, 10, 10, 10, 20},
		Disks: []DiskStat{
			{Mount: "/", Percent: 45},
			{Mount: "/data", Percent: 91},
		},
	}
}
func (f *fake) Health() []HealthItem {
	return []HealthItem{
		{Tool: "lsdisk", Level: "warn", Summary: "/System/Volumes/Data 91% full"},
	}
}
func (f *fake) History(limit int) ([]state.HistoryEntry, error) {
	return []state.HistoryEntry{
		{Tool: "lsdisk", Version: "1.0.0", Command: "lsdisk -w"},
	}, nil
}
func (f *fake) State() (*state.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *f.st
	cp.Installed = map[string]state.Installed{}
	for k, v := range f.st.Installed {
		cp.Installed[k] = v
	}
	cp.Favourites = append([]string(nil), f.st.Favourites...)
	return &cp, nil
}
func (f *fake) Install(_ context.Context, t *manifest.Tool, progress func(install.Event)) error {
	if f.gate != nil {
		<-f.gate
	}
	progress(install.Event{Step: "download", Done: 50, Total: 100, Msg: "x"})
	if t.Name == f.failOn {
		return &install.StepError{Step: "verify", Err: errors.New("checksum mismatch")}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installs = append(f.installs, t.Name)
	rec := f.st.Installed[t.Name]
	rec.Version, rec.Verified, rec.InstalledAt = t.Version, true, "2026-12-10T19:00:00Z"
	f.st.Installed[t.Name] = rec
	return nil
}
func (f *fake) Remove(t *manifest.Tool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removes = append(f.removes, t.Name)
	delete(f.st.Installed, t.Name)
	return nil
}
func (f *fake) Rollback(*manifest.Tool) error { return nil }
func (f *fake) SetPin(n string, p bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.st.Installed[n]
	r.Pinned = p
	f.st.Installed[n] = r
	return nil
}
func (f *fake) SetFavourite(n string, fav bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fav {
		f.st.Favourites = append(f.st.Favourites, n)
	} else {
		var k []string
		for _, x := range f.st.Favourites {
			if x != n {
				k = append(k, x)
			}
		}
		f.st.Favourites = k
	}
	return nil
}
func (f *fake) SaveTheme(n string) error { f.theme = n; return nil }
func (f *fake) Help(_ context.Context, t *manifest.Tool) (string, error) {
	return t.Name + " - real help\n\nUSAGE\n  " + t.Name + " -a\n", nil
}
func (f *fake) Open(u string) error           { f.opened = append(f.opened, u); return nil }
func (f *fake) CheckRun(*manifest.Tool) error { return f.runErr }
func (f *fake) Copy(text string) error {
	f.copied = append(f.copied, text)
	return f.copyErr
}

func (f *fake) installed(name, ver string) {
	f.st.Installed[name] = state.Installed{Version: ver, Verified: true, InstalledAt: "2026-12-07T20:47:00Z"}
}

// ── driving the model ──────────────────────────────────────────────────

func newModel(f *fake) *Model {
	m := New(f, Options{})
	m.SetSize(80, 24)
	return m
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// press sends keys one at a time and returns the last command.
func press(m *Model, keys ...string) tea.Cmd {
	var c tea.Cmd
	for _, k := range keys {
		_, c = m.Update(key(k))
	}
	return c
}

// settle runs a command and every message it leads to, until the queue is empty.
func settle(t *testing.T, m *Model, c tea.Cmd) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for c != nil {
		if time.Now().After(deadline) {
			t.Fatal("job queue did not finish")
		}
		msg := c()
		if msg == nil {
			return
		}
		_, c = m.Update(msg)
	}
}

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func text(m *Model) string { return ansiRE.ReplaceAllString(m.View(), "") }

// ── tests ──────────────────────────────────────────────────────────────

func TestCatalogHidesWhatThisPlatformCannotRun(t *testing.T) {
	f := newFake()
	cats := Catalog(f.m, f.tg, nil)
	var names []string
	for _, c := range cats {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "Network,Storage,Apps" {
		t.Errorf("cats = %v", names)
	}
	for _, c := range cats {
		for _, tool := range c.Tools {
			if tool.Name == "macy" {
				t.Error("a macOS-only tool is visible on linux")
			}
		}
	}
	mac := Catalog(f.m, platform.Target{OS: "macos", Arch: "arm64"}, []string{"lsdisk", "gone"})
	if mac[0].Name != FavCategory || len(mac[0].Tools) != 1 {
		t.Errorf("favourites first: %+v", mac[0])
	}
}

func TestSearchRanking(t *testing.T) {
	f := newFake()
	rank := func(q string) string {
		var n []string
		for _, h := range Search(f.m, f.tg, q, "") {
			n = append(n, h.Tool.Name)
		}
		return strings.Join(n, ",")
	}
	if got := rank("lsdisk"); got != "lsdisk" {
		t.Errorf("exact: %s", got)
	}
	if got := rank("lsp"); got != "lsports,lstcp" { // prefix first, then lstcp as a subsequence
		t.Errorf("prefix: %s", got)
	}
	if got := rank("ls"); got != "lsdisk,lsports,lstcp" {
		t.Errorf("shared prefix, alphabetical on a tie: %s", got)
	}
	if got := rank("ldk"); got != "lsdisk" {
		t.Errorf("subsequence: %s", got)
	}
	if got := rank("lsdisk summary"); got != "lsdisk" {
		t.Errorf("every word must match: %s", got)
	}
	if got := rank("zzzz"); got != "" {
		t.Errorf("no match: %q", got)
	}
	hs := Search(f.m, f.tg, "things", "")
	if len(hs) == 0 || hs[0].Flag != "-a" {
		t.Errorf("flag match should name the flag: %+v", hs)
	}
	if got := len(Search(f.m, f.tg, "ls", "Network")); got != 2 {
		t.Errorf("category filter: %d", got)
	}
	if rank("macy") != "" {
		t.Error("search found a tool hidden on this platform")
	}
}

func TestHomeNavigationAndDetail(t *testing.T) {
	f := newFake()
	m := newModel(f)
	v := text(m)
	for _, want := range []string{"endoTools 1.0.0", "Network", "Storage", "Apps", "lsports", "20:47"} {
		if !strings.Contains(v, want) {
			t.Errorf("home lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "macy") {
		t.Error("hidden tool is on screen")
	}
	press(m, "enter", "down", "enter") // into Network's tools, down to lstcp, open it
	if m.scr != scrDetail || m.det == nil || m.det.Name != "lstcp" {
		t.Fatalf("scr %v det %v", m.scr, m.det)
	}
	if !strings.Contains(text(m), "Network › lstcp") {
		t.Errorf("detail title:\n%s", text(m))
	}
	press(m, "esc")
	if m.scr != scrHome {
		t.Errorf("Esc from detail went to %v", m.scr)
	}
}

func TestEveryScreenFitsExactlyAt80x24(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.0.0")
	f.st.Favourites = []string{"lsdisk"}
	m := newModel(f)
	check := func(name string) {
		t.Helper()
		lines := strings.Split(m.View(), "\n")
		if len(lines) != 24 {
			t.Errorf("%s: %d lines, want 24", name, len(lines))
		}
		for i, l := range lines {
			if w := lipglossWidth(ansiRE.ReplaceAllString(l, "")); w != 80 {
				t.Errorf("%s: line %d is %d wide: %q", name, i, w, ansiRE.ReplaceAllString(l, ""))
				return
			}
		}
	}
	check("home")
	press(m, "right")
	check("home, right pane")
	press(m, "enter")
	check("detail")
	press(m, "h")
	check("help")
	press(m, "esc", "esc", "esc")
	press(m, "/")
	check("search")
	press(m, "esc")
	press(m, "m")
	check("manage")
	press(m, "esc", "?")
	check("about")
	m.scr = scrSplash
	check("splash")
}

func TestTooSmallShowsAnExplanation(t *testing.T) {
	m := newModel(newFake())
	m.SetSize(60, 15)
	v := text(m)
	if !strings.Contains(v, "needs 80x24") || !strings.Contains(v, "endy list") {
		t.Errorf("small:\n%s", v)
	}
	if c := press(m, "q"); c == nil {
		t.Error("q should still quit on a small terminal")
	}
}

func TestInstallFlowRunsThroughTheBackend(t *testing.T) {
	f := newFake()
	m := newModel(f)
	press(m, "right") // focus tools
	c := press(m, "i")
	if m.scr != scrJobs {
		t.Fatalf("scr = %v, note %q", m.scr, m.note)
	}
	settle(t, m, c)
	if got := strings.Join(f.installs, ","); got != "lsports" {
		t.Errorf("installs = %q", got)
	}
	if !m.jobs.over {
		t.Error("queue should be over")
	}
	if !strings.Contains(text(m), "Finished: 1 done, 0 failed, 0 skipped") || !strings.Contains(text(m), "installed") {
		t.Errorf("jobs screen:\n%s", text(m))
	}
	press(m, "enter")
	if m.scr != scrHome {
		t.Errorf("after Enter: %v", m.scr)
	}
	if s, _ := StatusOf(&f.m.Tools[0], m.st); s != Current {
		t.Error("model state was not reloaded after the install")
	}
}

func TestInstallFailureIsShownAndQueueContinues(t *testing.T) {
	f := newFake()
	f.failOn = "lsports"
	m := newModel(f)
	press(m, "m", "down", "down") // top of list is lsports, then lstcp...
	press(m, "up", "up")
	c := press(m, "a", "i")
	settle(t, m, c)
	d, fl, _ := m.jobs.counts()
	if fl != 1 || d < 1 {
		t.Errorf("done %d failed %d", d, fl)
	}
	if v := text(m); !strings.Contains(v, "verify") || !strings.Contains(v, "checksum mismatch") {
		t.Errorf("failure not shown:\n%s", v)
	}
}

func TestUpgradeAllAsksFirst(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.0.0")
	m := newModel(f)
	if !strings.Contains(text(m), "1 update available") {
		t.Errorf("no banner:\n%s", text(m))
	}
	press(m, "u")
	if m.confirm == nil || !strings.Contains(text(m), "Upgrade 1 tool?") {
		t.Fatalf("no confirmation: %q", m.confirmMsg)
	}
	c := press(m, "y")
	settle(t, m, c)
	if got := strings.Join(f.installs, ","); got != "lsdisk" {
		t.Errorf("installs = %q", got)
	}
}

func TestConfirmCancelDoesNothing(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.0.0")
	m := newModel(f)
	press(m, "u", "n")
	if len(f.installs) != 0 || m.jobs != nil {
		t.Error("a declined confirmation still started work")
	}
}

func TestPinnedToolIsNotUpgradedByUpgradeAll(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.0.0")
	r := f.st.Installed["lsdisk"]
	r.Pinned = true
	f.st.Installed["lsdisk"] = r
	m := newModel(f)
	press(m, "u")
	if m.confirm != nil || !strings.Contains(m.note, "up to date") {
		t.Errorf("note %q", m.note)
	}
}

func TestRemoveNeedsConfirmation(t *testing.T) {
	f := newFake()
	f.installed("lsports", "1.0.0")
	m := newModel(f)
	press(m, "right", "enter", "d")
	if len(f.removes) != 0 {
		t.Fatal("removed before confirming")
	}
	c := press(m, "y")
	settle(t, m, c)
	if got := strings.Join(f.removes, ","); got != "lsports" {
		t.Errorf("removes = %q", got)
	}
}

func TestDetailEnterOpensTheFormFilledFromTheScenario(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.1.0")
	m := newModel(f)
	press(m, "down", "right", "enter")
	if m.det == nil || m.det.Name != "lsdisk" {
		t.Fatalf("det = %v", m.det)
	}
	press(m, "down") // second scenario: -io 5
	if c := press(m, "enter"); c != nil || m.scr != scrForm {
		t.Fatalf("Enter on a scenario should open the form, not run: scr %v cmd %v", m.scr, c)
	}
	if m.Result() != nil {
		t.Fatal("the form ran something before Run was chosen")
	}
	if !strings.Contains(text(m), "lsdisk -io 5") {
		t.Errorf("command preview missing:\n%s", text(m))
	}
	c := press(m, "enter")
	if c == nil {
		t.Fatal("Enter in a valid form should quit with a run request")
	}
	r := m.Result()
	if r == nil || r.Tool != "lsdisk" || strings.Join(r.Args, " ") != "-io 5" {
		t.Errorf("result = %+v", r)
	}
}

func TestRunOnMissingToolInstallsInstead(t *testing.T) {
	f := newFake()
	m := newModel(f)
	press(m, "right", "enter")
	c := press(m, "enter")
	if m.scr != scrJobs || m.Result() != nil {
		t.Errorf("scr %v result %+v", m.scr, m.Result())
	}
	settle(t, m, c)
	if len(f.installs) != 1 {
		t.Errorf("installs = %v", f.installs)
	}
}

func TestRunBlockedByBackendShowsReason(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.1.0")
	f.runErr = errors.New("lsdisk: link points at a file that no longer exists")
	m := newModel(f)
	press(m, "down", "right", "enter", "enter", "enter")
	if m.Result() != nil || !strings.Contains(m.note, "no longer exists") {
		t.Errorf("note %q result %+v", m.note, m.Result())
	}
}

func TestPinFavThemeSaveThroughBackend(t *testing.T) {
	f := newFake()
	f.installed("lsports", "1.0.0")
	m := newModel(f)
	press(m, "right", "enter", "p")
	if !f.st.Installed["lsports"].Pinned {
		t.Error("pin not saved")
	}
	press(m, "f")
	if len(f.st.Favourites) != 1 {
		t.Error("favourite not saved")
	}
	press(m, "esc")
	if m.cats[0].Name != FavCategory {
		t.Errorf("favourites should lead the list: %v", m.cats[0].Name)
	}
	press(m, "t")
	if f.theme != "light" || m.th.Name != "light" {
		t.Errorf("theme saved %q, active %q", f.theme, m.th.Name)
	}
}

func TestMonoThemeIsNotCycled(t *testing.T) {
	f := newFake()
	m := New(f, Options{Mono: true})
	m.SetSize(80, 24)
	press(m, "t")
	if m.th.Name != "mono" || f.theme != "" {
		t.Errorf("mono changed to %q, saved %q", m.th.Name, f.theme)
	}
	if strings.Contains(m.View(), "\x1b[38;") || strings.Contains(m.View(), "\x1b[48;") {
		t.Error("mono output has colour codes")
	}
}

func TestSearchScreen(t *testing.T) {
	m := newModel(newFake())
	press(m, "/", "l", "s", "d")
	if len(m.hits) != 1 || m.hits[0].Tool.Name != "lsdisk" {
		t.Fatalf("hits = %+v", m.hits)
	}
	if !strings.Contains(text(m), "lsdisk") {
		t.Errorf("search view:\n%s", text(m))
	}
	press(m, "backspace", "backspace", "backspace")
	if len(m.hits) != 4 { // lsports, lstcp, lsdisk, beeMon; macy is hidden here
		t.Errorf("empty query lists everything: %d", len(m.hits))
	}
	press(m, "tab")
	if m.catFilter != "Network" || len(m.hits) != 2 {
		t.Errorf("filter %q hits %d", m.catFilter, len(m.hits))
	}
	press(m, "enter")
	if m.scr != scrDetail {
		t.Errorf("Enter should open the detail: %v", m.scr)
	}
	press(m, "esc")
	if m.scr != scrHome {
		t.Errorf("Esc after search→detail should reach home: %v", m.scr)
	}
}

func TestHelpUsesToolOutputWhenInstalledAndManifestWhenNot(t *testing.T) {
	f := newFake()
	f.installed("lsports", "1.0.0")
	m := newModel(f)
	press(m, "right", "enter")
	c := press(m, "h")
	settle(t, m, c)
	if !strings.Contains(text(m), "lsports - real help") {
		t.Errorf("installed help:\n%s", text(m))
	}
	press(m, "esc", "esc", "down", "enter")
	press(m, "h")
	if v := text(m); !strings.Contains(v, "not installed: showing what the manifest knows") || !strings.Contains(v, "include all lstcp things") {
		t.Errorf("manifest help:\n%s", v)
	}
}

func TestSplashSkipsOnKeyAndTimer(t *testing.T) {
	f := newFake()
	f.cfg.Splash = true
	m := New(f, Options{})
	m.SetSize(80, 24)
	if m.scr != scrSplash || !strings.Contains(text(m), "From the minds of IBM Bob & Daneyand") {
		t.Fatalf("splash:\n%s", text(m))
	}
	press(m, "x")
	if m.scr != scrHome {
		t.Error("a key should skip the splash")
	}
	m2 := New(f, Options{})
	m2.SetSize(80, 24)
	m2.Update(splashDoneMsg{})
	if m2.scr != scrHome {
		t.Error("the timer should end the splash")
	}
	if New(f, Options{NoSplash: true}).scr != scrHome {
		t.Error("--no-splash ignored")
	}
}

func TestCtrlCQuitsFromAnywhere(t *testing.T) {
	m := newModel(newFake())
	press(m, "m")
	_, c := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if c == nil {
		t.Error("ctrl+c did nothing")
	}
}

func TestEscDuringJobsStopsAfterCurrent(t *testing.T) {
	f := newFake()
	f.gate = make(chan struct{})
	m := newModel(f)
	press(m, "m")
	c := press(m, "a", "i") // four tools; the first install waits on the gate
	press(m, "esc")         // stop requested while the first is in flight
	close(f.gate)
	settle(t, m, c)
	d, fl, sk := m.jobs.counts()
	if d+fl+sk != 4 {
		t.Errorf("every item needs a result: %d %d %d", d, fl, sk)
	}
	if d > 1 || sk < 3 {
		t.Errorf("only the tool in flight may finish: done %d skipped %d", d, sk)
	}
	if len(f.installs) > 1 {
		t.Errorf("installs after stop: %v", f.installs)
	}
}

// ── theme tests (design 9.2 and 9.3) ───────────────────────────────────

func TestEveryThemeMeetsContrast(t *testing.T) {
	for _, name := range ThemeNames {
		th, _ := ByName(name)
		bgs := []string{string(th.Bg)}
		if th.Bg == "" {
			bgs = []string{"#000000", "#ffffff"}
			if name == "dark" {
				bgs = []string{"#000000", "#1e1e1e"}
			}
			if name == "light" {
				bgs = []string{"#ffffff"}
			}
		}
		for _, bg := range bgs {
			if r := Contrast(string(th.Fg), bg); r < 4.5 {
				t.Errorf("%s: Fg on %s = %.2f", name, bg, r)
			}
		}
		if r := Contrast(string(th.SelectFg), string(th.Select)); r < 4.5 {
			t.Errorf("%s: SelectFg on Select = %.2f", name, r)
		}
	}
}

func TestThemeLookupAndCycling(t *testing.T) {
	if _, ok := ByName("nope"); ok {
		t.Error("unknown theme reported found")
	}
	if th, _ := ByName("nope"); th.Name != "dark" {
		t.Error("unknown theme should fall back to dark")
	}
	seen := map[string]bool{}
	n := "dark"
	for range ThemeNames {
		seen[n] = true
		n = NextTheme(n)
	}
	if len(seen) != len(ThemeNames) || n != "dark" {
		t.Errorf("cycle visited %v and ended on %s", seen, n)
	}
}

func TestLerp(t *testing.T) {
	if Lerp("#000000", "#ffffff", 0.5) != "#808080" || Lerp("#102030", "#102030", 0.3) != "#102030" || Lerp("x", "#ffffff", 1) != "x" {
		t.Error("Lerp")
	}
}

// No colour literal outside theme.go (design section 9.3).
func TestNoColourLiteralsOutsideTheme(t *testing.T) {
	bad := regexp.MustCompile("lipgloss\\.Color\\(|\"#[0-9a-fA-F]{6}\"|\\\\033\\[|\\\\x1b\\[")
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if f == "theme.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		if loc := bad.FindIndex(b); loc != nil {
			t.Errorf("%s has a colour literal near %q", f, string(b[loc[0]:min(loc[1]+10, len(b))]))
		}
	}
}

// Nothing in internal/tui may open files, sockets or processes (design section 5).
func TestTUIImportsNoIO(t *testing.T) {
	banned := []string{`"os"`, `"os/exec"`, `"net/http"`, `"net"`, `"io/ioutil"`}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, imp := range banned {
			if strings.Contains(string(b), "\t"+imp+"\n") {
				t.Errorf("%s imports %s", f, imp)
			}
		}
	}
}

func TestStripMD(t *testing.T) {
	cases := map[string]string{
		"**bold** and `code` and *em*": "bold and code and em",
		"glob *.go and 2 * 3":          "glob *.go and 2 * 3",
		"plain text":                   "plain text",
		"ends with a lone * star":      "ends with a lone * star",
	}
	for in, want := range cases {
		if got := stripMD(in); got != want {
			t.Errorf("stripMD(%q) = %q, want %q", in, got, want)
		}
	}
}

// ── Phase 5: the flag form ─────────────────────────────────────────────

// formModel opens lsdisk's blank form ("Choose the options yourself").
func formModel(t *testing.T, f *fake) *Model {
	t.Helper()
	f.installed("lsdisk", "1.1.0")
	m := newModel(f)
	press(m, "down", "right", "enter") // Storage → lsdisk detail
	press(m, "down", "down", "enter")  // third scenario: the blank form
	if m.scr != scrForm {
		t.Fatalf("scr = %v", m.scr)
	}
	return m
}

func TestFormTypingBuildsTheCommandAndRuns(t *testing.T) {
	m := formModel(t, newFake())
	if !strings.Contains(text(m), "✔ valid") || !strings.Contains(text(m), "Command   lsdisk") {
		t.Fatalf("blank form:\n%s", text(m))
	}
	press(m, " ")            // -w checked (the first row is a bool)
	press(m, "down", "down") // rows are -w -v -full -io -t, so this is -full
	if f := m.focused(); f == nil || f.Key != "-full" {
		t.Fatalf("focus = %+v", f)
	}
	press(m, "7", "0")
	v := text(m)
	if !strings.Contains(v, "lsdisk -w -full 70") {
		t.Errorf("preview:\n%s", v)
	}
	press(m, "enter")
	r := m.Result()
	if r == nil || strings.Join(r.Args, " ") != "-w -full 70" || r.Bin != "lsdisk" {
		t.Errorf("result = %+v", r)
	}
}

func TestFormInvalidValueBlocksRunAndFocusesTheRow(t *testing.T) {
	m := formModel(t, newFake())
	press(m, "down", "down", "2", "0", "0") // -full 200: over the max of 100
	if !strings.Contains(text(m), "✖ -full: must be at most 100") {
		t.Fatalf("error line missing:\n%s", text(m))
	}
	press(m, "up", "up") // move away, then try to run
	if press(m, "enter") != nil || m.Result() != nil {
		t.Fatal("an invalid form ran")
	}
	if f := m.focused(); f == nil || f.Key != "-full" {
		t.Errorf("focus should move to the bad row, got %+v", f)
	}
	if !strings.Contains(m.note, "at most 100") {
		t.Errorf("note = %q", m.note)
	}
	press(m, "backspace", "backspace", "backspace", "5", "0")
	if !strings.Contains(text(m), "✔ valid") {
		t.Errorf("fixed form should be valid:\n%s", text(m))
	}
}

func TestFormBackspaceClearAndEsc(t *testing.T) {
	m := formModel(t, newFake())
	press(m, "down", "down", "9", "9", "backspace")
	if m.fm.vals["-full"] != "9" {
		t.Errorf("vals = %v", m.fm.vals)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if _, ok := m.fm.vals["-full"]; ok {
		t.Error("Ctrl+U did not clear the row")
	}
	press(m, "esc")
	if m.scr != scrDetail || m.fm != nil {
		t.Errorf("Esc left scr %v fm %v", m.scr, m.fm)
	}
}

func TestFormCopyUsesTheBackendAndShowsTheCommand(t *testing.T) {
	f := newFake()
	m := formModel(t, f)
	press(m, " ", "c") // on a bool row: c copies
	if len(f.copied) != 1 || f.copied[0] != "lsdisk -w" {
		t.Errorf("copied = %q", f.copied)
	}
	if !strings.Contains(m.note, "copied: lsdisk -w") {
		t.Errorf("note = %q", m.note)
	}
	f.copyErr = errors.New("no clipboard")
	press(m, "c")
	if !strings.Contains(m.note, "no clipboard") {
		t.Errorf("note = %q", m.note)
	}
}

func TestFormTextRowTypesCAndSpacesNormally(t *testing.T) {
	m := formModel(t, newFake())
	// -t is a duration row; typing "c" must be text, not "copy".
	press(m, "down", "down", "down", "down")
	if f := m.focused(); f.Key != "-t" {
		t.Fatalf("focus = %s", f.Key)
	}
	press(m, "c")
	if m.fm.vals["-t"] != "c" {
		t.Errorf("vals = %v", m.fm.vals)
	}
}

func TestFormScenarioFillsBoolsAndKeepsSudoOutOfArgs(t *testing.T) {
	f := newFake()
	f.m.Tools[2].Examples = append(f.m.Tools[2].Examples, manifest.Example{Title: "as root", Argv: []string{"-w"}, Sudo: true})
	f.installed("lsdisk", "1.1.0")
	m := newModel(f)
	press(m, "down", "right", "enter", "down", "down", "enter") // third: "as root"
	if !strings.Contains(text(m), "sudo lsdisk -w") || !strings.Contains(text(m), "runs with sudo") {
		t.Fatalf("sudo not shown:\n%s", text(m))
	}
	press(m, "enter")
	if m.confirm == nil || !strings.Contains(m.confirmMsg, "sudo lsdisk -w") {
		t.Fatalf("a sudo run must be confirmed with the final command: %q", m.confirmMsg)
	}
	press(m, "y")
	r := m.Result()
	if r == nil || !r.Sudo || strings.Join(r.Args, " ") != "-w" {
		t.Errorf("result = %+v", r)
	}
}

func TestDestructiveToolConfirmsWithTheFinalCommand(t *testing.T) {
	f := newFake()
	f.m.Tools[2].Traits = &manifest.Traits{Destructive: true}
	m := formModel(t, f)
	press(m, " ", "enter")
	if m.confirm == nil || !strings.Contains(m.confirmMsg, "Run lsdisk -w?") {
		t.Fatalf("confirm = %q", m.confirmMsg)
	}
	press(m, "n")
	if m.Result() != nil || m.note != "cancelled" {
		t.Errorf("a declined confirmation ran: note %q", m.note)
	}
}

func TestSecretFieldIsMaskedOnScreenAndInTheCommand(t *testing.T) {
	f := newFake()
	f.m.Tools[2].Flags = append(f.m.Tools[2].Flags, manifest.Flag{Flag: "-p", Kind: "string", Arg: "PASS", Secret: true, Help: "password"})
	m := formModel(t, f)
	press(m, "down", "down", "down", "down", "down") // -p
	if f := m.focused(); f.Key != "-p" {
		t.Fatalf("focus = %s", f.Key)
	}
	press(m, "h", "u", "n", "t", "e", "r", "2")
	v := text(m)
	if strings.Contains(v, "hunter2") {
		t.Fatalf("the secret is on screen:\n%s", v)
	}
	if !strings.Contains(v, "•••••••") || !strings.Contains(v, "-p •••") {
		t.Errorf("mask missing:\n%s", v)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlY}) // "c" would be typed into a text row
	for _, c := range f.copied {
		if strings.Contains(c, "hunter2") {
			t.Errorf("the secret was copied: %q", c)
		}
	}
	if len(f.copied) != 1 || f.copied[0] != "lsdisk -p •••" {
		t.Errorf("copied = %q", f.copied)
	}
	press(m, "enter")
	if r := m.Result(); r == nil || strings.Join(r.Args, " ") != "-p hunter2" {
		t.Errorf("the real value must still reach the tool: %+v", r)
	}
}

func TestSearchHitOnAFlagOpensTheFormWithThatFlagFocused(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.1.0")
	m := newModel(f)
	press(m, "/", "t", "h", "r", "o", "u", "g", "h", "p", "u", "t") // "sample throughput" is -io's help
	if len(m.hits) == 0 || m.hits[0].Flag != "-io" {
		t.Fatalf("hits = %+v", m.hits)
	}
	press(m, "enter")
	if m.scr != scrForm || m.focused().Key != "-io" {
		t.Errorf("scr %v focus %+v", m.scr, m.focused())
	}
	press(m, "esc")
	if m.scr != scrDetail {
		t.Errorf("Esc from the form should land on the detail, got %v", m.scr)
	}
}

func TestSearchHitOnANotInstalledToolOpensTheDetailOnly(t *testing.T) {
	m := newModel(newFake())
	press(m, "/", "t", "h", "r", "o", "u", "g", "h", "p", "u", "t", "enter")
	if m.scr != scrDetail {
		t.Errorf("scr = %v", m.scr)
	}
}

func TestEnumRowCyclesWithArrows(t *testing.T) {
	f := newFake()
	f.m.Tools[2].Flags = append(f.m.Tools[2].Flags, manifest.Flag{Flag: "-sort", Kind: "enum", Choices: []string{"name", "size"}})
	m := formModel(t, f)
	press(m, "down", "down", "down", "down", "down") // -sort
	press(m, "right")
	if m.fm.vals["-sort"] != "name" {
		t.Fatalf("vals = %v", m.fm.vals)
	}
	press(m, "right", "right")
	if _, ok := m.fm.vals["-sort"]; ok {
		t.Errorf("cycling past the last choice should unset it: %v", m.fm.vals)
	}
	press(m, "left")
	if m.fm.vals["-sort"] != "size" {
		t.Errorf("vals = %v", m.fm.vals)
	}
}

func modeFake() *fake {
	f := newFake()
	d := &f.m.Tools[2]
	d.Flags = append(d.Flags, manifest.Flag{Flag: "-e", Kind: "bool"}, manifest.Flag{Flag: "-f", Kind: "path", Arg: "FILE", Help: "a saved log"})
	d.Modes = []manifest.Mode{
		{Name: "live", Title: "Watch live", Flags: []string{"-v"}, Fixed: []string{"-e"}},
		{Name: "file", Title: "Analyse a log", Flags: []string{"-f"}, Required: []string{"-f"}},
	}
	f.installed("lsdisk", "1.1.0")
	return f
}

func TestToolWithModesAsksWhichOneFirst(t *testing.T) {
	f := modeFake()
	m := newModel(f)
	press(m, "down", "right", "enter")
	// examples are -w and -io 5, the blank form is third
	press(m, "down", "down", "enter")
	if m.scr != scrMode || !strings.Contains(text(m), "Analyse a log") {
		t.Fatalf("scr %v:\n%s", m.scr, text(m))
	}
	press(m, "down", "enter")
	if m.scr != scrForm || m.fm.spec.ModeName() != "file" {
		t.Fatalf("scr %v mode %q", m.scr, m.fm.spec.ModeName())
	}
	// -f is required in this mode: running is blocked until it is filled
	if !strings.Contains(text(m), "✖ -f: required") {
		t.Errorf("required row not reported:\n%s", text(m))
	}
	press(m, "enter")
	if m.Result() != nil {
		t.Fatal("ran without the required flag")
	}
	press(m, "/", "t", "m", "p", "/", "x") // not a command: the keys are text for the focused row
	press(m, "enter")
	r := m.Result()
	if r == nil || r.Mode != "file" || strings.Join(r.Args, " ") != "-f /tmp/x" {
		t.Errorf("result = %+v", r)
	}
}

func TestEveryFormScreenFitsAt80x24(t *testing.T) {
	f := modeFake()
	f.m.Tools[2].Flags = append(f.m.Tools[2].Flags, manifest.Flag{Flag: "-p", Kind: "string", Arg: "PASS", Secret: true,
		Help: "a very long help text that must be cut at the edge of the box rather than wrap onto another line and break the layout"})
	m := newModel(f)
	check := func(name string) {
		t.Helper()
		lines := strings.Split(m.View(), "\n")
		if len(lines) != 24 {
			t.Errorf("%s: %d lines", name, len(lines))
		}
		for i, l := range lines {
			if w := lipglossWidth(ansiRE.ReplaceAllString(l, "")); w != 80 {
				t.Errorf("%s: line %d is %d wide: %q", name, i, w, ansiRE.ReplaceAllString(l, ""))
				return
			}
		}
	}
	press(m, "down", "right", "enter")
	check("detail")
	press(m, "down", "down", "enter")
	check("mode picker")
	press(m, "enter")
	check("form, first mode")
	press(m, "down", "down", "down", "x", "y", "z")
	check("form, long text")
	press(m, "esc", "esc", "esc") // back to home
	press(m, "esc")
}

func TestLastRunIsOfferedFirstWhenRemembered(t *testing.T) {
	f := newFake()
	f.installed("lsdisk", "1.1.0")
	f.st.SetLast("lsdisk", "", []string{"-full", "70"})
	m := newModel(f)
	press(m, "down", "right", "enter")
	if !strings.Contains(text(m), "Last time") || !strings.Contains(text(m), "lsdisk -full 70") {
		t.Fatalf("detail:\n%s", text(m))
	}
	press(m, "enter")
	if m.scr != scrForm || m.fm.vals["-full"] != "70" {
		t.Errorf("scr %v vals %v", m.scr, m.fm.vals)
	}
	// with remember_flags off nothing is offered
	f.cfg.RememberFlags = false
	m = newModel(f)
	press(m, "down", "right", "enter")
	if strings.Contains(text(m), "Last time") {
		t.Error("remember_flags=false still offers the last run")
	}
}

func TestAppsOpenWithoutAForm(t *testing.T) {
	f := newFake()
	f.installed("beeMon", "1.0.0")
	m := newModel(f)
	press(m, "down", "down", "right", "enter") // Apps → beeMon
	if m.det == nil || m.det.Name != "beeMon" {
		t.Fatalf("det = %v", m.det)
	}
	press(m, "enter")
	if r := m.Result(); r == nil || r.Tool != "beeMon" || len(r.Args) != 0 {
		t.Errorf("result = %+v", r)
	}
}

func TestNoFormScreenTouchesTheDisk(t *testing.T) {
	// formscreen.go is covered by TestTUIImportsNoIO and TestNoColourLiteralsOutsideTheme;
	// this just makes sure the file exists so the two tests really cover it.
	if _, err := os.Stat("formscreen.go"); err != nil {
		t.Fatal(err)
	}
}
