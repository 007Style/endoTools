package state

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is config.toml (design section 4.2).
type Config struct {
	Theme            string   `toml:"theme"`
	Prefix           string   `toml:"prefix"`
	UpdateThreshold  int      `toml:"update_threshold"`
	RememberFlags    bool     `toml:"remember_flags"`
	Stay             bool     `toml:"stay"`
	Splash           bool     `toml:"splash"`
	UpdateCheckHours int      `toml:"update_check_hours"`
	Widgets          []string `toml:"widgets"`
	AllowRepoOwners  []string `toml:"allow_repo_owners"`
	// Unknown lists keys the file has that endy does not know. doctor reports
	// them. They are never an error.
	Unknown []string `toml:"-"`
}

// Themes endy ships.
var Themes = []string{"dark", "light", "solarized", "dosblue", "matrix", "amber"}

// DefaultConfig is what a fresh install uses.
func DefaultConfig() Config {
	return Config{Theme: "dark", Prefix: "~/.endotools", UpdateThreshold: 1,
		RememberFlags: true, Splash: true, UpdateCheckHours: 6,
		Widgets: []string{"clock", "gauges", "spark", "disks", "health", "totd", "updates", "recents", "favs", "tip"}}
}

// LoadConfig reads config.toml over the defaults. A missing file gives the
// defaults. Unknown keys are collected, not rejected.
func (h *Home) LoadConfig() (Config, error) {
	c := DefaultConfig()
	b, err := os.ReadFile(h.ConfigPath())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	md, err := toml.Decode(string(b), &c)
	if err != nil {
		return DefaultConfig(), fmt.Errorf("%s: %w", h.ConfigPath(), err)
	}
	for _, k := range md.Undecoded() {
		c.Unknown = append(c.Unknown, k.String())
	}
	if !contains(Themes, c.Theme) {
		c.Unknown = append(c.Unknown, "theme="+c.Theme+" (not one of "+strings.Join(Themes, ", ")+")")
		c.Theme = "dark"
	}
	if c.UpdateCheckHours < 1 {
		c.UpdateCheckHours = 6
	}
	return c, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

var themeLine = regexp.MustCompile(`(?m)^[ \t]*theme[ \t]*=.*$`)

// SaveTheme sets theme in config.toml and leaves every other line, comment and
// key as it was. A missing file is created.
func (h *Home) SaveTheme(name string) error {
	if !contains(Themes, name) {
		return fmt.Errorf("unknown theme %q", name)
	}
	line := fmt.Sprintf("theme = %q", name)
	b, err := os.ReadFile(h.ConfigPath())
	switch {
	case os.IsNotExist(err):
		b = []byte(line + "\n")
	case err != nil:
		return err
	case themeLine.Match(b):
		b = themeLine.ReplaceAllLiteral(b, []byte(line))
	default:
		b = append([]byte(line+"\n"), b...)
	}
	return WriteFileAtomic(h.ConfigPath(), b, 0o644)
}
