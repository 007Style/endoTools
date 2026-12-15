package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/007Style/endoTools/internal/manifest"
)

// bodyH is the number of rows between the title bar and the footer.
func (m *Model) bodyH() int { return m.h - 4 }

// View draws the current screen at the current size.
func (m *Model) View() string {
	if m.w == 0 || m.h == 0 {
		return ""
	}
	if m.tooSmall() {
		return m.viewTooSmall()
	}
	var lines []string
	switch m.scr {
	case scrSplash:
		lines = m.viewSplash()
	case scrHome:
		lines = m.frame("endoTools "+m.b.Version(), m.clockLine(), m.homeBody(), m.homeKeys())
	case scrDetail:
		lines = m.frame(m.detailTitle(), "", m.detailBody(), m.detailKeys())
	case scrSearch:
		lines = m.frame("Search", "", m.searchBody(), "Enter open   Tab category filter   Esc back")
	case scrJobs:
		lines = m.frame(m.jobsTitle(), "", m.jobsBody(), m.jobsKeys())
	case scrHelp:
		lines = m.frame(m.helpTitle, m.helpPos(), m.helpBody(), "↑↓ PgUp PgDn scroll   g/G top/bottom   Esc back")
	case scrAbout:
		lines = m.frame("About", "", m.aboutBody(), "Esc back")
	case scrMode:
		lines = m.frame(m.modeTitle(), "", m.modeBody(), "↑↓ move  Enter choose  Esc back")
	case scrForm:
		lines = m.frame(m.formTitle(), "", m.formBody(), m.formKeys())
	case scrManage:
		lines = m.frame("Manage", m.manageCount(), m.manageBody(), "Space select  i install  u upgrade  p pin  r rollback  d remove  a all  Esc back")
	}
	return m.page(lines)
}

// page fills the whole terminal: pads each line to the width and adds blank
// lines to the height, so a themed background reaches every cell.
func (m *Model) page(lines []string) string {
	for len(lines) < m.h {
		lines = append(lines, m.th.blank(m.w))
	}
	if len(lines) > m.h {
		lines = lines[:m.h]
	}
	for i, l := range lines {
		lines[i] = m.th.fit(l, m.w)
	}
	return strings.Join(lines, "\n")
}

// frame is title bar, body, a status line, and a key legend.
func (m *Model) frame(title, right string, body []string, keys string) []string {
	th := m.th
	var out []string
	out = append(out, th.topBar(title, right, m.w))
	n := m.bodyH()
	for i := 0; i < n; i++ {
		if i < len(body) {
			out = append(out, body[i])
		} else {
			out = append(out, th.row("", m.w))
		}
	}
	out = append(out, th.rule(m.w, -1, 0))
	foot := keys
	switch {
	case m.confirmMsg != "":
		foot = th.txt(RoleWarn, m.confirmMsg)
	case m.note != "":
		foot = th.txt(RoleAccent, m.note)
	default:
		foot = th.txt(RoleDim, keys)
	}
	out = append(out, th.row(th.blank(2)+foot, m.w))
	out = append(out, th.bottomBar(m.w))
	return out
}

func (m *Model) viewTooSmall() string {
	th := m.th
	msg := fmt.Sprintf("endoTools needs %dx%d; this terminal is %dx%d. Enlarge it, or run: endy list   endy run TOOL   endy --plain", MinW, MinH, m.w, m.h)
	var lines []string
	for _, l := range wrap(msg, m.w) {
		lines = append(lines, th.fit(th.txt(RoleBody, l), m.w))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) clockLine() string {
	up := m.b.Uptime()
	if up != "" {
		return m.b.Now().Format("15:04") + "  " + m.b.Host() + "  " + up
	}
	return m.b.Now().Format("15:04") + "  " + m.b.Host()
}

// ── splash ─────────────────────────────────────────────────────────────

var logo = []string{
	"█▀▀ █▄ █ █▀▄ █▄█",
	"██▄ █ ▀█ █▄▀  █ ",
}

func (m *Model) viewSplash() []string {
	th := m.th
	up := len(m.pending())
	counts := fmt.Sprintf("%d tools", m.countVisible())
	if up > 0 {
		counts += fmt.Sprintf(" · %d update%s", up, plural(up))
	}
	inner := m.w - 2
	var rows []string
	top := (m.h - 2 - 9) / 2
	for i := 0; i < top; i++ {
		rows = append(rows, "")
	}
	pad := th.blank(18)
	rows = append(rows, pad+th.Gradient(logo[0]))
	rows = append(rows, pad+th.Gradient(logo[1])+th.blank(6)+th.txt(RoleBody, "endoTools "+m.b.Version()))
	rows = append(rows, pad+th.blank(22)+th.txt(RoleDim, counts))
	rows = append(rows, "")
	rows = append(rows, pad+th.txt(RoleBody, "the SMIT of the Daneyand toolbox"))
	for len(rows) < m.h-3 {
		rows = append(rows, "")
	}
	rows = append(rows, pad+th.txt(RoleDim, manifest.Tagline))
	out := []string{th.border("┌" + strings.Repeat("─", inner) + "┐")}
	for _, r := range rows {
		out = append(out, th.row(r, m.w))
	}
	out = append(out, th.bottomBar(m.w))
	return out
}

func (m *Model) countVisible() int {
	n := 0
	for _, c := range m.cats {
		if c.Name != FavCategory {
			n += len(c.Tools)
		}
	}
	return n
}

// ── home ───────────────────────────────────────────────────────────────

const leftW = 25

func (m *Model) homeKeys() string {
	return "↑↓ move  Enter open  / search  f fav  i install  u upgrade  m manage  t theme  ? about  q quit"
}

func (m *Model) homeBody() []string {
	th := m.th
	n := m.bodyH()
	var out []string
	rightW := m.w - leftW - 3

	banner := 0
	if up := m.pending(); len(up) > 0 {
		out = append(out, th.row(th.blank(2)+th.txt(RoleWarn, fmt.Sprintf("⬆ %d update%s available — press u to upgrade", len(up), plural(len(up)))), m.w))
		banner = 1
	}
	if m.err != nil {
		out = append(out, th.row(th.blank(2)+th.txt(RoleBad, "✖ "+m.err.Error()), m.w))
		banner++
	}
	if banner > 0 {
		out = append(out, th.rule(m.w, leftW+1, '┬'))
		banner++
	}
	bottomStrip := m.bottomWidgets(n - banner)
	paneH := n - banner - len(bottomStrip)
	if paneH < 1 {
		return out
	}
	left := m.leftPane(paneH)
	right := m.rightPane(rightW-2, paneH)
	for i := 0; i < paneH; i++ {
		out = append(out, th.split2(left[i], right[i], leftW, m.w))
	}
	out = append(out, bottomStrip...)
	return out
}

func (m *Model) bottomWidgets(availH int) []string {
	if availH < 12 {
		return nil
	}
	th := m.th
	var out []string
	out = append(out, th.rule(m.w, leftW+1, '┴'))
	hl := renderHealthLine(m.b.Health(), m.w-4, th)
	if hl != "" {
		out = append(out, th.row(th.blank(2)+hl, m.w))
	}
	if availH >= 15 {
		tip := renderTipLine(m.m, m.tg, m.tickN, m.w-4, th)
		if tip != "" {
			out = append(out, th.row(th.blank(2)+tip, m.w))
		}
	}
	return out
}

func (m *Model) leftPane(h int) []string {
	th := m.th
	out := make([]string, h)
	lo, hi := window(m.catI, h, len(m.cats))
	for i := range out {
		out[i] = ""
	}
	for i := lo; i < hi; i++ {
		c := m.cats[i]
		label := fmt.Sprintf("%-14s", c.Name)
		cnt := fmt.Sprintf("(%d)", len(c.Tools))
		line := th.blank(1) + label + th.blank(leftW-3-lipgloss.Width(label)-lipgloss.Width(cnt)-1) + cnt + th.blank(1)
		switch {
		case i == m.catI && !m.right:
			out[i-lo] = th.txt(RoleSelect, "▸"+strings.TrimPrefix(line, th.blank(1)))
		case i == m.catI:
			out[i-lo] = th.txt(RoleAccent, "▸") + th.txt(RoleAccent, strings.TrimPrefix(line, th.blank(1)))
		default:
			out[i-lo] = th.txt(RoleBody, " "+strings.TrimPrefix(line, th.blank(1)))
		}
	}
	return out
}

func (m *Model) rightPane(w, h int) []string {
	th := m.th
	out := make([]string, h)
	if len(m.cats) == 0 {
		out[0] = th.blank(2) + th.txt(RoleDim, "No tools are available for "+m.tg.String()+".")
		return out
	}
	c := m.cats[m.catI]
	if !m.right {
		// Preview: the cursor's tool as a card, as in design 8.1.
		t := c.Tools[clamp(m.toolI, 0, len(c.Tools)-1)]
		return m.card(t, w, h)
	}
	lo, hi := window(m.toolI, h, len(c.Tools))
	for i := lo; i < hi; i++ {
		t := c.Tools[i]
		s, rec := m.status(t)
		glyph := s.Glyph()
		if rec.Pinned {
			glyph = "▪"
		}
		gs := RoleDim
		switch s {
		case Current:
			gs = RoleGood
		case UpdateAvail:
			gs = RoleWarn
		}
		ver := t.Version
		name := fmt.Sprintf("%-11s", t.Name)
		right := th.txt(gs, glyph) + th.txt(RoleDim, " "+ver)
		sum := th.fit(t.Summary, w-2-11-1-lipgloss.Width(right)-2)
		line := th.blank(1) + name + th.blank(1) + sum + th.blank(1) + right
		if i == m.toolI {
			out[i-lo] = th.txt(RoleSelect, "▸") + th.fit(plain(line), w-1)
		} else {
			out[i-lo] = th.blank(1) + th.fit(line, w-1)
		}
	}
	return out
}

// plain strips colour from text that will be redrawn in a selection style.
func plain(s string) string {
	var b strings.Builder
	esc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			esc = true
		case esc && r == 'm':
			esc = false
		case !esc:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// card is the summary shown beside a category.
func (m *Model) card(t *manifest.Tool, w, h int) []string {
	th := m.th
	var out []string
	add := func(s string) { out = append(out, th.blank(2)+s) }
	add(th.txt(RoleAccent, t.Name) + th.blank(2) + t.Emoji + th.blank(1) + th.txt(RoleBody, t.Title))
	add("")
	for _, l := range wrap(stripMD(firstNonEmpty(t.Description, t.Summary)), w-4) {
		add(th.txt(RoleBody, l))
	}
	add("")
	s, rec := m.status(t)
	st := s.Label()
	if s != NotInstalled {
		st += " " + rec.Version
	}
	badges := ""
	if t.Traits != nil && t.Traits.ReadOnly {
		badges += "   " + th.txt(RoleBadge, "read-only")
	}
	if m.isApp(t) {
		badges += "   " + th.txt(RoleBadge, "GUI")
	}
	if rec.Pinned {
		badges += "   " + th.txt(RoleBadge, "pinned")
	}
	add(th.txt(statusRole(s), s.Glyph()+" "+st) + badges)
	add(th.txt(RoleDim, platformLine(t)))

	stats := m.b.SysStats()
	rem := h - len(out)
	if rem >= 3 {
		add("")
		if g := renderGaugesStrip(stats, w-4, th); g != "" {
			add(g)
		}
		if rem >= 4 {
			if sp := renderSparksStrip(stats, w-4, th); sp != "" {
				add(sp)
			}
		}
	}

	for len(out) < h {
		out = append(out, "")
	}
	return out[:h]
}

func statusRole(s Status) Role {
	switch s {
	case Current:
		return RoleGood
	case UpdateAvail:
		return RoleWarn
	}
	return RoleDim
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// ── detail ─────────────────────────────────────────────────────────────

func (m *Model) detailTitle() string {
	if m.det == nil {
		return ""
	}
	return m.det.Category + " › " + m.det.Name
}

func (m *Model) modeTitle() string {
	if m.det == nil {
		return ""
	}
	return m.det.Name + " › how to use it"
}

func (m *Model) detailKeys() string {
	t := m.det
	if t == nil {
		return ""
	}
	s, _ := m.status(t)
	main := "Enter open"
	switch s {
	case NotInstalled:
		main = "Enter/i install"
	case UpdateAvail:
		main = "Enter open  u upgrade"
	}
	return main + "  h help  o repo  r release  p pin  f fav  d remove  b rollback  Esc back"
}

func (m *Model) detailBody() []string {
	t := m.det
	if t == nil {
		return nil
	}
	th := m.th
	w := m.w - 6
	var out []string
	add := func(s string) { out = append(out, th.blank(2)+s) }

	s, rec := m.status(t)
	head := t.Emoji + th.blank(1) + th.txt(RoleAccent, t.Name) + th.txt(RoleDim, " "+t.Version)
	right := th.txt(statusRole(s), s.Glyph()+" "+s.Label())
	if rec.Pinned {
		right += "   " + th.txt(RoleBadge, "pinned")
	}
	if t.Traits != nil && t.Traits.ReadOnly {
		right += "   " + th.txt(RoleBadge, "read-only")
	}
	if m.isApp(t) {
		right += "   " + th.txt(RoleBadge, "GUI")
	}
	add(th.rightAlign(head, right, w))
	for _, l := range wrap(t.Summary, w) {
		add(th.txt(RoleBody, l))
	}
	add("")
	if !m.isApp(t) {
		for i, l := range strings.Split(t.Usage, "\n") {
			label := "Usage     "
			if i > 0 {
				label = "          "
			}
			add(th.txt(RoleDim, label) + th.txt(RoleBody, l))
		}
	}
	add(th.txt(RoleDim, "Platform  ") + th.txt(RoleBody, platformLine(t)))
	add(th.txt(RoleDim, "Repo      ") + th.txt(RoleBody, t.Repo))
	if s != NotInstalled {
		add(th.txt(RoleDim, "Installed ") + th.txt(RoleBody, rec.Version+"  "+ago(rec.InstalledAt, m.b.Now())))
		if !rec.Verified {
			add(th.txt(RoleWarn, "⚠ not verified: this release publishes no checksum"))
		}
	}
	if t.Install.Checksums == "" && s == NotInstalled {
		add(th.txt(RoleWarn, "⚠ will be installed unverified: no checksum is published"))
	}
	if t.Traits != nil && (t.Traits.NeedsSudo || t.Traits.Destructive || t.Traits.LongRunning) {
		var tr []string
		if t.Traits.NeedsSudo {
			tr = append(tr, "needs sudo")
		}
		if t.Traits.Destructive {
			tr = append(tr, "destructive")
		}
		if t.Traits.LongRunning {
			tr = append(tr, "long-running")
		}
		add(th.txt(RoleDim, "Careful   ") + th.txt(RoleWarn, strings.Join(tr, ", ")))
	}
	add("")
	if sc := m.scenarios(t); len(sc) > 0 {
		add(th.txt(RoleAccent, "Scenarios"))
		room := m.bodyH() - len(out) - 2
		lo, hi := window(m.scenI, max(room, 1), len(sc))
		for i := lo; i < hi; i++ {
			e := sc[i]
			line := th.rightAlign(th.txt(RoleBody, e.Title), th.txt(RoleDim, e.Command(t)), w-2)
			if i == m.scenI && s != NotInstalled {
				out = append(out, th.txt(RoleSelect, "▸ ")+th.fit(plain(line), w))
			} else {
				out = append(out, th.blank(2)+th.fit(line, w))
			}
		}
	}
	if s == NotInstalled {
		add("")
		if m.isApp(t) {
			add(th.txt(RoleDim, "Not installed in /Applications."))
			add(th.txt(RoleDim, "macOS may show a first-launch Gatekeeper prompt for apps that are not notarised."))
			add(th.txt(RoleAccent, "Press Enter or i to download, mount and install into /Applications."))
		} else {
			add(th.txt(RoleDim, "Run is unavailable until this is installed. Press Enter or i to install it."))
		}
	}
	var rows []string
	for _, l := range out {
		rows = append(rows, th.row(l, m.w))
	}
	return rows
}

// ── about ──────────────────────────────────────────────────────────────

func (m *Model) aboutBody() []string {
	th := m.th
	var out []string
	add := func(s string) { out = append(out, th.row(th.blank(2)+s, m.w)) }
	n, pinned := 0, 0
	for _, r := range m.st.Installed {
		n++
		if r.Pinned {
			pinned++
		}
	}
	add(th.txt(RoleBody, fmt.Sprintf("endoTools %s   endy %s   %s", m.m.Bundle, m.b.Version(), m.tg)))
	add(th.txt(RoleDim, fmt.Sprintf("%d tools here · %d installed · %d pinned", m.countVisible(), n, pinned)))
	add("")
	add(th.txt(RoleAccent, "Keys"))
	for _, l := range []string{
		"↑↓ / j k    move             Enter    open           Esc   back",
		"/           search           m        manage         t     cycle theme",
		"i           install          u        upgrade        d     remove",
		"p           pin              b        rollback       f     favourite",
		"h           tool help        o / r    repo / release q     quit",
	} {
		add(th.txt(RoleBody, l))
	}
	add("")
	add(th.txt(RoleBody, "github.com/007Style/endoTools"))
	add(th.txt(RoleDim, manifest.Tagline))
	return out
}

var mdMarks = strings.NewReplacer("**", "", "__", "", "`", "")

// stripMD removes the markdown emphasis marks manifest descriptions carry.
// The menu shows plain text, so a mark would print as a stray character.
func stripMD(s string) string {
	s = mdMarks.Replace(s)
	// Single * or _ around a word: drop the pair, but leave a lone * (a glob) alone.
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '*' && i+1 < len(rs) && rs[i+1] != ' ' {
			if j := indexRune(rs, '*', i+1); j > 0 && rs[j-1] != ' ' {
				b.WriteString(string(rs[i+1 : j]))
				i = j
				continue
			}
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

func indexRune(rs []rune, r rune, from int) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}
