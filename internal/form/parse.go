package form

import (
	"errors"
	"fmt"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// Split breaks a multi-value field into items the way a shell would: spaces
// separate, single or double quotes keep spaces together, and a backslash
// escapes the next character outside single quotes.
func Split(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in := false // an item has started, so an empty "" still counts
	var quote rune
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch {
			case r == '"':
				quote = 0
			case r == '\\' && i+1 < len(rs) && (rs[i+1] == '"' || rs[i+1] == '\\'):
				i++
				cur.WriteRune(rs[i])
			default:
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == '\\' && i+1 < len(rs):
			i++
			cur.WriteRune(rs[i])
			in = true
		case r == ' ' || r == '\t':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}
	if in {
		out = append(out, cur.String())
	}
	return out, nil
}

// Join is the inverse of Split.
func Join(items []string) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = state.Quote(it)
	}
	return strings.Join(q, " ")
}

// Seed fills a form from an argument list, such as an example's argv or the
// last run. notes names every token that has no row in this form (an option
// of another mode, an unknown flag, too many positionals); they are dropped,
// not guessed at.
func (s *Spec) Seed(argv []string) (v Values, notes []string) {
	v = Values{}
	fixed := map[*manifest.Flag]bool{}
	if s.Mode != nil {
		for _, f := range s.Mode.Fixed {
			fixed[s.Tool.FlagByToken(f)] = true
		}
	}
	var pos []Field
	for _, f := range s.Fields {
		if f.IsArg {
			pos = append(pos, f)
		}
	}
	posI := 0
	addPos := func(x string) {
		if posI >= len(pos) {
			notes = append(notes, "extra argument "+x)
			return
		}
		f := pos[posI]
		if f.Variadic {
			v[f.Key] = Join(append(mustSplit(v[f.Key]), x))
			return
		}
		v[f.Key] = x
		posI++
	}
	rest := false
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if rest || tok == "-" || !strings.HasPrefix(tok, "-") {
			addPos(tok)
			continue
		}
		if tok == "--" {
			rest = true
			continue
		}
		fl := s.Tool.FlagByToken(tok)
		if fl == nil {
			notes = append(notes, "unknown option "+tok)
			continue
		}
		if fixed[fl] {
			continue
		}
		idx, ok := s.byToken[tok]
		if !ok {
			notes = append(notes, tok+" is not an option of this form")
			if fl.Kind != "bool" && i+1 < len(argv) {
				i++ // its value goes with it
			}
			continue
		}
		f := s.Fields[idx]
		if f.IsBool() {
			v[f.Key] = "true"
			continue
		}
		if i+1 >= len(argv) {
			notes = append(notes, tok+" has no value")
			continue
		}
		i++
		items := []string{argv[i]}
		if f.Multi && !f.Repeat {
			for i+1 < len(argv) && !strings.HasPrefix(argv[i+1], "-") {
				i++
				items = append(items, argv[i])
			}
		}
		if f.Multi {
			items = append(mustSplit(v[f.Key]), items...)
			v[f.Key] = Join(items)
		} else {
			v[f.Key] = items[0]
		}
	}
	return v, notes
}

func mustSplit(s string) []string {
	out, _ := Split(s)
	return out
}

// Fit chooses the mode that best explains argv and seeds it. A tool without
// modes has just one form. When no mode explains every token the best is
// returned, with its notes.
func Fit(t *manifest.Tool, argv []string, goos string) (*Spec, Values, []string) {
	if len(t.Modes) == 0 {
		s, _ := New(t, "", goos)
		v, n := s.Seed(argv)
		return s, v, n
	}
	var best *Spec
	var bestV Values
	var bestN []string
	bestScore := -1
	for _, m := range t.Modes {
		s, err := New(t, m.Name, goos)
		if err != nil {
			continue
		}
		v, n := s.Seed(argv)
		score := len(n)
		for _, f := range m.Fixed {
			if !has(argv, t, f) {
				score++ // the mode would add a flag the user did not ask for
			}
		}
		for _, e := range s.Validate(v) {
			if e.Msg == "required" {
				score++
			}
		}
		if best == nil || score < bestScore {
			best, bestV, bestN, bestScore = s, v, n, score
		}
	}
	return best, bestV, bestN
}

// has reports whether argv holds the flag tok under any of its names.
func has(argv []string, t *manifest.Tool, tok string) bool {
	want := t.FlagByToken(tok)
	for _, a := range argv {
		if strings.HasPrefix(a, "-") && t.FlagByToken(a) == want {
			return true
		}
	}
	return false
}

// WithoutSecrets is v with every secret field cleared. Last-used arguments are
// saved from this, so a password never reaches state.json.
func (s *Spec) WithoutSecrets(v Values) Values {
	out := Values{}
	for k, x := range v {
		out[k] = x
	}
	for _, f := range s.Fields {
		if f.Secret {
			delete(out, f.Key)
		}
	}
	return out
}

// Describe is a one-line summary of what Validate found, for the status line.
func Describe(errs []FieldError) string {
	switch len(errs) {
	case 0:
		return "valid"
	case 1:
		return errs[0].Error()
	}
	return fmt.Sprintf("%s (and %d more)", errs[0].Error(), len(errs)-1)
}
