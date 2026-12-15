package update

import (
	"testing"
	"time"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0}, {"1.0", "1.0.0", 0}, {"1.0.0", "1.0.1", -1},
		{"1.10.0", "1.9.0", 1}, {"2", "1.99.99", 1}, {"1.2", "1.2.1", -1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s,%s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	m := &manifest.Manifest{Tools: []manifest.Tool{
		{Name: "a", Version: "1.1.0"}, {Name: "b", Version: "1.1.0"},
		{Name: "c", Version: "1.0.0"}, {Name: "d", Version: "2.0.0"}}}
	st := state.New()
	st.Installed["a"] = state.Installed{Version: "1.0.0"}               // behind
	st.Installed["b"] = state.Installed{Version: "1.0.0", Pinned: true} // behind but pinned
	st.Installed["c"] = state.Installed{Version: "1.0.0"}               // current
	st.Installed["gone"] = state.Installed{Version: "1.0.0"}            // not in manifest
	st.Installed["d"] = state.Installed{Version: "3.0.0"}               // ahead (rolled forward by hand)
	got := Check(m, st)
	if len(got) != 1 || got[0] != (Pending{"a", "1.0.0", "1.1.0"}) {
		t.Errorf("Check = %+v", got)
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	st := state.New()
	if !Due(st, 6, now) {
		t.Error("no stamp should be due")
	}
	st.LastUpdateCheck = now.Add(-5 * time.Hour).Format(time.RFC3339)
	if Due(st, 6, now) {
		t.Error("5h ago with a 6h window should not be due")
	}
	st.LastUpdateCheck = now.Add(-6 * time.Hour).Format(time.RFC3339)
	if !Due(st, 6, now) {
		t.Error("exactly 6h ago should be due")
	}
	st.LastUpdateCheck = "garbage"
	if !Due(st, 6, now) {
		t.Error("an unreadable stamp should be due")
	}
}
