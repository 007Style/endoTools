// Package update decides which installed tools have a newer version in the
// manifest (design section 4 and plan section 6). It reads state and the
// manifest only. It never touches the network or the disk.
package update

import (
	"strconv"
	"strings"
	"time"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// Pending is one tool that can be upgraded.
type Pending struct {
	Tool      string
	Installed string
	Latest    string
}

// Compare orders two dotted numeric versions: -1, 0 or 1. Missing parts count
// as zero, so 1.0 equals 1.0.0. A part that is not a number compares as zero;
// the manifest validator already rejects such versions.
func Compare(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := part(pa, i), part(pb, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func part(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	n, _ := strconv.Atoi(p[i])
	return n
}

// Check lists the installed tools whose manifest version is newer. Pinned
// tools are left out: a pin is a promise not to move.
func Check(m *manifest.Manifest, st *state.State) []Pending {
	var out []Pending
	for _, name := range st.Names() {
		rec := st.Installed[name]
		t := m.Find(name)
		if t == nil || rec.Pinned {
			continue
		}
		if Compare(rec.Version, t.Version) < 0 {
			out = append(out, Pending{Tool: name, Installed: rec.Version, Latest: t.Version})
		}
	}
	return out
}

// Due reports whether the last update check is older than hours. A missing or
// unreadable stamp counts as due.
func Due(st *state.State, hours int, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, st.LastUpdateCheck)
	if err != nil {
		return true
	}
	return now.Sub(t) >= time.Duration(hours)*time.Hour
}
