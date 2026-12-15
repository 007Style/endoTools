package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/007Style/endoTools/internal/state"
)

func TestRenderGauge(t *testing.T) {
	th, _ := ByName("dark")
	g0 := renderGauge("CPU", 0, 10, th)
	if !strings.Contains(g0, "0%") || !strings.Contains(g0, "░░░░░░░░░░") {
		t.Errorf("0%% gauge: %q", g0)
	}
	g50 := renderGauge("CPU", 50, 10, th)
	if !strings.Contains(g50, "50%") || !strings.Contains(g50, "█████░░░░░") {
		t.Errorf("50%% gauge: %q", g50)
	}
	g75 := renderGauge("CPU", 75, 10, th)
	if !strings.Contains(g75, "75%") || !strings.Contains(g75, "███████░░░") {
		t.Errorf("75%% gauge: %q", g75)
	}
	g100 := renderGauge("CPU", 100, 10, th)
	if !strings.Contains(g100, "100%") || !strings.Contains(g100, "██████████") {
		t.Errorf("100%% gauge: %q", g100)
	}
}

func TestRenderSparkline(t *testing.T) {
	if got := renderSparkline(nil, 10); got != "" {
		t.Errorf("empty sparkline: %q", got)
	}
	data := []int{0, 20, 40, 60, 80, 100}
	got := renderSparkline(data, 10)
	if len([]rune(got)) != 6 {
		t.Errorf("sparkline length: %d, want 6", len([]rune(got)))
	}
	// Verify highest value is full block
	runes := []rune(got)
	if runes[len(runes)-1] != '█' {
		t.Errorf("last spark rune: %c, want █", runes[len(runes)-1])
	}
	if runes[0] != ' ' {
		t.Errorf("first spark rune: %c, want ' '", runes[0])
	}
}

func TestRenderHealthLine(t *testing.T) {
	th, _ := ByName("dark")
	hOK := renderHealthLine(nil, 60, th)
	if !strings.Contains(hOK, "All systems healthy") {
		t.Errorf("ok health: %q", hOK)
	}
	items := []HealthItem{
		{Tool: "lsdisk", Level: "warn", Summary: "/System/Volumes/Data 91% full"},
	}
	hWarn := renderHealthLine(items, 60, th)
	if !strings.Contains(hWarn, "1 needs attention") || !strings.Contains(hWarn, "lsdisk") || !strings.Contains(hWarn, "91% full") {
		t.Errorf("warn health: %q", hWarn)
	}
}

func TestRenderTipLineRotation(t *testing.T) {
	f := newFake()
	th, _ := ByName("dark")
	tip0 := renderTipLine(f.m, f.tg, 0, 70, th)
	tip20 := renderTipLine(f.m, f.tg, 20, 70, th)
	if !strings.Contains(tip0, "Tip:") {
		t.Errorf("tip 0 missing prefix: %q", tip0)
	}
	if !strings.Contains(tip20, "Tip:") {
		t.Errorf("tip 20 missing prefix: %q", tip20)
	}
}

func TestRenderTotdLine(t *testing.T) {
	f := newFake()
	th, _ := ByName("dark")
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	totd := renderTotdLine(f.m, f.tg, now, 70, th)
	if !strings.Contains(totd, "Tool of the day:") {
		t.Errorf("totd missing prefix: %q", totd)
	}
}

func TestRenderRecentsAndFavs(t *testing.T) {
	th, _ := ByName("dark")
	rec := renderRecentsLine([]state.HistoryEntry{{Command: "lsdisk -w"}, {Command: "lscert"}}, 70, th)
	if !strings.Contains(rec, "Recent:") || !strings.Contains(rec, "lsdisk -w · lscert") {
		t.Errorf("recents line: %q", rec)
	}
	fav := renderFavsLine([]string{"lsdisk", "lsports"}, 70, th)
	if !strings.Contains(fav, "★ Favourites:") || !strings.Contains(fav, "lsdisk, lsports") {
		t.Errorf("favs line: %q", fav)
	}
}

func TestWidgetPackerDropPriorities(t *testing.T) {
	f := newFake()
	m := newModel(f)
	// Normal 80x24 size: bottom widgets and card widgets are present
	m.SetSize(80, 24)
	v80 := text(m)
	if !strings.Contains(v80, "CPU") || !strings.Contains(v80, "MEM") {
		t.Errorf("80x24 should contain gauges:\n%s", v80)
	}
	if !strings.Contains(v80, "Tip:") || !strings.Contains(v80, "needs attention") {
		t.Errorf("80x24 should contain bottom widgets strip:\n%s", v80)
	}

	// 120x40 larger size: everything fits with room
	m.SetSize(120, 40)
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 40 {
		t.Errorf("120x40 should produce 40 lines, got %d", len(lines))
	}
	for i, l := range lines {
		if w := lipglossWidth(ansiRE.ReplaceAllString(l, "")); w != 120 {
			t.Errorf("120x40 line %d width %d != 120", i, w)
		}
	}
}
