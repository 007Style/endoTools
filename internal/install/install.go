package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
)

// Event is one progress report. Step is one of the names in Steps.
type Event struct {
	Step        string
	Done, Total int64
	Msg         string
}

// Steps are the pipeline stage names, in order (design section 6.1). A failure
// message names the step it stopped at.
var Steps = []string{"resolve", "download", "verify", "extract", "stage", "link", "record"}

// StepError says which step failed.
type StepError struct {
	Step string
	Err  error
}

func (e *StepError) Error() string { return e.Step + ": " + e.Err.Error() }
func (e *StepError) Unwrap() error { return e.Err }

// ErrAlreadyInstalled is returned when the manifest version is already active.
var ErrAlreadyInstalled = errors.New("already installed at this version")

// ErrUnsupported means the tool has no build for this machine.
var ErrUnsupported = errors.New("no build for this platform")

// ErrNetwork marks a failure to reach GitHub, so a caller can exit with the
// network code (design section 11).
var ErrNetwork = errors.New("network error")

// Runner runs an external command. Tests replace it.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner is the real Runner.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// Engine installs into one Home for one Target.
type Engine struct {
	Home   *state.Home
	Src    Source
	Target platform.Target
	Run    Runner
	// AppsDir is where .app bundles go. Empty means ~/Applications.
	AppsDir string
}

// New returns an Engine for the machine endy is running on.
func New(h *state.Home, src Source) *Engine {
	return &Engine{Home: h, Src: src, Target: platform.Current(), Run: ExecRunner}
}

func (e *Engine) appsDir() string {
	if e.AppsDir != "" {
		return e.AppsDir
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Applications")
}

// Install fetches and activates the manifest's version of t. It never touches
// an installed version until the new one is fully staged (design 6.1).
func (e *Engine) Install(ctx context.Context, t *manifest.Tool, progress func(Event)) error {
	emit := func(ev Event) {
		if progress != nil {
			progress(ev)
		}
	}
	fail := func(step string, err error) error { return &StepError{Step: step, Err: err} }

	emit(Event{Step: "resolve"})
	if !t.Supports(e.Target) {
		return fail("resolve", fmt.Errorf("%w: %s on %s", ErrUnsupported, t.Name, e.Target))
	}
	st, err := e.Home.Load()
	if err != nil {
		return fail("resolve", err)
	}
	if cur, ok := st.Installed[t.Name]; ok && cur.Version == t.Version {
		return fail("resolve", fmt.Errorf("%s %s: %w", t.Name, t.Version, ErrAlreadyInstalled))
	}
	if t.Install.Kind == manifest.KindWheel {
		if err := e.checkPython(ctx, t.Install.Python); err != nil {
			return fail("resolve", err)
		}
	}
	asset := t.AssetName(e.Target)
	url := t.ReleaseURL(e.Target)
	if err := AllowedURL(t.Repo, url); err != nil {
		return fail("resolve", err)
	}
	rel, err := e.Src.Release(ctx, t.Repo, t.Tag())
	if err != nil {
		return fail("resolve", fmt.Errorf("%w: %v", ErrNetwork, err))
	}
	want, verified, err := e.expectedSum(ctx, t, rel, asset)
	if err != nil {
		return fail("resolve", err)
	}
	if !verified && (t.Install.Kind == manifest.KindDMG || t.Install.Kind == manifest.KindApp) {
		return fail("resolve", fmt.Errorf("%s has no checksum and %s installs require one", t.Name, t.Install.Kind))
	}

	work, err := os.MkdirTemp(e.Home.Tmp(), t.Name+"-")
	if err != nil {
		return fail("resolve", err)
	}
	defer os.RemoveAll(work)

	dl := filepath.Join(work, asset)
	emit(Event{Step: "download", Msg: asset})
	if err := e.Src.Download(ctx, url, dl, func(d, tot int64) { emit(Event{Step: "download", Done: d, Total: tot, Msg: asset}) }); err != nil {
		return fail("download", fmt.Errorf("%w: %v", ErrNetwork, err))
	}

	emit(Event{Step: "verify", Msg: asset})
	if verified {
		if err := Verify(dl, asset, want); err != nil {
			os.Remove(dl)
			return fail("verify", err)
		}
	} else {
		emit(Event{Step: "verify", Msg: "not verified: this release publishes no checksum"})
	}

	if t.Install.Kind == manifest.KindDMG || t.Install.Kind == manifest.KindApp {
		return e.installApp(ctx, t, st, dl, emit, fail)
	}

	final := e.Home.Version(t.Name, t.Version)
	stage := final + ".staging"
	if t.Install.Kind == manifest.KindWheel {
		// A venv records its own absolute path in its scripts, so it cannot be
		// built in a staging folder and renamed. It is built where it will live.
		stage = final
	}
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return fail("extract", err)
	}
	staged := false
	defer func() {
		if !staged {
			os.RemoveAll(stage)
		}
	}()

	bins := t.BinPaths(e.Target)
	emit(Event{Step: "extract"})
	var rels []string // each bin's path relative to the version directory
	switch t.Install.Kind {
	case manifest.KindArchive:
		if err := Extract(dl, stage); err != nil {
			return fail("extract", err)
		}
		for _, b := range bins {
			rels = append(rels, filepath.FromSlash(b.Path))
		}
	case manifest.KindBare:
		if err := copyFile(dl, filepath.Join(stage, bins[0].Name), 0o755); err != nil {
			return fail("extract", err)
		}
		rels = []string{bins[0].Name}
	case manifest.KindWheel:
		venv := filepath.Join(stage, "venv")
		if out, err := e.Run(ctx, "python3", "-m", "venv", venv); err != nil {
			return fail("extract", fmt.Errorf("creating the virtual environment: %w: %s", err, tail(out)))
		}
		emit(Event{Step: "extract", Msg: "pip install (dependencies come from PyPI)"})
		if out, err := e.Run(ctx, filepath.Join(venv, "bin", "pip"), "install", "--disable-pip-version-check", "--quiet", dl); err != nil {
			return fail("extract", fmt.Errorf("pip install: %w: %s", err, tail(out)))
		}
		for _, b := range bins {
			rels = append(rels, filepath.Join("venv", "bin", filepath.FromSlash(b.Path)))
		}
	}

	emit(Event{Step: "stage"})
	for _, r := range rels {
		p := filepath.Join(stage, r)
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			return fail("stage", fmt.Errorf("expected %s inside the download but it is not there", filepath.ToSlash(r)))
		}
		if err := os.Chmod(p, fi.Mode()|0o111); err != nil {
			return fail("stage", err)
		}
	}
	if err := writeBinMap(stage, bins, rels); err != nil {
		return fail("stage", err)
	}
	if stage != final {
		if err := os.RemoveAll(final); err != nil { // a leftover from an interrupted install
			return fail("stage", err)
		}
		if err := os.Rename(stage, final); err != nil {
			return fail("stage", err)
		}
	}
	staged = true

	emit(Event{Step: "link"})
	old := readLink(e.Home.Current(t.Name))
	if err := e.link(t.Name, t.Version, old, bins, rels); err != nil {
		return fail("link", err)
	}
	e.prune(t.Name, t.Version)

	emit(Event{Step: "record"})
	names := make([]string, len(bins))
	for i, b := range bins {
		names[i] = b.Name
	}
	prev := st.Installed[t.Name]
	st.Installed[t.Name] = state.Installed{Version: t.Version, Pinned: prev.Pinned,
		InstalledAt: state.Stamp(), Verified: verified, Bins: names}
	if err := e.Home.Save(st); err != nil {
		return fail("record", err)
	}
	return nil
}

// expectedSum finds the checksum to verify against. verified is false when the
// release publishes none.
func (e *Engine) expectedSum(ctx context.Context, t *manifest.Tool, rel *manifest.Release, asset string) (want string, verified bool, err error) {
	var a *manifest.Asset
	for i := range rel.Assets {
		if rel.Assets[i].Name == asset {
			a = &rel.Assets[i]
		}
	}
	if a == nil {
		return "", false, fmt.Errorf("asset %s is not in release %s of %s", asset, t.Tag(), t.Repo)
	}
	switch c := t.Install.Checksums; c {
	case "":
		return "", false, nil
	case "digest":
		d := strings.TrimPrefix(a.Digest, "sha256:")
		if d == "" {
			return "", false, fmt.Errorf("GitHub reports no digest for %s", asset)
		}
		return d, true, nil
	default:
		for _, s := range rel.Assets {
			if s.Name != c {
				continue
			}
			txt, err := e.Src.Text(ctx, s.URL)
			if err != nil {
				return "", false, fmt.Errorf("%w: reading %s: %v", ErrNetwork, c, err)
			}
			h, ok := manifest.ParseSums(txt)[asset]
			if !ok {
				return "", false, fmt.Errorf("%s does not list %s", c, asset)
			}
			return h, true, nil
		}
		return "", false, fmt.Errorf("checksum file %s is not in release %s", c, t.Tag())
	}
}

// binMapFile sits in each version folder and records where that version keeps
// its commands. The path can contain the version (lsx-1.0.0-darwin-arm64/lsx),
// so rollback needs it to relink.
const binMapFile = ".endy-bins.json"

type binEntry struct {
	Name string `json:"name"`
	Rel  string `json:"rel"`
}

func writeBinMap(dir string, bins []manifest.Bin, rels []string) error {
	m := make([]binEntry, len(bins))
	for i, b := range bins {
		m[i] = binEntry{b.Name, filepath.ToSlash(rels[i])}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, binMapFile), b, 0o644)
}

func readBinMap(dir string) ([]manifest.Bin, []string, error) {
	b, err := os.ReadFile(filepath.Join(dir, binMapFile))
	if err != nil {
		return nil, nil, fmt.Errorf("this version has no %s: %w", binMapFile, err)
	}
	var m []binEntry
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, nil, err
	}
	bins := make([]manifest.Bin, len(m))
	rels := make([]string, len(m))
	for i, e := range m {
		bins[i] = manifest.Bin{Name: e.Name}
		rels[i] = filepath.FromSlash(e.Rel)
	}
	return bins, rels, nil
}

// prune removes version folders other than current and previous, so disk use
// stays at two versions per tool.
func (e *Engine) prune(name, current string) {
	keep := map[string]bool{current: true, "current": true, "previous": true}
	if p := readLink(e.Home.Previous(name)); p != "" {
		keep[filepath.Base(p)] = true
	}
	ents, err := os.ReadDir(e.Home.Tool(name))
	if err != nil {
		return
	}
	for _, d := range ents {
		if !keep[d.Name()] {
			os.RemoveAll(filepath.Join(e.Home.Tool(name), d.Name()))
		}
	}
}

// link repoints previous, current and bin/<name> (design section 4). Each swap
// is a rename of a fresh symlink, so a reader never sees a missing link.
func (e *Engine) link(name, version, oldTarget string, bins []manifest.Bin, rels []string) error {
	if oldTarget != "" && filepath.Base(oldTarget) != version {
		if err := swapLink(e.Home.Previous(name), oldTarget); err != nil {
			return err
		}
	}
	if err := swapLink(e.Home.Current(name), version); err != nil {
		return err
	}
	return e.linkBins(name, bins, rels)
}

func (e *Engine) linkBins(name string, bins []manifest.Bin, rels []string) error {
	for i, b := range bins {
		target := filepath.Join("..", "tools", name, "current", rels[i])
		if err := swapLink(filepath.Join(e.Home.Bin(), b.Name), target); err != nil {
			return err
		}
	}
	return nil
}

// swapLink atomically points link at target.
func swapLink(link, target string) error {
	tmp := link + ".new"
	os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, link); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func readLink(p string) string {
	t, err := os.Readlink(p)
	if err != nil {
		return ""
	}
	return t
}

func copyFile(src, dst string, mode os.FileMode) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, mode)
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = "…" + s[len(s)-400:]
	}
	return s
}

var pyReq = regexp.MustCompile(`^>=\s*(\d+)\.(\d+)$`)

// checkPython confirms python3 meets a ">=3.10" style requirement before
// anything is downloaded.
func (e *Engine) checkPython(ctx context.Context, req string) error {
	return CheckPython(ctx, e.Run, req)
}

// CheckPython runs python3 through run and compares its version to req.
func CheckPython(ctx context.Context, run Runner, req string) error {
	m := pyReq.FindStringSubmatch(req)
	if m == nil {
		return fmt.Errorf("unsupported python requirement %q", req)
	}
	wantMaj, _ := strconv.Atoi(m[1])
	wantMin, _ := strconv.Atoi(m[2])
	out, err := run(ctx, "python3", "-c", "import sys;print('%d.%d'%sys.version_info[:2])")
	if err != nil {
		return fmt.Errorf("python3 is needed (%s) but was not found: %w", req, err)
	}
	maj, mi, ok := parseMajMin(strings.TrimSpace(string(out)))
	if !ok {
		return fmt.Errorf("could not read the python3 version from %q", strings.TrimSpace(string(out)))
	}
	if maj < wantMaj || (maj == wantMaj && mi < wantMin) {
		return fmt.Errorf("python %d.%d is installed but this tool needs %s", maj, mi, req)
	}
	return nil
}

func parseMajMin(s string) (int, int, bool) {
	a, b, ok := strings.Cut(s, ".")
	if !ok {
		return 0, 0, false
	}
	x, e1 := strconv.Atoi(a)
	y, e2 := strconv.Atoi(b)
	return x, y, e1 == nil && e2 == nil
}
