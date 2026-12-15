package tui

import (
	"context"
	"time"

	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
)

// Backend is everything the menu needs from outside itself. The real one lives
// in cmd/endy and calls the engine. Tests supply a fake. Nothing in this
// package opens a file, a socket or a process (design section 5).
type Backend interface {
	Manifest() *manifest.Manifest
	Target() platform.Target
	// Version is the endy version, shown in the title bar.
	Version() string
	Host() string
	Now() time.Time
	State() (*state.State, error)
	Config() state.Config

	// Install installs or upgrades a tool to the manifest version.
	Install(ctx context.Context, t *manifest.Tool, progress func(install.Event)) error
	Remove(t *manifest.Tool) error
	Rollback(t *manifest.Tool) error
	SetPin(name string, pinned bool) error
	SetFavourite(name string, fav bool) error
	SaveTheme(name string) error

	// Help returns the tool's own -h output.
	Help(ctx context.Context, t *manifest.Tool) (string, error)
	// Open shows a URL in the user's browser.
	Open(url string) error
	// CheckRun says whether t can be launched now, with a reason when not.
	CheckRun(t *manifest.Tool) error
	// Copy puts text on the clipboard.
	Copy(text string) error
}

// Run is what the menu hands back when the user chooses to run something.
// main resolves it, records history and starts the process (design section 7).
type Run struct {
	Tool string
	Args []string
	Sudo bool
	// Mode is the form's mode, and Bin the command that mode runs. Bin is ""
	// for the tool's first command.
	Mode string
	Bin  string
}
