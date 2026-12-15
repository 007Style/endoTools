package tui

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/007Style/endoTools/internal/form"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// ── scenarios ──────────────────────────────────────────────────────────

// ScenKind says where a scenario came from.
type ScenKind int

const (
	ScenExample ScenKind = iota
	ScenLast
	ScenCustom
)

// Scenario is one row of the detail screen's list. Choosing it opens the form.
type Scenario struct {
	Title string
	Argv  []string
	Sudo  bool
	Kind  ScenKind
	Mode  string // for ScenLast: the mode the arguments were for
}

// Scenarios is what the menu offers for a tool: the last run (when remembered
// and wanted), the tool's examples, then a blank form. An app has none; it
// just opens. The full menu and the plain menu both call this.
func Scenarios(t *manifest.Tool, st *state.State, remember bool) []Scenario {
	if t.Install.Kind == manifest.KindDMG || t.Install.Kind == manifest.KindApp {
		return nil
	}
	var out []Scenario
	if remember && st != nil {
		if mode, argv, ok := st.Last(t.Name); ok {
			out = append(out, Scenario{Title: "Last time", Argv: argv, Kind: ScenLast, Mode: mode})
		}
	}
	for _, e := range t.Examples {
		out = append(out, Scenario{Title: e.Title, Argv: e.Argv, Sudo: e.Sudo})
	}
	return append(out, Scenario{Title: "Choose the options yourself", Kind: ScenCustom})
}

func (m *Model) scenarios(t *manifest.Tool) []Scenario {
	return Scenarios(t, m.st, m.cfg.RememberFlags)
}

// Command is the scenario as the user would type it.
func (s Scenario) Command(t *manifest.Tool) string {
	if s.Kind == ScenCustom {
		return "form"
	}
	cmd := strings.TrimSpace(t.Name + " " + state.QuoteArgv(s.Argv))
	if s.Sudo {
		cmd = "sudo " + cmd
	}
	return cmd
}

// ── opening the form ───────────────────────────────────────────────────

// formState is the form on screen.
type formState struct {
	spec *form.Spec
	vals form.Values
	cur  int  // the focused row
	sudo bool // an example asked for sudo
}

// openScenario opens the form for a chosen scenario.
func (m *Model) openScenario(t *manifest.Tool, sc Scenario) {
	goos := m.tg.OS
	if sc.Kind == ScenCustom {
		if len(t.Modes) > 1 {
			m.modeI = 0
			m.push(scrMode)
			return
		}
		spec, _ := form.New(t, "", goos)
		m.pushForm(spec, form.Values{}, nil, false, "")
		return
	}
	var spec *form.Spec
	var vals form.Values
	var notes []string
	if sc.Kind == ScenLast && sc.Mode != "" {
		if s, err := form.New(t, sc.Mode, goos); err == nil {
			spec = s
			vals, notes = s.Seed(sc.Argv)
		}
	}
	if spec == nil {
		spec, vals, notes = form.Fit(t, sc.Argv, goos)
	}
	m.pushForm(spec, vals, notes, sc.Sudo, "")
}

// openFormFocus opens a blank form with one flag focused. Search uses it when
// a result matched on a flag (design section 8.3).
func (m *Model) openFormFocus(t *manifest.Tool, flag string) {
	mode := ""
	if len(t.Modes) > 0 {
		want := t.FlagByToken(flag)
		for _, md := range t.Modes {
			for _, f := range md.Flags {
				if want != nil && t.FlagByToken(f) == want && mode == "" {
					mode = md.Name
				}
			}
		}
	}
	spec, err := form.New(t, mode, m.tg.OS)
	if err != nil {
		return
	}
	m.pushForm(spec, form.Values{}, nil, false, flag)
}

func (m *Model) pushForm(spec *form.Spec, vals form.Values, notes []string, sudo bool, focus string) {
	fm := &formState{spec: spec, vals: vals, sudo: sudo}
	if i := spec.Index(focus); focus != "" && i >= 0 {
		fm.cur = i
	}
	m.fm = fm
	m.push(scrForm)
	if len(notes) > 0 {
		m.note = "not filled in: " + strings.Join(notes, "; ")
	}
}

// ── mode picker ────────────────────────────────────────────────────────

func (m *Model) modeKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	t := m.det
	if t == nil {
		m.pop()
		return m, nil
	}
	switch k.String() {
	case "esc", "q", "backspace", "left":
		m.pop()
	case "up", "k":
		m.modeI = clamp(m.modeI-1, 0, len(t.Modes)-1)
	case "down", "j":
		m.modeI = clamp(m.modeI+1, 0, len(t.Modes)-1)
	case "enter":
		spec, err := form.New(t, t.Modes[clamp(m.modeI, 0, len(t.Modes)-1)].Name, m.tg.OS)
		if err != nil {
			m.note = err.Error()
			return m, nil
		}
		m.pushForm(spec, form.Values{}, nil, false, "")
	}
	return m, nil
}

func (m *Model) modeBody() []string {
	t := m.det
	th := m.th
	var out []string
	if t == nil {
		return out
	}
	out = append(out, th.row(th.blank(2)+th.txt(RoleBody, t.Name+" can be used in several ways. Choose one:"), m.w))
	out = append(out, th.row("", m.w))
	for i, md := range t.Modes {
		tail := md.Name
		if md.Sudo {
			tail += ", needs sudo"
		}
		line := th.rightAlign(th.txt(RoleBody, md.Title), th.txt(RoleDim, tail), m.w-6)
		if i == m.modeI {
			out = append(out, th.border("│")+th.txt(RoleSelect, " ▸ ")+th.txt(RoleSelect, th.fit(plain(line), m.w-6))+th.txt(RoleSelect, " ")+th.border("│"))
		} else {
			out = append(out, th.row(th.blank(3)+line, m.w))
		}
	}
	return out
}

// ── the form ───────────────────────────────────────────────────────────

func (m *Model) formSudo() bool { return m.fm.sudo || m.fm.spec.NeedsSudo() }

func (m *Model) focused() *form.Field {
	fm := m.fm
	if fm == nil || fm.cur >= len(fm.spec.Fields) {
		return nil
	}
	return &fm.spec.Fields[fm.cur]
}

func (m *Model) formKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	fm := m.fm
	if fm == nil {
		m.pop()
		return m, nil
	}
	n := len(fm.spec.Fields)
	f := m.focused()
	switch k.Type {
	case tea.KeyEsc:
		m.fm = nil
		m.pop()
	case tea.KeyEnter:
		return m, m.formSubmit()
	case tea.KeyUp, tea.KeyShiftTab:
		fm.cur = clamp(fm.cur-1, 0, n-1)
	case tea.KeyDown, tea.KeyTab:
		fm.cur = clamp(fm.cur+1, 0, n-1)
	case tea.KeyPgUp:
		fm.cur = clamp(fm.cur-5, 0, n-1)
	case tea.KeyPgDown:
		fm.cur = clamp(fm.cur+5, 0, n-1)
	case tea.KeyLeft:
		m.formCycle(-1)
	case tea.KeyRight:
		m.formCycle(1)
	case tea.KeyCtrlY:
		m.formCopy()
	case tea.KeyCtrlU:
		if f != nil && !f.IsBool() {
			delete(fm.vals, f.Key)
		}
	case tea.KeyBackspace:
		if f != nil && !f.IsBool() {
			if r := []rune(fm.vals[f.Key]); len(r) > 0 {
				fm.vals[f.Key] = string(r[:len(r)-1])
			}
		}
	case tea.KeySpace, tea.KeyRunes:
		if f == nil {
			return m, nil
		}
		if f.IsBool() {
			switch string(k.Runes) {
			case " ", "x":
				if fm.vals[f.Key] == "true" {
					delete(fm.vals, f.Key)
				} else {
					fm.vals[f.Key] = "true"
				}
			case "c":
				m.formCopy()
			}
			return m, nil
		}
		var add []rune
		for _, r := range k.Runes {
			if !unicode.IsControl(r) {
				add = append(add, r)
			}
		}
		fm.vals[f.Key] += string(add)
	}
	return m, nil
}

// formCycle steps an enum row through its choices; "unset" comes first.
func (m *Model) formCycle(dir int) {
	f := m.focused()
	if f == nil || f.Kind != "enum" {
		return
	}
	opts := append([]string{""}, f.Choices...)
	cur := 0
	for i, o := range opts {
		if o == m.fm.vals[f.Key] {
			cur = i
		}
	}
	next := (cur + dir + len(opts)) % len(opts)
	if opts[next] == "" {
		delete(m.fm.vals, f.Key)
	} else {
		m.fm.vals[f.Key] = opts[next]
	}
}

func (m *Model) formCopy() {
	fm := m.fm
	text := fm.spec.Preview(fm.vals, m.formSudo())
	if err := m.b.Copy(text); err != nil {
		m.note = "could not copy: " + err.Error()
		return
	}
	m.note = "copied: " + text
	if strings.Contains(text, state.Mask) {
		m.note += "  (secret values masked)"
	}
}

// formSubmit runs the command when the form is valid. A problem moves the
// cursor to its row and says what is wrong; nothing is run.
func (m *Model) formSubmit() tea.Cmd {
	fm := m.fm
	t := m.det
	if t == nil {
		return nil
	}
	if errs := fm.spec.Validate(fm.vals); len(errs) > 0 {
		if i := fm.spec.Index(errs[0].Key); i >= 0 {
			fm.cur = i
		}
		m.note = form.Describe(errs)
		return nil
	}
	args, _ := fm.spec.Argv(fm.vals)
	sudo := m.formSudo()
	r := Run{Tool: t.Name, Args: args, Sudo: sudo, Mode: fm.spec.ModeName(), Bin: fm.spec.Bin()}
	if sudo || fm.spec.Destructive() {
		m.ask("Run "+fm.spec.Preview(fm.vals, sudo)+"?", func() tea.Cmd { return m.startRun(t, r) })
		return nil
	}
	return m.startRun(t, r)
}

// ── drawing ────────────────────────────────────────────────────────────

func (m *Model) formTitle() string {
	if m.fm == nil || m.det == nil {
		return ""
	}
	t := m.det.Name + " ─ configure"
	if md := m.fm.spec.Mode; md != nil && len(m.det.Modes) > 1 {
		t = m.det.Name + " › " + md.Title
	}
	return t
}

func (m *Model) formKeys() string {
	f := m.focused()
	switch {
	case f == nil:
		return "Enter run  Esc back"
	case f.IsBool():
		return "↑↓ move  Space toggle  Enter run  c copy command  Esc back"
	case f.Kind == "enum":
		return "↑↓ move  ←→ choices  or type  Enter run  Ctrl+Y copy  Esc back"
	}
	return "↑↓ move  type to edit  Ctrl+U clear  Enter run  Ctrl+Y copy  Esc back"
}

const formBoxW = 16

func (m *Model) formBody() []string {
	fm := m.fm
	th := m.th
	if fm == nil {
		return nil
	}
	fields := fm.spec.Fields
	room := m.bodyH() - 5 // blank, two command lines, status, help
	lab := 4
	for _, f := range fields {
		lab = max(lab, min(len([]rune(f.Label)), 14))
	}
	var out []string
	if len(fields) == 0 {
		out = append(out, th.row(th.blank(2)+th.txt(RoleDim, "This tool has no options. Press Enter to run it."), m.w))
	}
	lo, hi := window(fm.cur, room, len(fields))
	for i := lo; i < hi; i++ {
		out = append(out, m.formRow(i, lab))
	}
	out = append(out, th.row("", m.w))

	// The command, wrapped onto two lines at most.
	sudo := m.formSudo()
	cmd := fm.spec.Preview(fm.vals, sudo)
	lines := wrap(cmd, m.w-16)
	if len(lines) == 0 {
		lines = []string{""}
	}
	out = append(out, th.row(th.blank(2)+th.txt(RoleDim, "Command   ")+th.txt(RoleBody, th.fit(lines[0], m.w-16)), m.w))
	if len(lines) > 1 {
		out = append(out, th.row(th.blank(12)+th.txt(RoleBody, strings.Join(lines[1:], " ")), m.w))
	}

	if errs := fm.spec.Validate(fm.vals); len(errs) == 0 {
		msg := "✔ valid"
		if sudo {
			msg += "   runs with sudo"
		}
		out = append(out, th.row(th.blank(2)+th.txt(RoleGood, msg), m.w))
	} else {
		out = append(out, th.row(th.blank(2)+th.txt(RoleBad, "✖ "+form.Describe(errs)), m.w))
	}
	out = append(out, th.row(th.blank(2)+th.txt(RoleDim, m.formHelp()), m.w))
	return out
}

// formHelp describes the focused row in full: its help, default and choices.
func (m *Model) formHelp() string {
	f := m.focused()
	if f == nil {
		return ""
	}
	s := f.Label
	if f.Help != "" {
		s += ": " + f.Help
	}
	if f.Default != "" && !strings.Contains(strings.ToLower(f.Help), "default") {
		s += " (default " + f.Default + ")"
	}
	if len(f.Choices) > 0 {
		s += "  [" + strings.Join(f.Choices, " | ") + "]"
	}
	if f.Multi {
		s += "  (several: separate with spaces, quote any that contain one)"
	}
	if f.Secret {
		s += "  (secret: masked, never saved or logged)"
	}
	return s
}

func (m *Model) formRow(i, lab int) string {
	fm := m.fm
	th := m.th
	f := fm.spec.Fields[i]
	sel := i == fm.cur
	label := padTo(f.Label, lab)
	help := f.Help
	if f.Default != "" && !strings.Contains(strings.ToLower(help), "default") {
		help += " (default " + f.Default + ")"
	}
	if f.IsBool() {
		box := "[ ]"
		if fm.vals[f.Key] == "true" {
			box = "[x]"
		}
		if sel {
			return m.selRow(" " + box + " " + label + "  " + help)
		}
		role := RoleDim
		if box == "[x]" {
			role = RoleGood
		}
		return th.row(th.blank(1)+th.txt(role, box)+th.blank(1)+th.txt(RoleBody, label)+th.blank(2)+th.txt(RoleDim, help), m.w)
	}
	val := fm.vals[f.Key]
	if f.Secret {
		val = strings.Repeat("•", len([]rune(val)))
	}
	if sel {
		val += "█"
	}
	r := []rune(val)
	if len(r) > formBoxW {
		r = r[len(r)-formBoxW:]
	}
	box := "[" + padTo(string(r), formBoxW) + "]"
	req := " "
	if f.Required {
		req = "*"
	}
	arg := ""
	if !f.IsArg {
		arg = f.Arg
	}
	arg = padTo(arg, 7)
	if sel {
		return m.selRow("  " + label + " " + box + req + " " + arg + " " + help)
	}
	role := RoleDim
	if fm.vals[f.Key] != "" {
		role = RoleAccent
	}
	return th.row(th.blank(2)+th.txt(RoleBody, label)+th.blank(1)+th.txt(role, box)+th.txt(RoleWarn, req)+th.blank(1)+
		th.txt(RoleDim, arg)+th.blank(1)+th.txt(RoleDim, help), m.w)
}

// selRow draws the focused row in the selection colours.
func (m *Model) selRow(s string) string {
	th := m.th
	return th.border("│") + th.txt(RoleSelect, th.fit(s, m.w-2)) + th.border("│")
}
