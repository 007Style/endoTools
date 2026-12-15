package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/007Style/endoTools/internal/manifest"
)

// curTool is the tool under the cursor on the home screen, or nil.
func (m *Model) curTool() *manifest.Tool {
	if m.catI >= len(m.cats) {
		return nil
	}
	ts := m.cats[m.catI].Tools
	if m.toolI >= len(ts) {
		return nil
	}
	return ts[m.toolI]
}

func (m *Model) cycleTheme() {
	if m.th.Name == "mono" {
		m.note = "colour is off (NO_COLOR, --plain or no TTY)"
		return
	}
	next := NextTheme(m.th.Name)
	m.th, _ = ByName(next)
	if err := m.b.SaveTheme(next); err != nil {
		m.note = "theme " + next + " (not saved: " + err.Error() + ")"
		return
	}
	m.note = "theme: " + next
}

func (m *Model) openDetail(t *manifest.Tool) {
	m.det, m.scenI = t, 0
	m.push(scrDetail)
}

func (m *Model) openSearch() {
	m.q, m.catFilter, m.hitI = "", "", 0
	m.hits = Search(m.m, m.tg, "", "")
	m.push(scrSearch)
}

func (m *Model) openManage() {
	m.mgI = 0
	m.push(scrManage)
}

// ── home ───────────────────────────────────────────────────────────────

func (m *Model) homeKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(m.cats)
	if n == 0 {
		if k.String() == "q" || k.String() == "esc" {
			return m, tea.Quit
		}
		return m, nil
	}
	tools := m.cats[m.catI].Tools
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "esc":
		if m.right {
			m.right = false
			return m, nil
		}
		return m, tea.Quit
	case "up", "k":
		if m.right {
			m.toolI = clamp(m.toolI-1, 0, len(tools)-1)
		} else {
			m.catI, m.toolI = clamp(m.catI-1, 0, n-1), 0
		}
	case "down", "j":
		if m.right {
			m.toolI = clamp(m.toolI+1, 0, len(tools)-1)
		} else {
			m.catI, m.toolI = clamp(m.catI+1, 0, n-1), 0
		}
	case "home", "g":
		if m.right {
			m.toolI = 0
		} else {
			m.catI, m.toolI = 0, 0
		}
	case "end", "G":
		if m.right {
			m.toolI = len(tools) - 1
		} else {
			m.catI, m.toolI = n-1, 0
		}
	case "right", "l", "tab":
		m.right = true
	case "left", "h", "shift+tab":
		m.right = false
	case "enter":
		if !m.right {
			m.right = true
			return m, nil
		}
		if t := m.curTool(); t != nil {
			m.openDetail(t)
		}
	case "/":
		m.openSearch()
	case "m":
		m.openManage()
	case "t":
		m.cycleTheme()
	case "?":
		m.push(scrAbout)
	case "f":
		if t := m.curTool(); t != nil {
			m.toggleFav(t)
		}
	case "i":
		if t := m.curTool(); t != nil {
			if it, ok := m.installJobFor(t); ok {
				return m, m.startJobs([]jobItem{it})
			}
		}
	case "u":
		return m, m.upgradeAll()
	}
	return m, nil
}

// upgradeAll asks, then upgrades every pending tool.
func (m *Model) upgradeAll() tea.Cmd {
	var items []jobItem
	for _, p := range m.pending() {
		if t := m.m.Find(p.Tool); t != nil {
			items = append(items, jobItem{tool: t, action: "upgrade"})
		}
	}
	if len(items) == 0 {
		m.note = "everything is up to date"
		return nil
	}
	m.ask("Upgrade "+itoa(len(items))+" tool"+plural(len(items))+"?", func() tea.Cmd { return m.startJobs(items) })
	return nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ── detail ─────────────────────────────────────────────────────────────

func (m *Model) detailKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	t := m.det
	if t == nil {
		m.pop()
		return m, nil
	}
	switch k.String() {
	case "esc", "q", "backspace", "left":
		m.pop()
	case "up", "k":
		m.scenI = clamp(m.scenI-1, 0, len(t.Examples)-1)
	case "down", "j":
		m.scenI = clamp(m.scenI+1, 0, len(t.Examples)-1)
	case "enter":
		return m, m.detailEnter(t)
	case "i", "u":
		if it, ok := m.installJobFor(t); ok {
			return m, m.startJobs([]jobItem{it})
		}
	case "d":
		if s, _ := m.status(t); s == NotInstalled {
			m.note = t.Name + " is not installed"
			return m, nil
		}
		m.ask("Remove "+t.Name+"?", func() tea.Cmd { return m.startJobs([]jobItem{{tool: t, action: "remove"}}) })
	case "b":
		s, _ := m.status(t)
		if s == NotInstalled {
			m.note = t.Name + " is not installed"
			return m, nil
		}
		m.ask("Roll "+t.Name+" back to the previous version?", func() tea.Cmd {
			return m.startJobs([]jobItem{{tool: t, action: "rollback"}})
		})
	case "p":
		m.togglePin(t)
	case "f":
		m.toggleFav(t)
	case "h", "?":
		return m, m.openHelp(t)
	case "o":
		m.openRepo(t)
	case "r":
		m.openRelease(t)
	case "/":
		m.openSearch()
	case "t":
		m.cycleTheme()
	}
	return m, nil
}

// detailEnter installs a missing tool, otherwise runs the chosen scenario.
// Phase 5 replaces the run branch with the flag form.
func (m *Model) detailEnter(t *manifest.Tool) tea.Cmd {
	s, _ := m.status(t)
	if s == NotInstalled {
		if it, ok := m.installJobFor(t); ok {
			return m.startJobs([]jobItem{it})
		}
		return nil
	}
	var args []string
	sudo := t.Traits != nil && t.Traits.NeedsSudo
	if len(t.Examples) > 0 {
		ex := t.Examples[clamp(m.scenI, 0, len(t.Examples)-1)]
		args, sudo = ex.Argv, sudo || ex.Sudo
	}
	cmd := strings.TrimSpace(t.Name + " " + strings.Join(args, " "))
	if sudo {
		cmd = "sudo " + cmd
	}
	if (t.Traits != nil && t.Traits.Destructive) || sudo {
		m.ask("Run "+cmd+"?", func() tea.Cmd { return m.runTool(t, args, sudo) })
		return nil
	}
	return m.runTool(t, args, sudo)
}

// ── search ─────────────────────────────────────────────────────────────

func (m *Model) searchKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.Type {
	case tea.KeyEsc:
		m.pop()
		return m, nil
	case tea.KeyEnter:
		if m.hitI < len(m.hits) {
			m.det, m.scenI = m.hits[m.hitI].Tool, 0
			m.scr = scrDetail // replaces search, so Esc goes back to where search was opened
		}
		return m, nil
	case tea.KeyUp:
		m.hitI = clamp(m.hitI-1, 0, len(m.hits)-1)
		return m, nil
	case tea.KeyDown:
		m.hitI = clamp(m.hitI+1, 0, len(m.hits)-1)
		return m, nil
	case tea.KeyTab:
		m.cycleCatFilter()
	case tea.KeyBackspace:
		if r := []rune(m.q); len(r) > 0 {
			m.q = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		m.q += string(k.Runes)
		if k.Type == tea.KeySpace {
			m.q += " "
		}
	default:
		return m, nil
	}
	m.hits = Search(m.m, m.tg, m.q, m.catFilter)
	m.hitI = clamp(m.hitI, 0, len(m.hits)-1)
	return m, nil
}

// cycleCatFilter steps through "all", then each visible category.
func (m *Model) cycleCatFilter() {
	names := []string{""}
	for _, c := range m.cats {
		if c.Name != FavCategory {
			names = append(names, c.Name)
		}
	}
	for i, n := range names {
		if n == m.catFilter {
			m.catFilter = names[(i+1)%len(names)]
			return
		}
	}
	m.catFilter = ""
}

// ── manage ─────────────────────────────────────────────────────────────

// mgTools is every tool visible on this platform, in category order.
func (m *Model) mgTools() []*manifest.Tool {
	var out []*manifest.Tool
	for _, c := range m.cats {
		if c.Name == FavCategory {
			continue
		}
		out = append(out, c.Tools...)
	}
	return out
}

func (m *Model) manageKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	ts := m.mgTools()
	allRow := len(ts)
	switch k.String() {
	case "esc", "q":
		m.pop()
	case "up", "k":
		m.mgI = clamp(m.mgI-1, 0, allRow)
	case "down", "j":
		m.mgI = clamp(m.mgI+1, 0, allRow)
	case " ":
		if m.mgI < allRow {
			n := ts[m.mgI].Name
			if m.sel[n] {
				delete(m.sel, n)
			} else {
				m.sel[n] = true
			}
		}
	case "a":
		if len(m.sel) == len(ts) {
			m.sel = map[string]bool{}
		} else {
			for _, t := range ts {
				m.sel[t.Name] = true
			}
		}
	case "enter":
		if m.mgI == allRow {
			return m, m.installAll(ts)
		}
		m.openDetail(ts[m.mgI])
	case "i":
		return m, m.mgAction(ts, "install")
	case "u":
		return m, m.mgAction(ts, "upgrade")
	case "r":
		return m, m.mgAction(ts, "rollback")
	case "d":
		return m, m.mgAction(ts, "remove")
	case "p":
		for _, t := range m.mgTargets(ts) {
			m.togglePin(t)
		}
	}
	return m, nil
}

// mgTargets is the selected tools, or the one under the cursor.
func (m *Model) mgTargets(ts []*manifest.Tool) []*manifest.Tool {
	var out []*manifest.Tool
	for _, t := range ts {
		if m.sel[t.Name] {
			out = append(out, t)
		}
	}
	if len(out) == 0 && m.mgI < len(ts) {
		out = append(out, ts[m.mgI])
	}
	return out
}

func (m *Model) mgAction(ts []*manifest.Tool, action string) tea.Cmd {
	var items []jobItem
	for _, t := range m.mgTargets(ts) {
		s, rec := m.status(t)
		switch action {
		case "install":
			if s == NotInstalled {
				items = append(items, jobItem{tool: t, action: "install"})
			}
		case "upgrade":
			if s == UpdateAvail && !rec.Pinned {
				items = append(items, jobItem{tool: t, action: "upgrade"})
			}
		case "remove", "rollback":
			if s != NotInstalled {
				items = append(items, jobItem{tool: t, action: action})
			}
		}
	}
	if len(items) == 0 {
		m.note = "nothing to " + action + " in that selection"
		return nil
	}
	if action == "remove" || action == "rollback" {
		m.ask(strings.ToUpper(action[:1])+action[1:]+" "+itoa(len(items))+" tool"+plural(len(items))+"?",
			func() tea.Cmd { m.sel = map[string]bool{}; return m.startJobs(items) })
		return nil
	}
	m.sel = map[string]bool{}
	return m.startJobs(items)
}

func (m *Model) installAll(ts []*manifest.Tool) tea.Cmd {
	var items []jobItem
	for _, t := range ts {
		if s, _ := m.status(t); s == NotInstalled {
			items = append(items, jobItem{tool: t, action: "install"})
		}
	}
	if len(items) == 0 {
		m.note = "every tool for this machine is already installed"
		return nil
	}
	m.ask("Install "+itoa(len(items))+" tools?", func() tea.Cmd { return m.startJobs(items) })
	return nil
}
