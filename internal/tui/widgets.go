package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
)

// TickMsg is sent on each second of dashboard activity.
type TickMsg struct {
	Now  time.Time
	Tick int64
}

var sparkGlyphs = []rune{' ', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// renderSparkline draws a compact sparkline sequence from data points (0-100).
func renderSparkline(data []int, maxW int) string {
	if len(data) == 0 || maxW <= 0 {
		return ""
	}
	n := min(len(data), maxW)
	start := len(data) - n
	var b strings.Builder
	for i := start; i < len(data); i++ {
		v := clamp(data[i], 0, 100)
		idx := (v * (len(sparkGlyphs) - 1)) / 100
		b.WriteRune(sparkGlyphs[idx])
	}
	return b.String()
}

// renderGauge draws one labeled percentage gauge bar: e.g. "CPU ▕████░░░░░░▏ 38%".
func renderGauge(label string, pct int, barWidth int, th Theme) string {
	pct = clamp(pct, 0, 100)
	role := RoleGood
	if pct >= 90 {
		role = RoleBad
	} else if pct >= 70 {
		role = RoleWarn
	}

	fillLen := (pct * barWidth) / 100
	emptyLen := barWidth - fillLen
	bar := strings.Repeat("█", fillLen)
	empty := strings.Repeat("░", emptyLen)

	pctStr := fmt.Sprintf("%3d%%", pct)
	return th.txt(RoleDim, label+" ▕") + th.txt(role, bar) + th.txt(RoleDim, empty+"▏ "+pctStr)
}

// renderGaugesStrip draws CPU and MEM gauges side-by-side.
func renderGaugesStrip(stats SysStats, w int, th Theme) string {
	barW := 10
	if w < 36 {
		barW = 6
	}
	cpu := renderGauge("CPU", stats.CPUPercent, barW, th)
	mem := renderGauge("MEM", stats.MemPercent, barW, th)
	gap := th.blank(3)
	line := cpu + gap + mem
	if lipgloss.Width(line) > w {
		return th.fit(cpu, w)
	}
	return line
}

// renderSparksStrip draws Net and Disk sparklines side-by-side.
func renderSparksStrip(stats SysStats, w int, th Theme) string {
	sparkW := 14
	if w < 40 {
		sparkW = 8
	}
	netSpark := renderSparkline(stats.NetHistory, sparkW)
	diskSpark := renderSparkline(stats.DiskHistory, sparkW)

	netPart := th.txt(RoleAccent, netSpark) + th.txt(RoleDim, " net")
	diskPart := th.txt(RoleAccent, diskSpark) + th.txt(RoleDim, " disk")
	gap := th.blank(3)
	line := netPart + gap + diskPart
	if lipgloss.Width(line) > w {
		return th.fit(netPart, w)
	}
	return line
}

// renderDisksStrip renders mounted disk fullness.
func renderDisksStrip(disks []DiskStat, w int, th Theme) string {
	if len(disks) == 0 {
		return ""
	}
	var parts []string
	for _, d := range disks {
		role := RoleGood
		if d.Percent >= 90 {
			role = RoleBad
		} else if d.Percent >= 70 {
			role = RoleWarn
		}
		parts = append(parts, th.txt(RoleDim, d.Mount+" ")+th.txt(role, fmt.Sprintf("%d%%", d.Percent)))
	}
	return strings.Join(parts, th.blank(2))
}

// renderHealthLine draws the single-line health summary.
func renderHealthLine(items []HealthItem, w int, th Theme) string {
	if len(items) == 0 {
		return th.txt(RoleGood, "✔ All systems healthy")
	}
	bad := 0
	for _, it := range items {
		if it.Level != "ok" {
			bad++
		}
	}
	if bad == 0 {
		return th.txt(RoleGood, "✔ All systems healthy")
	}
	first := items[0]
	role := RoleWarn
	if first.Level == "bad" {
		role = RoleBad
	}
	txt := fmt.Sprintf("⚠ %d needs attention: %s — %s", bad, first.Tool, first.Summary)
	return th.txt(role, th.fit(txt, w))
}

// renderTipLine draws the rotating tip ticker from manifest examples.
func renderTipLine(m *manifest.Manifest, tg platform.Target, tick int64, w int, th Theme) string {
	tips := collectTips(m, tg)
	if len(tips) == 0 {
		return ""
	}
	idx := (tick / 20) % int64(len(tips))
	if idx < 0 {
		idx = 0
	}
	tip := tips[idx]
	return th.txt(RoleDim, "Tip: ") + th.txt(RoleBody, th.fit(tip, w-5))
}

// renderTotdLine draws Tool of the Day.
func renderTotdLine(m *manifest.Manifest, tg platform.Target, now time.Time, w int, th Theme) string {
	var tools []*manifest.Tool
	for i := range m.Tools {
		if m.Tools[i].Supports(tg) {
			tools = append(tools, &m.Tools[i])
		}
	}
	if len(tools) == 0 {
		return ""
	}
	day := now.Year()*366 + now.YearDay()
	t := tools[day%len(tools)]
	txt := "Tool of the day: " + t.Emoji + " " + t.Name + " — " + t.Summary
	return th.txt(RoleAccent, th.fit(txt, w))
}

// renderRecentsLine draws recent runs.
func renderRecentsLine(entries []state.HistoryEntry, w int, th Theme) string {
	if len(entries) == 0 {
		return ""
	}
	var cmds []string
	for _, e := range entries {
		if e.Command != "" {
			cmds = append(cmds, e.Command)
		}
	}
	if len(cmds) == 0 {
		return ""
	}
	return th.txt(RoleDim, "Recent: ") + th.txt(RoleBody, th.fit(strings.Join(cmds, " · "), w-8))
}

// renderFavsLine draws favourite tools.
func renderFavsLine(favs []string, w int, th Theme) string {
	if len(favs) == 0 {
		return ""
	}
	return th.txt(RoleDim, "★ Favourites: ") + th.txt(RoleBody, th.fit(strings.Join(favs, ", "), w-14))
}

func collectTips(m *manifest.Manifest, tg platform.Target) []string {
	var tips []string
	for _, t := range m.Tools {
		if !t.Supports(tg) {
			continue
		}
		for _, ex := range t.Examples {
			cmd := strings.TrimSpace(t.Name + " " + state.QuoteArgv(ex.Argv))
			if ex.Sudo {
				cmd = "sudo " + cmd
			}
			if ex.Title != "" && cmd != "" {
				tips = append(tips, cmd+" — "+ex.Title)
			}
		}
	}
	return tips
}
