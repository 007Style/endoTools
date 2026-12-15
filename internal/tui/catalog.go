package tui

import (
	"sort"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
	"github.com/007Style/endoTools/internal/update"
)

// FavCategory is the pseudo-category that lists favourites.
const FavCategory = "Favourites"

// Cat is one row of the left pane.
type Cat struct {
	Name  string
	Tools []*manifest.Tool
}

// Catalog returns the categories that have at least one tool for tg, in
// manifest order, with a Favourites entry first when any favourite is visible.
// A tool that cannot run on tg is hidden, not greyed (plan decision 4).
func Catalog(m *manifest.Manifest, tg platform.Target, favs []string) []Cat {
	byCat := map[string][]*manifest.Tool{}
	byName := map[string]*manifest.Tool{}
	for i := range m.Tools {
		t := &m.Tools[i]
		if !t.Supports(tg) {
			continue
		}
		byCat[t.Category] = append(byCat[t.Category], t)
		byName[t.Name] = t
	}
	var out []Cat
	var fl []*manifest.Tool
	for _, n := range favs {
		if t := byName[n]; t != nil {
			fl = append(fl, t)
		}
	}
	if len(fl) > 0 {
		out = append(out, Cat{FavCategory, fl})
	}
	for _, c := range m.Categories {
		if ts := byCat[c]; len(ts) > 0 {
			out = append(out, Cat{c, ts})
		}
	}
	return out
}

// Status is a tool's install state. Status never relies on colour: each has a glyph.
type Status int

const (
	NotInstalled Status = iota
	Current
	UpdateAvail
)

// StatusOf reports a tool's state and its record (zero when not installed).
func StatusOf(t *manifest.Tool, st *state.State) (Status, state.Installed) {
	rec, ok := st.Installed[t.Name]
	switch {
	case !ok:
		return NotInstalled, rec
	case update.Compare(rec.Version, t.Version) < 0:
		return UpdateAvail, rec
	}
	return Current, rec
}

// Glyph is the one-character mark for a status.
func (s Status) Glyph() string { return [...]string{"⬇", "✔", "⬆"}[s] }

// Label is the words next to the glyph on the detail screen.
func (s Status) Label() string {
	return [...]string{"not installed", "installed", "update available"}[s]
}

// Hit is one search result.
type Hit struct {
	Tool  *manifest.Tool
	Score int
	// Flag is the first flag whose name or help matched, when the tool matched
	// only through its flags. Empty otherwise.
	Flag string
}

// Search ranks the tools for tg against a query (design section 8.8). Every
// word of the query must match somewhere. A word scores by where it matched:
// exact name, name prefix, name substring, name subsequence, title, summary,
// category, flag help. cat, when set, limits results to one category.
func Search(m *manifest.Manifest, tg platform.Target, query, cat string) []Hit {
	words := strings.Fields(strings.ToLower(query))
	var out []Hit
	for i := range m.Tools {
		t := &m.Tools[i]
		if !t.Supports(tg) || (cat != "" && t.Category != cat) {
			continue
		}
		total, flag, ok := 0, "", true
		for _, w := range words {
			s, f := scoreWord(t, w)
			if s == 0 {
				ok = false
				break
			}
			total += s
			if s <= scoreFlag && flag == "" {
				flag = f
			}
		}
		if ok {
			out = append(out, Hit{Tool: t, Score: total, Flag: flag})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Tool.Name < out[j].Tool.Name
	})
	return out
}

const (
	scoreExact   = 100
	scorePrefix  = 80
	scoreContain = 60
	scoreFuzzy   = 40
	scoreTitle   = 30
	scoreSummary = 25
	scoreCat     = 20
	scoreFlag    = 10
)

func scoreWord(t *manifest.Tool, w string) (int, string) {
	name := strings.ToLower(t.Name)
	switch {
	case name == w:
		return scoreExact, ""
	case strings.HasPrefix(name, w):
		return scorePrefix, ""
	case strings.Contains(name, w):
		return scoreContain, ""
	case len(w) >= 2 && subsequence(name, w):
		return scoreFuzzy, ""
	case strings.Contains(strings.ToLower(t.Title), w):
		return scoreTitle, ""
	case strings.Contains(strings.ToLower(t.Summary), w):
		return scoreSummary, ""
	case strings.EqualFold(t.Category, w):
		return scoreCat, ""
	}
	for _, f := range t.Flags {
		if f.Hidden {
			continue
		}
		if strings.Contains(strings.ToLower(f.Help), w) || strings.Contains(strings.ToLower(f.Flag), w) {
			return scoreFlag, f.Flag
		}
	}
	return 0, ""
}

// subsequence reports whether the letters of w appear in s in order.
func subsequence(s, w string) bool {
	i := 0
	for _, r := range s {
		if i < len(w) && rune(w[i]) == r {
			i++
		}
	}
	return i == len(w)
}
