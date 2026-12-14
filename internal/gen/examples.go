package gen

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/007Style/endoTools/internal/manifest"
)

// SplitCommand turns one command line into an argv. It accepts exactly one
// program, with no shell operators (design section 2.6). A leading "sudo"
// is returned as a flag, not as part of argv. ok is false for anything else,
// and for a program other than tool.
func SplitCommand(cmd, tool string) (argv []string, sudo bool, ok bool) {
	words, ok := shellWords(cmd)
	if !ok || len(words) == 0 {
		return nil, false, false
	}
	if words[0] == "sudo" {
		sudo = true
		words = words[1:]
	}
	if len(words) == 0 || words[0] != tool {
		return nil, false, false
	}
	return words[1:], sudo, true
}

// shellWords splits on whitespace honouring single and double quotes. It
// refuses operators and substitutions rather than interpreting them.
func shellWords(s string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	var quote rune
	have := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				if quote == '"' && (r == '$' || r == '`') {
					return nil, false
				}
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, have = r, true
		case unicode.IsSpace(r):
			if have || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				have = false
			}
		case strings.ContainsRune("&|;<>$`(){}*?!\\", r):
			return nil, false
		default:
			cur.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, false
	}
	if have || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, true
}

var (
	backtickSpan = regexp.MustCompile("`([^`]+)`")
	lead         = regexp.MustCompile(`^[^\p{L}\p{N}"'` + "`" + `]+`)
)

// cleanTitle drops a leading emoji and the quotes around a spoken question.
func cleanTitle(s string) string {
	s = strings.TrimSpace(lead.ReplaceAllString(strings.TrimSpace(s), ""))
	s = strings.Trim(s, `"“”`)
	return strings.TrimSpace(s)
}

// ExampleFromCommand builds an Example if cmd is one clean command for tool
// whose flags all exist in t. The second result says why not, when it is false.
func ExampleFromCommand(t *manifest.Tool, title, cmd, note string) (manifest.Example, string) {
	argv, sudo, ok := SplitCommand(cmd, t.Name)
	if !ok {
		return manifest.Example{}, "not a single " + t.Name + " command"
	}
	for _, a := range argv {
		if strings.HasPrefix(a, "-") && len(a) > 1 && t.FlagByToken(a) == nil {
			return manifest.Example{}, "unknown flag " + a
		}
	}
	if argv == nil {
		argv = []string{}
	}
	return manifest.Example{Title: title, Argv: argv, Sudo: sudo, Note: note}, ""
}

// firstCommand finds the first backticked span of text that is a command for tool.
func firstCommand(text, tool string) string {
	for _, m := range backtickSpan.FindAllStringSubmatch(text, -1) {
		w := strings.Fields(m[1])
		if len(w) > 0 && (w[0] == tool || (w[0] == "sudo" && len(w) > 1 && w[1] == tool)) {
			return m[1]
		}
	}
	return ""
}

// ScanExamples reads an EXAMPLES / Examples: block from a help text. A row is
// "command   # comment" or just a command.
func ScanExamples(t *manifest.Tool, text string) (out []manifest.Example, skipped []string) {
	in := false
	for _, ln := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if ln[0] != ' ' && ln[0] != '\t' {
			h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ln), ":"))
			in = h == "examples"
			continue
		}
		if !in {
			continue
		}
		cmd, title := strings.TrimSpace(ln), ""
		if i := strings.Index(cmd, "#"); i >= 0 {
			cmd, title = strings.TrimSpace(cmd[:i]), strings.TrimSpace(cmd[i+1:])
		}
		if title == "" {
			title = cmd
		}
		ex, why := ExampleFromCommand(t, title, cmd, "")
		if why != "" {
			skipped = append(skipped, cmd+": "+why)
			continue
		}
		out = append(out, ex)
	}
	return out, skipped
}
