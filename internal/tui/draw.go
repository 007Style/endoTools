package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Every piece of text on screen goes through Theme.Style, so the page
// background (solarized, dosblue and so on) fills every cell.

// txt renders s in a role.
func (t Theme) txt(r Role, s string) string { return t.Style(r).Render(s) }

// blank is n cells of background.
func (t Theme) blank(n int) string {
	if n <= 0 {
		return ""
	}
	return t.txt(RoleBody, strings.Repeat(" ", n))
}

// fit cuts s to w cells, with an ellipsis, and pads it with background.
func (t Theme) fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	return s + t.blank(w-lipgloss.Width(s))
}

// rightAlign puts r at the right edge of a w-wide cell with l at the left.
func (t Theme) rightAlign(l, r string, w int) string {
	gap := w - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		return t.fit(l, w)
	}
	return l + t.blank(gap) + r
}

func (t Theme) border(s string) string { return t.txt(RoleBorder, s) }

// topBar is "┌ title ──── right ┐" at width w.
func (t Theme) topBar(title, right string, w int) string {
	left := t.border("┌") + t.blank(1) + t.txt(RoleAccent, title) + t.blank(1)
	r := ""
	if right != "" {
		r = t.blank(1) + t.txt(RoleDim, right) + t.blank(1)
	}
	fill := w - lipgloss.Width(left) - lipgloss.Width(r) - 1
	if fill < 0 {
		left = t.fit(left, w-1-lipgloss.Width(r))
		fill = 0
	}
	return left + t.border(strings.Repeat("─", fill)) + r + t.border("┐")
}

// rule is a full-width divider. junction, when >= 0, is the column where a
// vertical pane edge meets it, and up says whether the pane is above or below.
func (t Theme) rule(w, junction int, kind rune) string {
	var b strings.Builder
	b.WriteString("├")
	for i := 1; i < w-1; i++ {
		if i == junction {
			b.WriteRune(kind)
		} else {
			b.WriteString("─")
		}
	}
	b.WriteString("┤")
	return t.border(b.String())
}

func (t Theme) bottomBar(w int) string {
	return t.border("└" + strings.Repeat("─", w-2) + "┘")
}

// row is "│ content │" with content fitted to the inner width.
func (t Theme) row(content string, w int) string {
	return t.border("│") + t.fit(content, w-2) + t.border("│")
}

// split2 is "│ left │ right │" with the left pane lw cells wide.
func (t Theme) split2(l, r string, lw, w int) string {
	return t.border("│") + t.fit(l, lw) + t.border("│") + t.fit(r, w-lw-3) + t.border("│")
}

// bar draws "▕████░░░░▏ 38%" style gauges at a given width.
func (t Theme) bar(frac float64, w int) string {
	if w < 3 {
		return ""
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	n := int(frac*float64(w) + 0.5)
	return t.txt(RoleAccent, strings.Repeat("█", n)) + t.txt(RoleDim, strings.Repeat("░", w-n))
}

// wrap breaks s into lines of at most w cells, at spaces.
func wrap(s string, w int) []string {
	if w < 1 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return out
}

// clamp keeps v within [lo, hi]. hi below lo gives lo.
func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// window returns the first and last+1 index of the rows to show so that sel
// is visible in a view of n rows over total items.
func window(sel, n, total int) (int, int) {
	if total <= n {
		return 0, total
	}
	start := clamp(sel-n/2, 0, total-n)
	return start, start + n
}

// lipglossWidth is the display width of s, for tests and layout.
func lipglossWidth(s string) int { return lipgloss.Width(s) }
