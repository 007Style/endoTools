package gen

import (
	"regexp"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
)

var mdStrip = strings.NewReplacer("**", "", "`", "")

// StripMD removes **bold** and `code` markers for plain display lines.
func StripMD(s string) string { return collapse(mdStrip.Replace(s)) }

var mdLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)

// PlainLinks replaces [text](url) with text. Descriptions allow bold and code
// but no links (design rule 12), and the detail screen shows the repo itself.
func PlainLinks(s string) string { return mdLink.ReplaceAllString(s, "$1") }

var usageHead = regexp.MustCompile(`(?i)^usage:\s*(.*)$`)

// ExtractUsage reads the usage text from a help output: either a USAGE block
// or a "usage:" line with an indented continuation. Several forms (lsenv,
// lsdns) come back separated by newlines. A wrapped form is joined with spaces.
func ExtractUsage(text, tool string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	var raw []string
	for i := 0; i < len(lines); i++ {
		ln := strings.TrimRight(lines[i], " \t")
		t := strings.TrimSpace(ln)
		if t == "USAGE" || t == "Usage" {
			for j := i + 1; j < len(lines); j++ {
				c := strings.TrimRight(lines[j], " \t")
				if c == "" || indent(c) == 0 {
					break
				}
				raw = append(raw, c)
			}
			break
		}
		if m := usageHead.FindStringSubmatch(t); m != nil && indent(ln) == 0 {
			raw = append(raw, m[1])
			for j := i + 1; j < len(lines); j++ {
				c := strings.TrimRight(lines[j], " \t")
				if c == "" || indent(c) == 0 {
					break
				}
				raw = append(raw, c)
			}
			break
		}
	}
	var forms []string
	for _, r := range raw {
		t := strings.TrimSpace(r)
		if t == "" {
			continue
		}
		if len(forms) == 0 || strings.HasPrefix(t, tool+" ") || t == tool || strings.HasPrefix(t, "sudo "+tool) {
			forms = append(forms, t)
		} else {
			forms[len(forms)-1] += " " + t
		}
	}
	return strings.Join(forms, "\n")
}

var argHeaders = map[string]bool{
	"arguments": true, "positional arguments": true, "positional": true,
}

// ScanArgs reads positional arguments from an Arguments block. Rows are a name
// cell, two or more spaces, then help. A name in [brackets] is optional, and
// so is one whose help gives a default or says optional.
func ScanArgs(text string) []manifest.Arg {
	var out []manifest.Arg
	in := false
	for _, ln := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		ln = strings.TrimRight(ln, " \t")
		if ln == "" {
			continue
		}
		if indent(ln) == 0 {
			h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ln), ":"))
			in = argHeaders[h]
			continue
		}
		if !in || indent(ln) > 6 {
			continue
		}
		t := strings.TrimSpace(ln)
		cell, help := t, ""
		if loc := gapRE.FindStringIndex(t); loc != nil {
			cell, help = t[:loc[0]], strings.TrimSpace(t[loc[1]:])
		}
		if strings.HasPrefix(cell, "-") {
			continue
		}
		a := manifest.Arg{Help: collapse(help), Variadic: strings.Contains(cell, "...")}
		name := strings.Trim(strings.ReplaceAll(cell, "...", ""), "<>[] ")
		a.Name = name
		lh := strings.ToLower(help)
		a.Required = !strings.HasPrefix(cell, "[") && !strings.Contains(lh, "default") && !strings.Contains(lh, "optional")
		a.Kind = argKindFor(name)
		out = append(out, a)
	}
	return out
}

func argKindFor(name string) string {
	switch strings.ToUpper(name) {
	case "DIR", "PATH", "FILE", "INPUT", "OUTPUT":
		return "path"
	case "HOST", "TARGET":
		return "host"
	case "PID":
		return "pid"
	}
	return "string"
}
