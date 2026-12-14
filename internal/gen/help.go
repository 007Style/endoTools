// Package gen builds manifest.json from the hand-written catalog, the
// _factory specs and the captured `-h` output of each tool (design section 3).
package gen

import (
	"regexp"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
)

var (
	tokRE     = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9_-]*$`)
	gapRE     = regexp.MustCompile(`\s{2,}`)
	commaRE   = regexp.MustCompile(`,\s+`)
	rangeRE   = regexp.MustCompile(`^(\d+)-(\d+)$`)
	defParen  = regexp.MustCompile(`(?i)[(\[]default:?\s+([^\s,)\];]+)`)
	defProse  = regexp.MustCompile(`(?i)\bdefault:?\s+([^\s,.;)]+)`)
	defTick   = regexp.MustCompile("`([^`]+)` \\(default\\)")
	backtick  = regexp.MustCompile("`([^`]+)`")
	wordRE    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	macosOnly = regexp.MustCompile(`(?i)^macos( only)?:`)
)

// optionHeaders open a region of option lines in a help text. Any other
// unindented line closes it. Matching ignores case and a trailing colon.
var optionHeaders = map[string]bool{
	"options": true, "flags": true, "optional arguments": true,
	"style": true, "craziness": true, "display": true, "other": true,
}

type rawOpt struct {
	Left string
	Help string
}

// ScanOptions pulls option rows out of a help text. Rows are lines that start
// with a flag token, inside an options region, with hanging-indent
// continuation lines joined to the help.
func ScanOptions(text string) []rawOpt {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var out []rawOpt
	in := false
	for i := 0; i < len(lines); i++ {
		ln := strings.TrimRight(lines[i], " \t")
		if ln == "" {
			continue
		}
		if ln[0] != ' ' && ln[0] != '\t' {
			h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ln), ":"))
			in = optionHeaders[h]
			continue
		}
		if !in {
			continue
		}
		ind := indent(ln)
		left, right, ok := splitOption(strings.TrimSpace(ln))
		if !ok {
			continue
		}
		help := right
		j := i + 1
		for ; j < len(lines); j++ {
			c := strings.TrimRight(lines[j], " \t")
			if c == "" || indent(c) <= ind {
				break
			}
			if _, _, isOpt := splitOption(strings.TrimSpace(c)); isOpt {
				break
			}
			help = strings.TrimSpace(help + " " + strings.TrimSpace(c))
		}
		i = j - 1
		out = append(out, rawOpt{Left: left, Help: collapse(help)})
	}
	return out
}

func indent(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// splitOption splits "-p PID    Only this" into left and right. ok is false
// when the line does not start with a valid flag token.
func splitOption(t string) (left, right string, ok bool) {
	if !strings.HasPrefix(t, "-") {
		return "", "", false
	}
	left = t
	if loc := gapRE.FindStringIndex(t); loc != nil {
		left, right = t[:loc[0]], strings.TrimSpace(t[loc[1]:])
	}
	if len(parseLeft(left)) == 0 {
		return "", "", false
	}
	return left, right, true
}

type tokArg struct {
	Tok string
	Arg string
}

// parseLeft reads "-r DIR [DIR ...], --repos DIR [DIR ...]" or "-V / -h".
func parseLeft(left string) []tokArg {
	var parts []string
	if strings.Contains(left, " / ") {
		parts = strings.Split(left, " / ")
	} else {
		parts = commaRE.Split(left, -1)
	}
	var out []tokArg
	for _, p := range parts {
		p = strings.TrimSpace(p)
		f := strings.Fields(p)
		if len(f) == 0 || !tokRE.MatchString(f[0]) {
			return nil
		}
		out = append(out, tokArg{Tok: f[0], Arg: strings.TrimSpace(strings.TrimPrefix(p, f[0]))})
	}
	return out
}

// normArg reduces "<name>", "FILE.png", "DIR [DIR ...]" or "{L,M,Q,H}" to a
// bare placeholder name, choices and whether it takes several values.
func normArg(a string) (name string, choices []string, multi bool) {
	a = strings.TrimSpace(a)
	if a == "" {
		return "", nil, false
	}
	multi = strings.Contains(a, "...")
	if a[0] == '{' {
		if end := strings.Index(a, "}"); end > 0 {
			for _, c := range strings.Split(a[1:end], ",") {
				choices = append(choices, strings.TrimSpace(c))
			}
			return "CHOICE", choices, multi
		}
	}
	first := strings.Fields(a)[0]
	first = strings.Trim(first, "<>[]")
	if i := strings.Index(first, "."); i > 0 {
		first = first[:i]
	}
	return first, nil, multi
}

var metaTokens = map[string]bool{"-h": true, "--help": true, "-V": true, "--version": true}

// FlagFromRow turns one option row into a Flag.
func FlagFromRow(left, help string) (manifest.Flag, bool) {
	parts := parseLeft(left)
	if len(parts) == 0 {
		return manifest.Flag{}, false
	}
	var f manifest.Flag
	// The long form is primary when there is one (design section 2.4).
	primary := 0
	for i, p := range parts {
		if strings.HasPrefix(p.Tok, "--") {
			primary = i
			break
		}
	}
	argText := ""
	for i, p := range parts {
		if i == primary {
			f.Flag = p.Tok
		} else {
			f.Aliases = append(f.Aliases, p.Tok)
		}
		if argText == "" {
			argText = p.Arg
		}
	}
	f.Help = shorten(StripMD(help))
	raw := help
	if metaTokens[f.Flag] {
		f.Kind, f.Hidden = "bool", true
		return f, true
	}
	name, choices, multi := normArg(argText)
	f.Multi = multi
	if name == "" {
		f.Kind = "bool"
	} else {
		f.Arg = name
		if f.Arg == "CHOICE" {
			f.Arg = ""
		}
		f.Kind, f.Choices, f.Min, f.Max = inferKind(name, choices, raw)
		if f.Min != nil {
			f.Arg = "N"
		} else {
			f.Arg = strings.ToUpper(f.Arg)
		}
		if f.Kind == "enum" && len(choices) > 0 {
			f.Choices = choices
		}
	}
	if macosOnly.MatchString(help) {
		f.OS = []string{"macos"}
	}
	if f.Kind != "bool" {
		f.Default = findDefault(help, f.Kind)
		if f.Kind == "enum" && f.Default != "" && !contains(f.Choices, f.Default) {
			f.Default = ""
		}
	}
	return f, true
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func findDefault(help, kind string) string {
	if m := defTick.FindStringSubmatch(help); m != nil {
		return m[1]
	}
	d := ""
	if m := defParen.FindStringSubmatch(help); m != nil {
		d = m[1]
	} else if m := defProse.FindStringSubmatch(help); m != nil {
		d = m[1]
	}
	d = strings.Trim(d, "`'\"")
	if d == "" {
		return ""
	}
	if kind == "int" || kind == "float" || kind == "port" || kind == "pid" {
		if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`).MatchString(d) {
			return ""
		}
	}
	return d
}

// shorten keeps the first sentence when the help runs long, so a form row
// stays on one line.
func shorten(s string) string {
	s = collapse(s)
	if len([]rune(s)) <= 90 {
		return s
	}
	if i := strings.Index(s, ". "); i > 20 {
		return s[:i+1]
	}
	return s
}

var intNames = map[string]bool{
	"N": true, "PCT": true, "COUNT": true, "SECONDS": true, "SEC": true, "SECS": true,
	"DAYS": true, "LINES": true, "HOURS": true, "MB": true, "DEPTH": true,
	"STALE_DAYS": true, "MS": true, "SIZE": true,
}

// inferKind implements design section 3.1 rule 3.
func inferKind(name string, choices []string, help string) (kind string, ch []string, min, max *int) {
	if len(choices) > 0 {
		return "enum", choices, nil, nil
	}
	if m := rangeRE.FindStringSubmatch(name); m != nil {
		lo, hi := atoi(m[1]), atoi(m[2])
		return "int", nil, &lo, &hi
	}
	switch u := strings.ToUpper(name); {
	case intNames[u]:
		return "int", nil, nil, nil
	case u == "DUR" || u == "DURATION" || u == "TIMEOUT":
		return "duration", nil, nil, nil
	case u == "PORT":
		return "port", nil, nil, nil
	case u == "PID":
		return "pid", nil, nil, nil
	case u == "HOST" || u == "ADDR" || u == "IP":
		return "host", nil, nil, nil
	case u == "FILE" || u == "PATH" || u == "DIR":
		return "path", nil, nil, nil
	case u == "KEY" || u == "KIND" || u == "SRC" || u == "SOURCE":
		var vals []string
		for _, m := range backtick.FindAllStringSubmatch(help, -1) {
			if wordRE.MatchString(m[1]) {
				vals = append(vals, m[1])
			}
		}
		if len(vals) >= 2 {
			if strings.Contains(strings.ToLower(help), "e.g.") {
				return "string", vals, nil, nil
			}
			return "enum", vals, nil, nil
		}
	}
	return "string", nil, nil, nil
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
