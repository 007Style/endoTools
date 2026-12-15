package install

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/state"
)

// installApp handles the dmg and app kinds: the result is a .app in AppsDir,
// not a link in bin/. The download has already been verified.
func (e *Engine) installApp(ctx context.Context, t *manifest.Tool, st *state.State, dl string,
	emit func(Event), fail func(string, error) error) error {

	if err := os.MkdirAll(e.appsDir(), 0o755); err != nil {
		return fail("stage", err)
	}
	dest := filepath.Join(e.appsDir(), t.Install.App)
	if filepath.Base(t.Install.App) != t.Install.App || !strings.HasSuffix(t.Install.App, ".app") {
		return fail("stage", fmt.Errorf("install.app %q must be a plain .app name", t.Install.App))
	}

	// Build the new bundle next to the destination, then rename over it, so a
	// failed copy never leaves a half-written app where the old one was.
	next := dest + ".endy-new"
	os.RemoveAll(next)
	defer os.RemoveAll(next)

	switch t.Install.Kind {
	case manifest.KindDMG:
		emit(Event{Step: "extract", Msg: "mounting the disk image"})
		mnt, err := os.MkdirTemp(e.Home.Tmp(), "mnt-")
		if err != nil {
			return fail("extract", err)
		}
		defer os.RemoveAll(mnt)
		if out, err := e.Run(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-noverify", "-mountpoint", mnt, dl); err != nil {
			return fail("extract", fmt.Errorf("hdiutil attach: %w: %s", err, tail(out)))
		}
		// Detach even when the copy fails, so a failed install never leaves a volume mounted.
		defer func() {
			if out, err := e.Run(context.Background(), "hdiutil", "detach", mnt, "-quiet"); err != nil {
				e.Run(context.Background(), "hdiutil", "detach", mnt, "-force", "-quiet")
				_ = out
			}
		}()
		src := filepath.Join(mnt, t.Install.App)
		if _, err := os.Stat(src); err != nil {
			return fail("stage", fmt.Errorf("%s is not inside the disk image", t.Install.App))
		}
		emit(Event{Step: "stage", Msg: "copying " + t.Install.App})
		// ditto keeps resource forks, symlinks and code signatures intact. A plain copy would not.
		if out, err := e.Run(ctx, "ditto", src, next); err != nil {
			return fail("stage", fmt.Errorf("ditto: %w: %s", err, tail(out)))
		}
	case manifest.KindApp:
		emit(Event{Step: "extract", Msg: "unzipping"})
		tmp, err := os.MkdirTemp(e.Home.Tmp(), "app-")
		if err != nil {
			return fail("extract", err)
		}
		defer os.RemoveAll(tmp)
		if err := Extract(dl, tmp); err != nil {
			return fail("extract", err)
		}
		src := filepath.Join(tmp, t.Install.App)
		if _, err := os.Stat(src); err != nil {
			return fail("stage", fmt.Errorf("%s is not inside the download", t.Install.App))
		}
		emit(Event{Step: "stage"})
		if out, err := e.Run(ctx, "ditto", src, next); err != nil {
			return fail("stage", fmt.Errorf("ditto: %w: %s", err, tail(out)))
		}
	}

	emit(Event{Step: "link", Msg: "placing " + t.Install.App + " in " + e.appsDir()})
	// An app that is already running is not replaced under it silently: moving
	// the old bundle aside is reversible, deleting it is not.
	var aside string
	if _, err := os.Stat(dest); err == nil {
		aside = dest + ".endy-old"
		os.RemoveAll(aside)
		if err := os.Rename(dest, aside); err != nil {
			return fail("link", err)
		}
	}
	if err := os.Rename(next, dest); err != nil {
		if aside != "" {
			os.Rename(aside, dest)
		}
		return fail("link", err)
	}
	if aside != "" {
		os.RemoveAll(aside)
	}

	emit(Event{Step: "record"})
	st.Installed[t.Name] = state.Installed{Version: t.Version, InstalledAt: state.Stamp(), Verified: true,
		Bins: []string{t.Install.App}}
	if err := e.Home.Save(st); err != nil {
		return fail("record", err)
	}
	return nil
}

// ── remove, rollback, pin ──────────────────────────────────────────────

// ErrNotInstalled is returned for an operation on a tool that is not installed.
var ErrNotInstalled = fmt.Errorf("not installed")

// Remove deletes a tool's files, links and record. Apps are removed from the
// apps folder. Nothing outside the endy home or that folder is touched.
func (e *Engine) Remove(t *manifest.Tool) error {
	st, err := e.Home.Load()
	if err != nil {
		return err
	}
	rec, ok := st.Installed[t.Name]
	if !ok {
		return fmt.Errorf("%s: %w", t.Name, ErrNotInstalled)
	}
	switch t.Install.Kind {
	case manifest.KindDMG, manifest.KindApp:
		if err := os.RemoveAll(filepath.Join(e.appsDir(), t.Install.App)); err != nil {
			return err
		}
	default:
		for _, b := range rec.Bins {
			// Only remove a link that still points into this tool's own directory.
			l := filepath.Join(e.Home.Bin(), b)
			if tgt, err := os.Readlink(l); err == nil && strings.Contains(filepath.ToSlash(tgt), "tools/"+t.Name+"/") {
				os.Remove(l)
			}
		}
		if err := os.RemoveAll(e.Home.Tool(t.Name)); err != nil {
			return err
		}
	}
	delete(st.Installed, t.Name)
	return e.Home.Save(st)
}

// Rollback makes the previous version current again and swaps the two links,
// so a second rollback undoes the first.
func (e *Engine) Rollback(t *manifest.Tool) error {
	st, err := e.Home.Load()
	if err != nil {
		return err
	}
	rec, ok := st.Installed[t.Name]
	if !ok {
		return fmt.Errorf("%s: %w", t.Name, ErrNotInstalled)
	}
	prev := readLink(e.Home.Previous(t.Name))
	if prev == "" {
		return fmt.Errorf("%s has no previous version to roll back to", t.Name)
	}
	cur := readLink(e.Home.Current(t.Name))
	dir := e.Home.Version(t.Name, filepath.Base(prev))
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("previous version %s is gone from disk", filepath.Base(prev))
	}
	bins, rels, err := readBinMap(dir)
	if err != nil {
		return err
	}
	if err := swapLink(e.Home.Current(t.Name), filepath.Base(prev)); err != nil {
		return err
	}
	if err := e.linkBins(t.Name, bins, rels); err != nil {
		return err
	}
	if cur != "" {
		if err := swapLink(e.Home.Previous(t.Name), filepath.Base(cur)); err != nil {
			return err
		}
	}
	rec.Version = filepath.Base(prev)
	rec.Pinned = true // a rolled-back tool stays put until the user says otherwise
	st.Installed[t.Name] = rec
	return e.Home.Save(st)
}

// SetPin pins or unpins a tool. A pinned tool is skipped by upgrade.
func (e *Engine) SetPin(name string, pinned bool) error {
	st, err := e.Home.Load()
	if err != nil {
		return err
	}
	rec, ok := st.Installed[name]
	if !ok {
		return fmt.Errorf("%s: %w", name, ErrNotInstalled)
	}
	rec.Pinned = pinned
	st.Installed[name] = rec
	return e.Home.Save(st)
}
