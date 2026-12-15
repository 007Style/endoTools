package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
	"github.com/007Style/endoTools/internal/update"
)

// MinW and MinH are the smallest terminal the full menu draws in. Below that
// the plain menu is used (design section 8.11).
const (
	MinW = 80
	MinH = 24
)

type screen int

const (
	scrSplash screen = iota
	scrHome
	scrDetail
	scrSearch
	scrJobs
	scrHelp
	scrAbout
	scrManage
	scrMode
	scrForm
)

// Options are set by main from flags.
type Options struct {
	NoSplash bool
	Theme    string // overrides config.toml for this run
	Mono     bool   // no colour at all
}

// Model is the Bubble Tea model. It holds no file handles: everything outside
// itself goes through the Backend.
type Model struct {
	b   Backend
	th  Theme
	opt Options
	w   int
	h   int

	scr  screen
	back []screen

	m   *manifest.Manifest
	tg  platform.Target
	st  *state.State
	cfg state.Config
	err error

	cats  []Cat
	catI  int
	toolI int
	right bool

	det   *manifest.Tool
	scenI int
	modeI int
	fm    *formState

	q         string
	hits      []Hit
	hitI      int
	catFilter string

	jobs *jobRun

	helpTitle string
	helpLines []string
	helpTop   int

	mgI int
	sel map[string]bool

	note       string
	confirm    func() tea.Cmd
	confirmMsg string
	result     *Run
	tickN      int64
}

// New builds the model. Its size is 0x0 until the first WindowSizeMsg.
func New(b Backend, opt Options) *Model {
	m := &Model{b: b, opt: opt, m: b.Manifest(), tg: b.Target(), cfg: b.Config(), sel: map[string]bool{}}
	name := m.cfg.Theme
	if opt.Theme != "" {
		name = opt.Theme
	}
	m.th, _ = ByName(name)
	if opt.Mono {
		m.th = Mono
	}
	m.scr = scrHome
	if m.cfg.Splash && !opt.NoSplash {
		m.scr = scrSplash
	}
	m.reload()
	return m
}

// Result is what to run after the menu quits, or nil.
func (m *Model) Result() *Run { return m.result }

// SetSize is for tests and for callers that know the size up front.
func (m *Model) SetSize(w, h int) { m.w, m.h = w, h }

// reload re-reads state and rebuilds the category list, keeping the cursor on
// the same category by name.
func (m *Model) reload() {
	st, err := m.b.State()
	if err != nil {
		m.err = err
		return
	}
	m.err = nil
	m.st = st
	keep := ""
	if m.catI < len(m.cats) {
		keep = m.cats[m.catI].Name
	}
	m.cats = Catalog(m.m, m.tg, st.Favourites)
	m.catI = 0
	for i, c := range m.cats {
		if c.Name == keep {
			m.catI = i
		}
	}
	if m.catI < len(m.cats) {
		m.toolI = clamp(m.toolI, 0, len(m.cats[m.catI].Tools)-1)
	}
	m.cfg = m.b.Config()
}

// ── messages ───────────────────────────────────────────────────────────

type splashDoneMsg struct{}
type helpMsg struct {
	title string
	text  string
	err   error
}

// Init starts the splash timer.
func (m *Model) Init() tea.Cmd {
	if m.scr == scrSplash {
		return tea.Tick(800*time.Millisecond, func(time.Time) tea.Msg { return splashDoneMsg{} })
	}
	return m.tickCmd()
}

func (m *Model) tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg{Now: t, Tick: m.tickN + 1}
	})
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case splashDoneMsg:
		if m.scr == scrSplash {
			m.scr = scrHome
			return m, m.tickCmd()
		}
		return m, nil
	case TickMsg:
		m.tickN = msg.Tick
		if m.scr == scrHome {
			return m, m.tickCmd()
		}
		return m, nil
	case evMsg:
		return m, m.onEvent(msg)
	case jobDoneMsg:
		return m, m.onJobDone(msg)
	case helpMsg:
		m.onHelp(msg)
		return m, nil
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m *Model) onKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.scr == scrSplash {
		m.scr = scrHome
		return m, m.tickCmd()
	}
	if m.confirm != nil {
		fn := m.confirm
		m.confirm, m.confirmMsg = nil, ""
		if key == "y" || key == "Y" {
			return m, fn()
		}
		m.note = "cancelled"
		return m, nil
	}
	m.note = ""
	if m.tooSmall() {
		if key == "q" {
			return m, tea.Quit
		}
		return m, nil
	}
	switch m.scr {
	case scrHome:
		return m.homeKey(k)
	case scrDetail:
		return m.detailKey(k)
	case scrSearch:
		return m.searchKey(k)
	case scrJobs:
		return m.jobsKey(k)
	case scrHelp:
		return m.helpKey(k)
	case scrAbout:
		if key == "esc" || key == "q" || key == "enter" {
			m.pop()
		}
		return m, nil
	case scrManage:
		return m.manageKey(k)
	case scrMode:
		return m.modeKey(k)
	case scrForm:
		return m.formKey(k)
	}
	return m, nil
}

func (m *Model) tooSmall() bool { return m.w < MinW || m.h < MinH }

func (m *Model) push(s screen) {
	m.back = append(m.back, m.scr)
	m.scr = s
}

func (m *Model) pop() {
	if n := len(m.back); n > 0 {
		m.scr = m.back[n-1]
		m.back = m.back[:n-1]
		return
	}
	m.scr = scrHome
}

func (m *Model) ask(prompt string, fn func() tea.Cmd) {
	m.confirmMsg, m.confirm = prompt+" (y/n)", fn
}

// startRun hands a run request back to main and quits the menu. main records
// it as the tool's last run, without secrets, and starts the process.
func (m *Model) startRun(t *manifest.Tool, r Run) tea.Cmd {
	if err := m.b.CheckRun(t); err != nil {
		m.note = err.Error()
		return nil
	}
	m.result = &r
	return tea.Quit
}

// ── shared helpers ─────────────────────────────────────────────────────

// pending is the list of upgrades the manifest offers for installed, unpinned tools.
func (m *Model) pending() []update.Pending {
	if m.st == nil {
		return nil
	}
	var out []update.Pending
	for _, p := range update.Check(m.m, m.st) {
		if t := m.m.Find(p.Tool); t != nil && t.Supports(m.tg) {
			out = append(out, p)
		}
	}
	return out
}

func (m *Model) status(t *manifest.Tool) (Status, state.Installed) { return StatusOf(t, m.st) }

func (m *Model) isApp(t *manifest.Tool) bool {
	return t.Install.Kind == manifest.KindDMG || t.Install.Kind == manifest.KindApp
}

func osName(o string) string {
	switch o {
	case "macos":
		return "macOS"
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	}
	return o
}

func platformLine(t *manifest.Tool) string {
	var parts []string
	for _, o := range manifest.OSes {
		lv := t.Platforms[o]
		if lv == "" {
			lv = manifest.None
		}
		parts = append(parts, osName(o)+" "+lv)
	}
	return strings.Join(parts, " · ")
}

func ago(then string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, then)
	if err != nil {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + "m ago"
	case d < 48*time.Hour:
		return itoa(int(d.Hours())) + "h ago"
	}
	return itoa(int(d.Hours()/24)) + "d ago"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// ── help ───────────────────────────────────────────────────────────────

func (m *Model) openHelp(t *manifest.Tool) tea.Cmd {
	s, _ := m.status(t)
	if s == NotInstalled || m.isApp(t) {
		m.showHelp(t.Name+" (manifest)", fallbackHelp(t, "not installed: showing what the manifest knows"))
		return nil
	}
	b := m.b
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		txt, err := b.Help(ctx, t)
		return helpMsg{title: t.Name + " -h", text: txt, err: err}
	}
}

func (m *Model) onHelp(h helpMsg) {
	if h.err != nil || strings.TrimSpace(h.text) == "" {
		why := "the tool printed no help"
		if h.err != nil {
			why = h.err.Error()
		}
		if t := m.det; t != nil {
			m.showHelp(h.title, fallbackHelp(t, "could not run -h ("+why+"): showing the manifest"))
			return
		}
	}
	m.showHelp(h.title, strings.Split(strings.TrimRight(h.text, "\n"), "\n"))
}

func (m *Model) showHelp(title string, lines []string) {
	m.helpTitle, m.helpLines, m.helpTop = title, lines, 0
	if m.scr != scrHelp {
		m.push(scrHelp)
	}
}

func fallbackHelp(t *manifest.Tool, why string) []string {
	out := []string{"(" + why + ")", "", t.Title, t.Summary, "", "USAGE"}
	for _, l := range strings.Split(t.Usage, "\n") {
		out = append(out, "  "+l)
	}
	first := true
	for _, f := range t.Flags {
		if f.Hidden {
			continue
		}
		if first {
			out = append(out, "", "OPTIONS")
			first = false
		}
		name := f.Flag
		if f.Arg != "" {
			name += " " + f.Arg
		}
		out = append(out, "  "+padRight(name, 22)+f.Help)
	}
	if t.Notes != "" {
		out = append(out, "", "NOTES")
		for _, l := range strings.Split(t.Notes, "\n") {
			out = append(out, "  "+l)
		}
	}
	return out
}

func padRight(s string, n int) string {
	for len(s) < n {
		s += " "
	}
	return s
}

func (m *Model) helpKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	page := m.bodyH() - 1
	switch k.String() {
	case "esc", "q", "backspace":
		m.pop()
	case "up", "k":
		m.helpTop = clamp(m.helpTop-1, 0, m.helpMax())
	case "down", "j":
		m.helpTop = clamp(m.helpTop+1, 0, m.helpMax())
	case "pgup":
		m.helpTop = clamp(m.helpTop-page, 0, m.helpMax())
	case "pgdown", " ":
		m.helpTop = clamp(m.helpTop+page, 0, m.helpMax())
	case "home", "g":
		m.helpTop = 0
	case "end", "G":
		m.helpTop = m.helpMax()
	}
	return m, nil
}

func (m *Model) helpMax() int { return len(m.helpLines) - m.bodyH() }

// ── actions shared by several screens ──────────────────────────────────

func (m *Model) toggleFav(t *manifest.Tool) {
	fav := false
	for _, n := range m.st.Favourites {
		if n == t.Name {
			fav = true
		}
	}
	if err := m.b.SetFavourite(t.Name, !fav); err != nil {
		m.note = err.Error()
		return
	}
	m.reload()
	if fav {
		m.note = t.Name + " removed from favourites"
	} else {
		m.note = t.Name + " added to favourites"
	}
}

func (m *Model) togglePin(t *manifest.Tool) {
	s, rec := m.status(t)
	if s == NotInstalled {
		m.note = t.Name + " is not installed"
		return
	}
	if err := m.b.SetPin(t.Name, !rec.Pinned); err != nil {
		m.note = err.Error()
		return
	}
	m.reload()
	if rec.Pinned {
		m.note = t.Name + " unpinned"
	} else {
		m.note = t.Name + " pinned at " + rec.Version
	}
}

func (m *Model) openRepo(t *manifest.Tool) {
	if err := m.b.Open("https://github.com/" + t.Repo); err != nil {
		m.note = err.Error()
	}
}

func (m *Model) openRelease(t *manifest.Tool) {
	if err := m.b.Open("https://github.com/" + t.Repo + "/releases/tag/" + t.Tag()); err != nil {
		m.note = err.Error()
	}
}

// installJob is the job for installing or upgrading t, or "" with a note.
func (m *Model) installJobFor(t *manifest.Tool) (jobItem, bool) {
	s, rec := m.status(t)
	switch s {
	case Current:
		m.note = t.Name + " " + rec.Version + " is already the latest"
		return jobItem{}, false
	case UpdateAvail:
		if rec.Pinned {
			m.note = t.Name + " is pinned at " + rec.Version + " (p to unpin)"
			return jobItem{}, false
		}
		return jobItem{tool: t, action: "upgrade"}, true
	}
	return jobItem{tool: t, action: "install"}, true
}

func isSkip(err error) bool {
	return errors.Is(err, install.ErrAlreadyInstalled) || errors.Is(err, install.ErrUnsupported)
}
