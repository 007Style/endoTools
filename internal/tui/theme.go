// Package tui is the endy menu. It never touches the disk or the network: it
// reads and acts through a Backend (design section 5). This file is the only
// place a colour value may appear (design section 9.3).
package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme is one set of colour tokens (design section 9).
type Theme struct {
	Name     string
	Bg       lipgloss.Color // page background; empty means the terminal's own
	Fg       lipgloss.Color
	Dim      lipgloss.Color
	Accent   lipgloss.Color
	Good     lipgloss.Color
	Warn     lipgloss.Color
	Bad      lipgloss.Color
	Border   lipgloss.Color
	Select   lipgloss.Color
	SelectFg lipgloss.Color
	Badge    lipgloss.Color
	GradA    lipgloss.Color
	GradB    lipgloss.Color
}

// ThemeNames lists the themes a user can pick, in cycling order.
var ThemeNames = []string{"dark", "light", "solarized", "dosblue", "matrix", "amber"}

var themes = map[string]Theme{
	"dark": {Name: "dark", Fg: "#e6e6e6", Dim: "#7a7a7a", Accent: "#3b82d4", Good: "#3fb950", Warn: "#d29922",
		Bad: "#f85149", Border: "#444c56", Select: "#264f78", SelectFg: "#ffffff", Badge: "#7c5cd8",
		GradA: "#3b82d4", GradB: "#7c5cd8"},
	"light": {Name: "light", Fg: "#1f2328", Dim: "#6a737d", Accent: "#0b5cad", Good: "#1a7f37", Warn: "#9a6700",
		Bad: "#cf222e", Border: "#d0d7de", Select: "#ddf4ff", SelectFg: "#1f2328", Badge: "#6639ba",
		GradA: "#0b5cad", GradB: "#6639ba"},
	"solarized": {Name: "solarized", Bg: "#002b36", Fg: "#93a1a1", Dim: "#586e75", Accent: "#268bd2", Good: "#859900",
		Warn: "#b58900", Bad: "#dc322f", Border: "#073642", Select: "#073642", SelectFg: "#eee8d5", Badge: "#6c71c4",
		GradA: "#268bd2", GradB: "#6c71c4"},
	"dosblue": {Name: "dosblue", Bg: "#0000aa", Fg: "#aaaaaa", Dim: "#5555ff", Accent: "#55ffff", Good: "#55ff55",
		Warn: "#ffff55", Bad: "#ff5555", Border: "#aaaaaa", Select: "#00aaaa", SelectFg: "#000000", Badge: "#ff55ff",
		GradA: "#55ffff", GradB: "#ffffff"},
	"matrix": {Name: "matrix", Bg: "#000000", Fg: "#33ff66", Dim: "#118833", Accent: "#99ffbb", Good: "#33ff66",
		Warn: "#ccff33", Bad: "#ff3366", Border: "#118833", Select: "#0a3d1a", SelectFg: "#ccffdd", Badge: "#99ffbb",
		GradA: "#33ff66", GradB: "#ccff33"},
	"amber": {Name: "amber", Bg: "#1a0f00", Fg: "#ffb000", Dim: "#8a5f00", Accent: "#ffd060", Good: "#ffb000",
		Warn: "#ffd060", Bad: "#ff6a00", Border: "#8a5f00", Select: "#4a2c00", SelectFg: "#ffe9b0", Badge: "#ffd060",
		GradA: "#ffb000", GradB: "#ff6a00"},
}

// Mono has no colour at all. It tells things apart by bold, reverse and
// underline, so status stays readable without colour (design section 9.2).
var Mono = Theme{Name: "mono"}

// ByName returns a theme. An unknown name gives dark and false.
func ByName(name string) (Theme, bool) {
	if name == "mono" {
		return Mono, true
	}
	t, ok := themes[name]
	if !ok {
		return themes["dark"], false
	}
	return t, true
}

// NextTheme is the name after name in cycling order.
func NextTheme(name string) string {
	for i, n := range ThemeNames {
		if n == name {
			return ThemeNames[(i+1)%len(ThemeNames)]
		}
	}
	return ThemeNames[0]
}

// Role names what a piece of text is for. Screens ask for a role, never a colour.
type Role int

const (
	RoleBody Role = iota
	RoleDim
	RoleAccent
	RoleGood
	RoleWarn
	RoleBad
	RoleBorder
	RoleSelect
	RoleBadge
)

// Style returns the style for a role. Every style carries the page background,
// so a themed page is filled edge to edge.
func (t Theme) Style(r Role) lipgloss.Style {
	s := lipgloss.NewStyle()
	if t.Bg != "" {
		s = s.Background(t.Bg)
	}
	mono := t.Name == "mono"
	fg := func(c lipgloss.Color) lipgloss.Style {
		if c == "" {
			return s
		}
		return s.Foreground(c)
	}
	switch r {
	case RoleDim:
		if mono {
			return s.Faint(true)
		}
		return fg(t.Dim)
	case RoleAccent:
		if mono {
			return s.Bold(true)
		}
		return fg(t.Accent).Bold(true)
	case RoleGood:
		return fg(t.Good)
	case RoleWarn:
		if mono {
			return s.Bold(true)
		}
		return fg(t.Warn)
	case RoleBad:
		if mono {
			return s.Bold(true).Underline(true)
		}
		return fg(t.Bad).Bold(true)
	case RoleBorder:
		if mono {
			return s
		}
		return fg(t.Border)
	case RoleSelect:
		if mono {
			return s.Reverse(true)
		}
		return s.Background(t.Select).Foreground(t.SelectFg)
	case RoleBadge:
		if mono {
			return s.Underline(true)
		}
		return fg(t.Badge)
	}
	return fg(t.Fg)
}

// Gradient paints text with a left-to-right blend of GradA to GradB.
func (t Theme) Gradient(text string) string {
	rs := []rune(text)
	if t.GradA == "" || len(rs) == 0 {
		return t.Style(RoleAccent).Render(text)
	}
	var b strings.Builder
	for i, r := range rs {
		f := 0.0
		if len(rs) > 1 {
			f = float64(i) / float64(len(rs)-1)
		}
		c := Lerp(string(t.GradA), string(t.GradB), f)
		st := t.Style(RoleBody).Foreground(lipgloss.Color(c)).Bold(true)
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

// ── colour maths ───────────────────────────────────────────────────────

func parseHex(s string) (r, g, b float64, ok bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	n, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(n >> 16 & 0xff), float64(n >> 8 & 0xff), float64(n & 0xff), true
}

// Lerp blends two #rrggbb colours. f is 0 for a, 1 for b.
func Lerp(a, b string, f float64) string {
	ar, ag, ab, ok1 := parseHex(a)
	br, bg, bb, ok2 := parseHex(b)
	if !ok1 || !ok2 {
		return a
	}
	mix := func(x, y float64) int { return int(math.Round(x + (y-x)*f)) }
	return fmt.Sprintf("#%02x%02x%02x", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

func lum(hex string) float64 {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return 0
	}
	ch := func(v float64) float64 {
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

// Contrast is the WCAG contrast ratio of two #rrggbb colours, 1 to 21.
func Contrast(a, b string) float64 {
	la, lb := lum(a), lum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
