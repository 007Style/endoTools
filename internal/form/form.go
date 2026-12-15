// Package form turns a tool's manifest entry into a fillable form and the
// form's values into a command line (design sections 2.4 to 2.7 and 8.3).
//
// It does no I/O. The menu draws it, the plain menu asks its questions, and
// both get the same validation, preview and argv from here, so the two can
// never disagree about what will run.
package form

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// Values holds what the user typed, keyed by Field.Key. A bool is "true" or
// absent. A value that takes several items is one string, split like a shell
// line (see Split).
type Values map[string]string

// Field is one row of the form.
type Field struct {
	Key      string // the flag's primary token, or the positional's name
	Label    string // what the row is called: "-full" or "HOST"
	Arg      string // placeholder for the value: "PCT". Empty for a bool.
	Kind     string // a manifest kind: bool, int, port, pid, duration, enum, path, ...
	Help     string
	Default  string // shown as a placeholder, never pre-filled
	Choices  []string
	Required bool
	Secret   bool
	Multi    bool // takes several items
	Repeat   bool // several items are passed as the flag repeated for each
	IsArg    bool // a positional rather than a flag
	Variadic bool
	Min, Max *int

	flag *manifest.Flag
}

// IsBool says whether the row is a checkbox.
func (f Field) IsBool() bool { return !f.IsArg && f.Kind == "bool" }

// Spec is the form for one tool in one mode.
type Spec struct {
	Tool   *manifest.Tool
	Mode   *manifest.Mode // nil when the tool has no modes
	OS     string
	Fields []Field

	byToken map[string]int // flag token or alias -> index in Fields
}

// New builds the form for t. mode "" means the first mode, or no mode at all
// for a tool that has none. goos is a manifest OS name; a flag that lists
// other systems only is left out.
func New(t *manifest.Tool, mode, goos string) (*Spec, error) {
	s := &Spec{Tool: t, OS: goos, byToken: map[string]int{}}
	if len(t.Modes) > 0 {
		s.Mode = &t.Modes[0]
		if mode != "" {
			s.Mode = nil
			for i := range t.Modes {
				if t.Modes[i].Name == mode {
					s.Mode = &t.Modes[i]
				}
			}
			if s.Mode == nil {
				return nil, fmt.Errorf("%s has no mode %q", t.Name, mode)
			}
		}
	} else if mode != "" {
		return nil, fmt.Errorf("%s has no modes", t.Name)
	}

	listed := func(f *manifest.Flag) bool {
		if s.Mode == nil {
			return true
		}
		for _, tok := range s.Mode.Flags {
			if t.FlagByToken(tok) == f {
				return true
			}
		}
		return false
	}
	required := func(f *manifest.Flag) bool {
		if s.Mode == nil {
			return false
		}
		for _, tok := range s.Mode.Required {
			if t.FlagByToken(tok) == f {
				return true
			}
		}
		return false
	}
	var bools, vals []Field
	for i := range t.Flags {
		f := &t.Flags[i]
		if f.Hidden || !listed(f) || (len(f.OS) > 0 && !contains(f.OS, goos)) {
			continue
		}
		fd := Field{Key: f.Flag, Label: f.Flag, Arg: f.Arg, Kind: f.Kind, Help: f.Help, Default: f.Default,
			Choices: f.Choices, Required: required(f), Secret: f.Secret, Multi: f.Multi || f.Repeatable,
			Repeat: f.Repeatable, Min: f.Min, Max: f.Max, flag: f}
		if fd.Arg == "" && f.Kind != "bool" {
			fd.Arg = strings.ToUpper(f.Kind)
		}
		if f.Kind == "bool" {
			bools = append(bools, fd)
		} else {
			vals = append(vals, fd)
		}
	}
	s.Fields = append(bools, vals...)

	addArg := func(a manifest.Arg) {
		s.Fields = append(s.Fields, Field{Key: a.Name, Label: a.Name, Arg: a.Name, Kind: a.Kind, Help: a.Help,
			Required: a.Required, Multi: a.Variadic, Variadic: a.Variadic, IsArg: true})
	}
	if s.Mode == nil {
		for _, a := range t.Args {
			addArg(a)
		}
	} else {
		for _, name := range s.Mode.Args {
			for _, a := range t.Args {
				if a.Name == name {
					addArg(a)
				}
			}
		}
	}

	for i, fd := range s.Fields {
		if fd.IsArg {
			continue
		}
		s.byToken[fd.Key] = i
		for _, al := range fd.flag.Aliases {
			s.byToken[al] = i
		}
	}
	return s, nil
}

// ModeName is the mode's name, or "" when the tool has none.
func (s *Spec) ModeName() string {
	if s.Mode == nil {
		return ""
	}
	return s.Mode.Name
}

// Bin is the command this form runs. A mode may name one of several commands
// the tool installs (qcrypt: qencrypt or qdecrypt).
func (s *Spec) Bin() string {
	if s.Mode != nil && s.Mode.Bin != "" {
		return s.Mode.Bin
	}
	if len(s.Tool.Install.Bins) > 0 {
		return s.Tool.Install.Bins[0].Name
	}
	return s.Tool.Name
}

// NeedsSudo says whether the tool, or this mode of it, must run as root.
func (s *Spec) NeedsSudo() bool {
	return (s.Tool.Traits != nil && s.Tool.Traits.NeedsSudo) || (s.Mode != nil && s.Mode.Sudo)
}

// Destructive says whether the run should be confirmed.
func (s *Spec) Destructive() bool { return s.Tool.Traits != nil && s.Tool.Traits.Destructive }

// Index returns the row for a flag token (an alias works) or a positional's
// name, or -1.
func (s *Spec) Index(key string) int {
	if i, ok := s.byToken[key]; ok {
		return i
	}
	for i, f := range s.Fields {
		if f.IsArg && f.Key == key {
			return i
		}
	}
	return -1
}

// Carry keeps what still applies when the user switches mode.
func (s *Spec) Carry(v Values) Values {
	out := Values{}
	for _, f := range s.Fields {
		if x, ok := v[f.Key]; ok {
			out[f.Key] = x
		}
	}
	return out
}

// ── building the command ───────────────────────────────────────────────

func (f Field) isSet(v Values) bool {
	if f.IsBool() {
		return v[f.Key] == "true"
	}
	return strings.TrimSpace(v[f.Key]) != ""
}

// items is a multi-value field's separate items. A bad quote gives the whole
// text as one item; Validate reports the quote.
func (f Field) items(v Values) []string {
	if !f.Multi {
		return []string{strings.TrimSpace(v[f.Key])}
	}
	out, err := Split(v[f.Key])
	if err != nil {
		return []string{strings.TrimSpace(v[f.Key])}
	}
	return out
}

// Argv is the argument list after the command name. secret holds the indexes
// of the values in it that must never be printed or logged.
//
// Order: the mode's fixed flags, then checked bools, then value flags in
// manifest order, then positionals (design section 8.3).
func (s *Spec) Argv(v Values) (args []string, secret []int) {
	if s.Mode != nil {
		args = append(args, s.Mode.Fixed...)
	}
	for _, f := range s.Fields {
		if f.IsArg || !f.IsBool() || !f.isSet(v) {
			continue
		}
		args = append(args, f.Key)
	}
	for _, f := range s.Fields {
		if f.IsArg || f.IsBool() || !f.isSet(v) {
			continue
		}
		items := f.items(v)
		put := func(x string) {
			if f.Secret {
				secret = append(secret, len(args))
			}
			args = append(args, x)
		}
		if f.Repeat {
			for _, it := range items {
				args = append(args, f.Key)
				put(it)
			}
			continue
		}
		args = append(args, f.Key)
		for _, it := range items {
			put(it)
		}
	}
	for _, f := range s.Fields {
		if !f.IsArg || !f.isSet(v) {
			continue
		}
		args = append(args, f.items(v)...)
	}
	return args, secret
}

// Preview is the command as the user could type it, quoted for a shell, with
// secrets masked. sudo puts "sudo" in front.
func (s *Spec) Preview(v Values, sudo bool) string {
	args, secret := s.Argv(v)
	return Line(s.Bin(), args, secret, sudo)
}

// Line renders a command. Masked values are not quoted.
func Line(bin string, args []string, secret []int, sudo bool) string {
	hide := map[int]bool{}
	for _, i := range secret {
		hide[i] = true
	}
	var parts []string
	if sudo {
		parts = append(parts, "sudo")
	}
	parts = append(parts, state.Quote(bin))
	for i, a := range args {
		if hide[i] {
			parts = append(parts, state.Mask)
		} else {
			parts = append(parts, state.Quote(a))
		}
	}
	return strings.Join(parts, " ")
}

// ── checking the values ────────────────────────────────────────────────

// FieldError is one problem, tied to the row that caused it.
type FieldError struct {
	Key   string
	Label string
	Msg   string
}

func (e FieldError) Error() string { return e.Label + ": " + e.Msg }

var durRE = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h|d|w)?)+$`)

// Validate returns every problem, in row order. An empty result means the
// command can run.
func (s *Spec) Validate(v Values) []FieldError {
	var out []FieldError
	bad := func(f Field, format string, a ...any) {
		out = append(out, FieldError{Key: f.Key, Label: f.Label, Msg: fmt.Sprintf(format, a...)})
	}
	for _, f := range s.Fields {
		if f.IsBool() {
			continue
		}
		if !f.isSet(v) {
			if f.Required {
				bad(f, "required")
			}
			continue
		}
		if f.Multi {
			if _, err := Split(v[f.Key]); err != nil {
				bad(f, "%v", err)
				continue
			}
		}
		for _, it := range f.items(v) {
			if msg := checkValue(f, it); msg != "" {
				bad(f, "%s", msg)
				break
			}
		}
	}
	// Relations between flags. A mode's fixed flags count as set.
	isSet := func(tok string) bool {
		if s.Mode != nil {
			for _, fx := range s.Mode.Fixed {
				if s.Tool.FlagByToken(fx) == s.Tool.FlagByToken(tok) {
					return true
				}
			}
		}
		i, ok := s.byToken[tok]
		return ok && s.Fields[i].isSet(v)
	}
	for _, f := range s.Fields {
		if f.IsArg || !f.isSet(v) {
			continue
		}
		for _, r := range f.flag.Requires {
			if !isSet(r) {
				bad(f, "needs %s", r)
			}
		}
		for _, c := range f.flag.Conflicts {
			if isSet(c) {
				bad(f, "cannot be used with %s", c)
			}
		}
	}
	return out
}

func checkValue(f Field, x string) string {
	if strings.ContainsAny(x, "\n\r\x00") {
		return "must not contain a line break"
	}
	if f.IsArg && strings.HasPrefix(x, "-") {
		return fmt.Sprintf("%q starts with - and the tool would read it as an option", x)
	}
	atLeast := func(n int) string { return fmt.Sprintf("must be at least %d", n) }
	atMost := func(n int) string { return fmt.Sprintf("must be at most %d", n) }
	switch f.Kind {
	case "int":
		n, err := strconv.Atoi(x)
		if err != nil {
			return "must be a whole number"
		}
		if f.Min != nil && n < *f.Min {
			return atLeast(*f.Min)
		}
		if f.Max != nil && n > *f.Max {
			return atMost(*f.Max)
		}
	case "port":
		n, err := strconv.Atoi(x)
		lo, hi := 1, 65535
		if f.Min != nil {
			lo = *f.Min
		}
		if f.Max != nil {
			hi = *f.Max
		}
		if err != nil || n < lo || n > hi {
			return fmt.Sprintf("must be a port number, %d to %d", lo, hi)
		}
	case "pid":
		for _, p := range strings.Split(x, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err != nil || n < 1 {
				return "must be a process id (a positive number)"
			}
		}
	case "float":
		n, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return "must be a number"
		}
		if f.Min != nil && n < float64(*f.Min) {
			return atLeast(*f.Min)
		}
		if f.Max != nil && n > float64(*f.Max) {
			return atMost(*f.Max)
		}
	case "duration":
		if !durRE.MatchString(x) {
			return "must be a duration such as 30s, 5m, 2h or 1d"
		}
	case "enum":
		if !contains(f.Choices, x) {
			return "must be one of: " + strings.Join(f.Choices, ", ")
		}
	case "host":
		if strings.ContainsAny(x, " \t") {
			return "must not contain spaces"
		}
	}
	return ""
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
