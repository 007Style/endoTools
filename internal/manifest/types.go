// Package manifest defines the endoTools manifest (schema 1): the single file
// that drives the menu, the forms, the installer and the updater.
package manifest

// SchemaVersion is the highest schema this build understands.
const SchemaVersion = 1

// Tagline is the required closing line for READMEs, release notes and --version.
const Tagline = "From the minds of IBM Bob & Daneyand"

// Manifest is the whole file.
type Manifest struct {
	Schema     int      `json:"schema"`
	Bundle     string   `json:"bundle"`
	Generated  string   `json:"generated,omitempty"`
	Categories []string `json:"categories"`
	Tools      []Tool   `json:"tools"`
}

// Tool is one entry. See design section 2.2.
type Tool struct {
	Name          string            `json:"name"`
	Title         string            `json:"title"`
	Category      string            `json:"category"`
	Emoji         string            `json:"emoji,omitempty"`
	Summary       string            `json:"summary"`
	Description   string            `json:"description,omitempty"`
	Lang          string            `json:"lang"`
	Kind          string            `json:"kind"`
	Repo          string            `json:"repo"`
	Homepage      string            `json:"homepage,omitempty"`
	Version       string            `json:"version"`
	Platforms     map[string]string `json:"platforms"`
	PlatformNotes map[string]string `json:"platform_notes,omitempty"`
	Install       Install           `json:"install"`
	Usage         string            `json:"usage"`
	Flags         []Flag            `json:"flags"`
	Args          []Arg             `json:"args,omitempty"`
	Modes         []Mode            `json:"modes,omitempty"`
	Examples      []Example         `json:"examples,omitempty"`
	Traits        *Traits           `json:"traits,omitempty"`
	Health        []string          `json:"health,omitempty"`
	SeeAlso       []string          `json:"see_also,omitempty"`
	Notes         string            `json:"notes,omitempty"`
}

// Install says how one tool is fetched. See design section 2.3.
type Install struct {
	Kind      string            `json:"kind"`
	Asset     string            `json:"asset,omitempty"`
	AssetByOS map[string]string `json:"asset_by_os,omitempty"`
	Tag       string            `json:"tag,omitempty"`
	Checksums string            `json:"checksums,omitempty"`
	Targets   []string          `json:"targets,omitempty"`
	Exclude   []string          `json:"exclude,omitempty"`
	Bins      []Bin             `json:"bins,omitempty"`
	OSNames   map[string]string `json:"os_names,omitempty"`
	ArchNames map[string]string `json:"arch_names,omitempty"`
	App       string            `json:"app,omitempty"`
	Package   string            `json:"package,omitempty"`
	Python    string            `json:"python,omitempty"`
	MinMacOS  string            `json:"min_macos,omitempty"`
}

// Bin is one command a tool puts on the PATH.
type Bin struct {
	Path string `json:"path,omitempty"`
	Name string `json:"name"`
}

// Flag is one option. See design section 2.4.
type Flag struct {
	Flag       string   `json:"flag"`
	Aliases    []string `json:"aliases,omitempty"`
	Kind       string   `json:"kind"`
	Arg        string   `json:"arg,omitempty"`
	Help       string   `json:"help,omitempty"`
	Default    string   `json:"default,omitempty"`
	Choices    []string `json:"choices,omitempty"`
	OS         []string `json:"os,omitempty"`
	Min        *int     `json:"min,omitempty"`
	Max        *int     `json:"max,omitempty"`
	Repeatable bool     `json:"repeatable,omitempty"`
	Multi      bool     `json:"multi,omitempty"`
	Requires   []string `json:"requires,omitempty"`
	Conflicts  []string `json:"conflicts,omitempty"`
	Hidden     bool     `json:"hidden,omitempty"`
	// Secret marks a value that must be masked in the form, never written to
	// history.log, and left blank by default (design section 2.4).
	Secret bool `json:"secret,omitempty"`
}

// Arg is a positional argument. See design section 2.5.
type Arg struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Required bool   `json:"required,omitempty"`
	Variadic bool   `json:"variadic,omitempty"`
	Help     string `json:"help,omitempty"`
}

// Mode is one usage form of a tool that has several.
type Mode struct {
	Name  string   `json:"name"`
	Title string   `json:"title"`
	Flags []string `json:"flags"`
	Args  []string `json:"args"`
	// Fixed are bool flags always passed in this mode (lscert -l). They are not
	// shown as form rows.
	Fixed []string `json:"fixed,omitempty"`
	// Required are flags the mode cannot run without (lsdns -f FILE).
	Required []string `json:"required,omitempty"`
	// Bin names which of install.bins this mode runs. Default: the first.
	Bin  string `json:"bin,omitempty"`
	Sudo bool   `json:"sudo,omitempty"`
}

// Example is a runnable scenario fill-in. Argv is always present: an empty
// array means "run the tool with no arguments". Advice with no command lives in
// Tool.Notes, never here.
type Example struct {
	Title string   `json:"title"`
	Argv  []string `json:"argv"`
	Sudo  bool     `json:"sudo,omitempty"`
	Note  string   `json:"note,omitempty"`
}

// Traits are hand-written safety facts. A wrong readonly badge is worse than none.
type Traits struct {
	ReadOnly                bool `json:"readonly,omitempty"`
	NeedsSudo               bool `json:"needs_sudo,omitempty"`
	LongRunning             bool `json:"long_running,omitempty"`
	Destructive             bool `json:"destructive,omitempty"`
	ExitNonzeroMeansFinding bool `json:"exit_nonzero_means_finding,omitempty"`
}

// Install kinds.
const (
	KindArchive = "archive"
	KindBare    = "bare"
	KindWheel   = "wheel"
	KindDMG     = "dmg"
	KindApp     = "app"
)

// Platform levels.
const (
	Full    = "full"
	Partial = "partial"
	None    = "none"
)

// OSes lists the operating systems the manifest knows, in display order.
var OSes = []string{"macos", "linux", "windows"}

// Find returns the tool with the given name, or nil.
func (m *Manifest) Find(name string) *Tool {
	for i := range m.Tools {
		if m.Tools[i].Name == name {
			return &m.Tools[i]
		}
	}
	return nil
}

// FlagByToken finds a flag by its primary token or any alias.
func (t *Tool) FlagByToken(tok string) *Flag {
	for i := range t.Flags {
		f := &t.Flags[i]
		if f.Flag == tok {
			return f
		}
		for _, a := range f.Aliases {
			if a == tok {
				return f
			}
		}
	}
	return nil
}
