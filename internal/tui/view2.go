package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ── search ─────────────────────────────────────────────────────────────

func (m *Model) searchBody() []string {
	th := m.th
	var out []string
	filter := "all categories"
	if m.catFilter != "" {
		filter = m.catFilter
	}
	out = append(out, th.row(th.blank(2)+th.txt(RoleAccent, "/ ")+th.txt(RoleBody, m.q)+th.txt(RoleAccent, "█")+
		th.blank(4)+th.txt(RoleDim, "["+filter+"]"), m.w))
	out = append(out, th.rule(m.w, -1, 0))
	room := m.bodyH() - 2
	if len(m.hits) == 0 {
		out = append(out, th.row(th.blank(2)+th.txt(RoleDim, "No tool matches. Try a shorter word, or Tab to widen the category."), m.w))
		return out
	}
	lo, hi := window(m.hitI, room, len(m.hits))
	for i := lo; i < hi; i++ {
		h := m.hits[i]
		s, _ := m.status(h.Tool)
		extra := ""
		if h.Flag != "" {
			extra = "  (flag: " + h.Flag + ")"
		}
		line := fmt.Sprintf(" %-10s %-10s %s%s", h.Tool.Name, h.Tool.Category, h.Tool.Summary, extra)
		g := s.Glyph()
		cell := m.w - 2
		line = padTo(line, cell-3) + " " + g + " "
		if i == m.hitI {
			out = append(out, th.border("│")+th.txt(RoleSelect, th.fit(plain(line), cell))+th.border("│"))
		} else {
			out = append(out, th.row(th.txt(RoleBody, line), m.w))
		}
	}
	return out
}

func padTo(s string, w int) string {
	if lipgloss.Width(s) > w {
		r := []rune(s)
		for lipgloss.Width(string(r)) > w-1 && len(r) > 0 {
			r = r[:len(r)-1]
		}
		return string(r) + "…"
	}
	return s + strings.Repeat(" ", w-lipgloss.Width(s))
}

// ── help ───────────────────────────────────────────────────────────────

func (m *Model) helpPos() string {
	if len(m.helpLines) == 0 {
		return ""
	}
	pct := 100
	if mx := m.helpMax(); mx > 0 {
		pct = m.helpTop * 100 / mx
	}
	return fmt.Sprintf("%d/%d  %d%%", m.helpTop+1, len(m.helpLines), pct)
}

func (m *Model) helpBody() []string {
	th := m.th
	n := m.bodyH()
	var out []string
	for i := m.helpTop; i < len(m.helpLines) && len(out) < n; i++ {
		out = append(out, th.row(th.blank(2)+th.txt(RoleBody, strings.ReplaceAll(m.helpLines[i], "\t", "    ")), m.w))
	}
	return out
}

// ── manage ─────────────────────────────────────────────────────────────

func (m *Model) manageCount() string {
	n := 0
	for range m.st.Installed {
		n++
	}
	return fmt.Sprintf("%d installed", n)
}

func (m *Model) manageBody() []string {
	th := m.th
	ts := m.mgTools()
	room := m.bodyH() - 2
	var out []string
	lo, hi := window(m.mgI, room, len(ts)+1)
	for i := lo; i < hi; i++ {
		if i == len(ts) {
			missing := 0
			for _, t := range ts {
				if s, _ := m.status(t); s == NotInstalled {
					missing++
				}
			}
			line := th.txt(RoleAccent, fmt.Sprintf("▸ Install all tools (%d not installed)", missing))
			if i == m.mgI {
				line = th.txt(RoleSelect, th.fit(plain(line), m.w-2))
			}
			out = append(out, th.row(th.blank(2)+line, m.w))
			continue
		}
		t := ts[i]
		s, rec := m.status(t)
		box := "[ ]"
		if m.sel[t.Name] {
			box = "[x]"
		}
		ver := "—"
		switch s {
		case Current:
			ver = rec.Version
		case UpdateAvail:
			ver = rec.Version + " → " + t.Version
		}
		g := s.Glyph()
		if rec.Pinned {
			g = "▪"
		}
		extra := s.Label()
		if rec.Pinned {
			extra += ", pinned"
		}
		if s != NotInstalled {
			extra += "  " + ago(rec.InstalledAt, m.b.Now())
		}
		line := fmt.Sprintf("%s %-14s %-16s %s %s", box, t.Name, ver, g, extra)
		if i == m.mgI {
			out = append(out, th.border("│")+th.txt(RoleSelect, th.fit(" "+line, m.w-2))+th.border("│"))
		} else {
			out = append(out, th.row(th.blank(1)+th.txt(statusRole(s), line), m.w))
		}
	}
	return out
}

// ── jobs ───────────────────────────────────────────────────────────────

func (m *Model) jobsTitle() string {
	j := m.jobs
	if j == nil {
		return "Working"
	}
	d, f, s := j.counts()
	if j.over {
		return fmt.Sprintf("Finished: %d done, %d failed, %d skipped", d, f, s)
	}
	return fmt.Sprintf("Working %d of %d", min(d+f+s+1, len(j.items)), len(j.items))
}

func (m *Model) jobsKeys() string {
	if m.jobs != nil && m.jobs.over {
		return "Enter/Esc back"
	}
	return "Esc  stop after the current tool"
}

func (m *Model) jobsBody() []string {
	th := m.th
	j := m.jobs
	if j == nil {
		return nil
	}
	room := m.bodyH() - 3
	lo, hi := window(j.cur, room, len(j.items))
	var out []string
	for i := lo; i < hi; i++ {
		it, r := j.items[i], j.results[i]
		var mark, detail string
		role := RoleBody
		switch r.state {
		case jobWaiting:
			mark, detail, role = " ", "waiting", RoleDim
		case jobRunning:
			mark, role = "▸", RoleAccent
			detail = j.ev.Step
			if j.ev.Msg != "" {
				detail += "  " + j.ev.Msg
			}
			if j.ev.Total > 0 {
				detail += "  " + th.bar(float64(j.ev.Done)/float64(j.ev.Total), 20) + fmt.Sprintf(" %d%%", j.ev.Done*100/j.ev.Total)
			}
		case jobDone:
			mark, detail, role = "✔", doneWord(it.action), RoleGood
		case jobFailed:
			mark, detail, role = "✖", r.msg, RoleBad
		case jobSkipped:
			mark, detail, role = "⏭", r.msg, RoleDim
		}
		line := fmt.Sprintf("%s %-14s %-9s ", mark, it.tool.Name, it.action)
		out = append(out, th.row(th.blank(2)+th.txt(role, line)+th.txt(role, plainOr(detail)), m.w))
	}
	d, f, s := j.counts()
	out = append(out, th.row("", m.w))
	out = append(out, th.row(th.blank(2)+th.txt(RoleDim, fmt.Sprintf("✔ %d done   ✖ %d failed   ⏭ %d skipped", d, f, s)), m.w))
	return out
}

func doneWord(action string) string {
	switch action {
	case "install":
		return "installed"
	case "upgrade":
		return "upgraded"
	case "remove":
		return "removed"
	case "rollback":
		return "rolled back and pinned"
	}
	return "done"
}

// plainOr keeps a progress bar's own colours: it only strips nothing, but
// exists so a caller can pass either plain text or a rendered bar.
func plainOr(s string) string { return s }
