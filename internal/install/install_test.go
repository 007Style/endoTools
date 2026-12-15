package install

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
)

// ── fixtures ───────────────────────────────────────────────────────────

type entry struct {
	name string
	body string
	mode int64
	typ  byte // tar type flag; 0 means regular
	link string
}

func tarGz(t *testing.T, es ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range es {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			mode = 0o755
		}
		h := &tar.Header{Name: e.name, Mode: mode, Typeflag: typ, Linkname: e.link}
		if typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipOf(t *testing.T, es ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		mode := os.FileMode(0o755)
		if e.typ == tar.TypeSymlink {
			mode |= os.ModeSymlink
		}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	zw.Close()
	return buf.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// fakeSrc serves in-memory assets. It implements Source.
type fakeSrc struct {
	files     map[string][]byte // asset name -> bytes
	digests   map[string]string // asset name -> digest published (may be wrong on purpose)
	sums      string            // SHA256SUMS.txt body
	downloads int
}

func (f *fakeSrc) Release(_ context.Context, repo, tag string) (*manifest.Release, error) {
	r := &manifest.Release{Tag: tag}
	for n := range f.files {
		r.Assets = append(r.Assets, manifest.Asset{Name: n, Digest: "sha256:" + f.digests[n],
			URL: "https://github.com/" + repo + "/releases/download/" + tag + "/" + n})
	}
	if f.sums != "" {
		r.Assets = append(r.Assets, manifest.Asset{Name: "SHA256SUMS.txt",
			URL: "https://github.com/" + repo + "/releases/download/" + tag + "/SHA256SUMS.txt"})
	}
	return r, nil
}

func (f *fakeSrc) Text(_ context.Context, url string) (string, error) {
	if strings.HasSuffix(url, "SHA256SUMS.txt") {
		return f.sums, nil
	}
	return "", fmt.Errorf("no such text %s", url)
}

func (f *fakeSrc) Download(_ context.Context, url, dst string, progress func(int64, int64)) error {
	f.downloads++
	name := url[strings.LastIndex(url, "/")+1:]
	b, ok := f.files[name]
	if !ok {
		return fmt.Errorf("404 %s", url)
	}
	if progress != nil {
		progress(int64(len(b)), int64(len(b)))
	}
	return os.WriteFile(dst, b, 0o600)
}

var testTarget = platform.Target{OS: "macos", Arch: "arm64"}

func newEngine(t *testing.T, src *fakeSrc) (*Engine, *state.Home) {
	t.Helper()
	h, err := state.Open(filepath.Join(t.TempDir(), "home"))
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Home: h, Src: src, Target: testTarget, AppsDir: filepath.Join(t.TempDir(), "Apps"),
		Run: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("unexpected command") }}
	return e, h
}

func archiveTool(version string) *manifest.Tool {
	return &manifest.Tool{Name: "lsx", Version: version, Repo: "007Style/lsx",
		Platforms: map[string]string{"macos": "full"},
		Install: manifest.Install{Kind: manifest.KindArchive,
			Asset:     "lsx-{version}-{os}-{arch}.tar.gz",
			OSNames:   map[string]string{"macos": "darwin"},
			Checksums: "SHA256SUMS.txt",
			Bins:      []manifest.Bin{{Path: "{base}/lsx", Name: "lsx"}}}}
}

// archiveFor builds the asset the tool above expects, containing script as the binary.
func archiveFor(t *testing.T, version, script string) (string, []byte) {
	t.Helper()
	base := "lsx-" + version + "-darwin-arm64"
	return base + ".tar.gz", tarGz(t,
		entry{name: base + "/", typ: tar.TypeDir},
		entry{name: base + "/lsx", body: script},
		entry{name: base + "/README.md", body: "hi", mode: 0o644})
}

func srcFor(name string, b []byte) *fakeSrc {
	return &fakeSrc{files: map[string][]byte{name: b}, digests: map[string]string{name: sum(b)},
		sums: sum(b) + "  " + name + "\n"}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ── tests ──────────────────────────────────────────────────────────────

func TestInstallArchive(t *testing.T) {
	name, b := archiveFor(t, "1.0.0", "v1")
	e, h := newEngine(t, srcFor(name, b))
	var steps []string
	if err := e.Install(context.Background(), archiveTool("1.0.0"), func(ev Event) {
		if len(steps) == 0 || steps[len(steps)-1] != ev.Step {
			steps = append(steps, ev.Step)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(steps, ","); got != strings.Join(Steps[:1], ",")+",download,verify,extract,stage,link,record" {
		t.Errorf("steps = %s", got)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsx")); got != "v1" {
		t.Errorf("bin/lsx via symlink = %q", got)
	}
	fi, _ := os.Stat(filepath.Join(h.Bin(), "lsx"))
	if fi.Mode()&0o111 == 0 {
		t.Error("binary is not executable")
	}
	st, _ := h.Load()
	rec := st.Installed["lsx"]
	if rec.Version != "1.0.0" || !rec.Verified || len(rec.Bins) != 1 || rec.Bins[0] != "lsx" {
		t.Errorf("record = %+v", rec)
	}
	if _, err := os.Lstat(h.Previous("lsx")); err == nil {
		t.Error("a first install must not create a previous link")
	}
}

func TestInstallAlreadyInstalled(t *testing.T) {
	name, b := archiveFor(t, "1.0.0", "v1")
	src := srcFor(name, b)
	e, _ := newEngine(t, src)
	if err := e.Install(context.Background(), archiveTool("1.0.0"), nil); err != nil {
		t.Fatal(err)
	}
	n := src.downloads
	err := e.Install(context.Background(), archiveTool("1.0.0"), nil)
	if !errors.Is(err, ErrAlreadyInstalled) {
		t.Fatalf("err = %v", err)
	}
	if src.downloads != n {
		t.Error("a repeat install must not download again")
	}
}

func TestInstallUnsupportedPlatform(t *testing.T) {
	e, _ := newEngine(t, &fakeSrc{})
	e.Target = platform.Target{OS: "linux", Arch: "amd64"}
	err := e.Install(context.Background(), archiveTool("1.0.0"), nil)
	var se *StepError
	if !errors.Is(err, ErrUnsupported) || !errors.As(err, &se) || se.Step != "resolve" {
		t.Fatalf("err = %v", err)
	}
}

// The design's required test: a bad download must leave the old install alone
// and say which step failed.
func TestCorruptedDownloadLeavesOldVersionUntouched(t *testing.T) {
	n1, b1 := archiveFor(t, "1.0.0", "v1")
	e, h := newEngine(t, srcFor(n1, b1))
	if err := e.Install(context.Background(), archiveTool("1.0.0"), nil); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(h.Tool("lsx"))

	n2, b2 := archiveFor(t, "1.1.0", "v2")
	bad := srcFor(n2, b2)
	bad.files[n2] = append([]byte("corrupt"), b2...) // bytes no longer match the published sum
	e.Src = bad
	err := e.Install(context.Background(), archiveTool("1.1.0"), nil)
	var se *StepError
	var cs ErrChecksum
	if !errors.As(err, &se) || se.Step != "verify" || !errors.As(err, &cs) {
		t.Fatalf("want a verify ErrChecksum, got %v", err)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsx")); got != "v1" {
		t.Errorf("old binary changed: %q", got)
	}
	st, _ := h.Load()
	if st.Installed["lsx"].Version != "1.0.0" {
		t.Errorf("state moved to %s", st.Installed["lsx"].Version)
	}
	after, _ := os.ReadDir(h.Tool("lsx"))
	if len(before) != len(after) {
		t.Errorf("tool dir changed: %d entries before, %d after", len(before), len(after))
	}
	if left, _ := os.ReadDir(h.Tmp()); len(left) != 0 {
		t.Errorf("temp files left behind: %d", len(left))
	}
}

func TestUpgradeSetsPreviousAndRollbackSwaps(t *testing.T) {
	n1, b1 := archiveFor(t, "1.0.0", "v1")
	e, h := newEngine(t, srcFor(n1, b1))
	ctx := context.Background()
	if err := e.Install(ctx, archiveTool("1.0.0"), nil); err != nil {
		t.Fatal(err)
	}
	n2, b2 := archiveFor(t, "1.1.0", "v2")
	e.Src = srcFor(n2, b2)
	if err := e.Install(ctx, archiveTool("1.1.0"), nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsx")); got != "v2" {
		t.Fatalf("after upgrade: %q", got)
	}
	if readLink(h.Previous("lsx")) != "1.0.0" {
		t.Fatalf("previous = %q", readLink(h.Previous("lsx")))
	}

	tool := archiveTool("1.1.0")
	if err := e.Rollback(tool); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsx")); got != "v1" {
		t.Errorf("after rollback: %q", got)
	}
	st, _ := h.Load()
	if r := st.Installed["lsx"]; r.Version != "1.0.0" || !r.Pinned {
		t.Errorf("record after rollback = %+v", r)
	}
	// A second rollback undoes the first.
	if err := e.Rollback(tool); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsx")); got != "v2" {
		t.Errorf("after second rollback: %q", got)
	}
}

func TestPruneKeepsTwoVersions(t *testing.T) {
	e, h := newEngine(t, nil)
	ctx := context.Background()
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		n, b := archiveFor(t, v, "v"+v)
		e.Src = srcFor(n, b)
		if err := e.Install(ctx, archiveTool(v), nil); err != nil {
			t.Fatal(err)
		}
	}
	ents, _ := os.ReadDir(h.Tool("lsx"))
	var got []string
	for _, d := range ents {
		got = append(got, d.Name())
	}
	if strings.Join(got, ",") != "1.1.0,1.2.0,current,previous" {
		t.Errorf("tool dir = %v", got)
	}
}

func TestRollbackWithoutPrevious(t *testing.T) {
	n, b := archiveFor(t, "1.0.0", "v1")
	e, _ := newEngine(t, srcFor(n, b))
	if err := e.Install(context.Background(), archiveTool("1.0.0"), nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Rollback(archiveTool("1.0.0")); err == nil || !strings.Contains(err.Error(), "no previous") {
		t.Errorf("err = %v", err)
	}
}

func TestRemoveAndPin(t *testing.T) {
	n, b := archiveFor(t, "1.0.0", "v1")
	e, h := newEngine(t, srcFor(n, b))
	ctx := context.Background()
	tool := archiveTool("1.0.0")
	if err := e.Remove(tool); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("remove of absent tool: %v", err)
	}
	if err := e.Install(ctx, tool, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.SetPin("lsx", true); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.Load(); !st.Installed["lsx"].Pinned {
		t.Error("pin not recorded")
	}
	if err := e.Remove(tool); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(h.Bin(), "lsx")); err == nil {
		t.Error("bin link survived remove")
	}
	if _, err := os.Stat(h.Tool("lsx")); err == nil {
		t.Error("tool dir survived remove")
	}
	if st, _ := h.Load(); len(st.Installed) != 0 {
		t.Errorf("state = %+v", st.Installed)
	}
}

func TestRemoveLeavesForeignLink(t *testing.T) {
	n, b := archiveFor(t, "1.0.0", "v1")
	e, h := newEngine(t, srcFor(n, b))
	tool := archiveTool("1.0.0")
	if err := e.Install(context.Background(), tool, nil); err != nil {
		t.Fatal(err)
	}
	// The user repointed bin/lsx at their own build.
	if err := swapLink(filepath.Join(h.Bin(), "lsx"), "/usr/bin/true"); err != nil {
		t.Fatal(err)
	}
	if err := e.Remove(tool); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(h.Bin(), "lsx")); err != nil {
		t.Error("remove deleted a link it did not own")
	}
}

func TestInstallBare(t *testing.T) {
	tool := &manifest.Tool{Name: "lsfd", Version: "1.0.0", Repo: "007Style/lsfd",
		Platforms: map[string]string{"macos": "full"},
		Install: manifest.Install{Kind: manifest.KindBare, Asset: "lsfd", Checksums: "digest",
			Bins: []manifest.Bin{{Name: "lsfd"}}}}
	b := []byte("#!/bin/sh\necho hi\n")
	e, h := newEngine(t, srcFor("lsfd", b))
	if err := e.Install(context.Background(), tool, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(h.Bin(), "lsfd")); got != string(b) {
		t.Errorf("content = %q", got)
	}
	fi, _ := os.Stat(filepath.Join(h.Bin(), "lsfd"))
	if fi.Mode()&0o111 == 0 {
		t.Error("bare binary is not executable")
	}
}

func TestInstallNoChecksumIsLabelled(t *testing.T) {
	tool := &manifest.Tool{Name: "lsfd", Version: "1.0.0", Repo: "007Style/lsfd",
		Platforms: map[string]string{"macos": "full"},
		Install: manifest.Install{Kind: manifest.KindBare, Asset: "lsfd",
			Bins: []manifest.Bin{{Name: "lsfd"}}}}
	e, h := newEngine(t, srcFor("lsfd", []byte("x")))
	var msgs []string
	if err := e.Install(context.Background(), tool, func(ev Event) { msgs = append(msgs, ev.Msg) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(msgs, "|"), "not verified") {
		t.Errorf("no 'not verified' message in %v", msgs)
	}
	if st, _ := h.Load(); st.Installed["lsfd"].Verified {
		t.Error("record claims verified")
	}
}

func TestDMGRequiresChecksum(t *testing.T) {
	tool := &manifest.Tool{Name: "beeMon", Version: "1.0.0", Repo: "007Style/beeMon",
		Platforms: map[string]string{"macos": "full"},
		Install:   manifest.Install{Kind: manifest.KindDMG, Asset: "beeMon.dmg", App: "beeMon.app"}}
	e, _ := newEngine(t, srcFor("beeMon.dmg", []byte("x")))
	err := e.Install(context.Background(), tool, nil)
	if err == nil || !strings.Contains(err.Error(), "require") {
		t.Errorf("err = %v", err)
	}
}

func TestInstallWheel(t *testing.T) {
	tool := &manifest.Tool{Name: "qrTxtGen", Version: "1.0.0", Repo: "007Style/qrTxtGen",
		Platforms: map[string]string{"macos": "full"},
		Install: manifest.Install{Kind: manifest.KindWheel, Asset: "qrtxtgen-{version}-py3-none-any.whl",
			Checksums: "digest", Python: ">=3.10", Bins: []manifest.Bin{{Path: "qrtxtgen", Name: "qrtxtgen"}}}}
	asset := "qrtxtgen-1.0.0-py3-none-any.whl"
	src := srcFor(asset, []byte("wheel"))
	e, h := newEngine(t, src)
	var ran []string
	e.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		switch {
		case name == "python3" && args[0] == "-c":
			return []byte("3.12\n"), nil
		case name == "python3":
			venv := args[len(args)-1]
			return nil, os.MkdirAll(filepath.Join(venv, "bin"), 0o755)
		case strings.HasSuffix(name, "pip"):
			return nil, os.WriteFile(filepath.Join(filepath.Dir(name), "qrtxtgen"), []byte("#!py"), 0o755)
		}
		return nil, errors.New("unexpected " + name)
	}
	if err := e.Install(context.Background(), tool, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(h.Bin(), "qrtxtgen")); got != "#!py" {
		t.Errorf("content = %q (ran %v)", got, ran)
	}
}

func TestWheelPythonTooOld(t *testing.T) {
	tool := &manifest.Tool{Name: "qrTxtGen", Version: "1.0.0", Repo: "007Style/qrTxtGen",
		Platforms: map[string]string{"macos": "full"},
		Install: manifest.Install{Kind: manifest.KindWheel, Asset: "q.whl", Checksums: "digest",
			Python: ">=3.10", Bins: []manifest.Bin{{Path: "q", Name: "q"}}}}
	src := srcFor("q.whl", []byte("w"))
	e, _ := newEngine(t, src)
	e.Run = func(context.Context, string, ...string) ([]byte, error) { return []byte("3.9\n"), nil }
	err := e.Install(context.Background(), tool, nil)
	if err == nil || !strings.Contains(err.Error(), "needs >=3.10") {
		t.Fatalf("err = %v", err)
	}
	if src.downloads != 0 {
		t.Error("python was checked after the download, not before")
	}
}

func TestMissingBinaryInArchive(t *testing.T) {
	base := "lsx-1.0.0-darwin-arm64"
	name := base + ".tar.gz"
	b := tarGz(t, entry{name: base + "/README.md", body: "x", mode: 0o644})
	e, h := newEngine(t, srcFor(name, b))
	err := e.Install(context.Background(), archiveTool("1.0.0"), nil)
	var se *StepError
	if !errors.As(err, &se) || se.Step != "stage" || !strings.Contains(err.Error(), "lsx") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(h.Version("lsx", "1.0.0")); err == nil {
		t.Error("a failed stage left a version folder")
	}
	if _, err := os.Stat(h.Version("lsx", "1.0.0") + ".staging"); err == nil {
		t.Error("staging folder left behind")
	}
}

// ── DMG and app ────────────────────────────────────────────────────────

func dmgTool() *manifest.Tool {
	return &manifest.Tool{Name: "beeMon", Version: "1.0.0", Repo: "007Style/beeMon",
		Platforms: map[string]string{"macos": "full"},
		Install:   manifest.Install{Kind: manifest.KindDMG, Asset: "beeMon.dmg", Checksums: "digest", App: "beeMon.app"}}
}

// fakeHdiutil mounts by creating app inside the mountpoint, and ditto by copying a marker.
func fakeHdiutil(log *[]string, failDitto bool) Runner {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		*log = append(*log, name+" "+args[0])
		switch name {
		case "hdiutil":
			if args[0] == "attach" {
				mnt := args[len(args)-2]
				return nil, os.MkdirAll(filepath.Join(mnt, "beeMon.app", "Contents"), 0o755)
			}
			return nil, nil
		case "ditto":
			if failDitto {
				return []byte("disk full"), errors.New("exit 1")
			}
			if err := os.MkdirAll(args[1], 0o755); err != nil {
				return nil, err
			}
			return nil, os.WriteFile(filepath.Join(args[1], "marker"), []byte("new"), 0o644)
		}
		return nil, errors.New("unexpected " + name)
	}
}

func TestInstallDMG(t *testing.T) {
	e, h := newEngine(t, srcFor("beeMon.dmg", []byte("dmg")))
	var log []string
	e.Run = fakeHdiutil(&log, false)
	if err := e.Install(context.Background(), dmgTool(), nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(e.AppsDir, "beeMon.app", "marker")); got != "new" {
		t.Errorf("marker = %q", got)
	}
	if !strings.Contains(strings.Join(log, ","), "hdiutil detach") {
		t.Errorf("never detached: %v", log)
	}
	st, _ := h.Load()
	if st.Installed["beeMon"].Version != "1.0.0" {
		t.Errorf("record = %+v", st.Installed["beeMon"])
	}
	if ents, _ := os.ReadDir(e.AppsDir); len(ents) != 1 {
		t.Errorf("apps dir has %d entries, want just the app", len(ents))
	}
}

func TestDMGDetachesAfterFailedCopyAndKeepsOldApp(t *testing.T) {
	e, h := newEngine(t, srcFor("beeMon.dmg", []byte("dmg")))
	old := filepath.Join(e.AppsDir, "beeMon.app")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "marker"), []byte("old"), 0o644)

	var log []string
	e.Run = fakeHdiutil(&log, true)
	err := e.Install(context.Background(), dmgTool(), nil)
	var se *StepError
	if !errors.As(err, &se) || se.Step != "stage" {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(strings.Join(log, ","), "hdiutil detach") {
		t.Errorf("volume left mounted: %v", log)
	}
	if got := read(t, filepath.Join(old, "marker")); got != "old" {
		t.Errorf("old app was changed: %q", got)
	}
	if st, _ := h.Load(); len(st.Installed) != 0 {
		t.Errorf("state recorded a failed install: %+v", st.Installed)
	}
}

func TestInstallAppZipAndRemove(t *testing.T) {
	tool := &manifest.Tool{Name: "PPC2ARM", Version: "1.0.0", Repo: "007Style/PPC2ARM",
		Platforms: map[string]string{"macos": "full"},
		Install:   manifest.Install{Kind: manifest.KindApp, Asset: "PPC2ARM.zip", Checksums: "digest", App: "PPC2ARM.app"}}
	z := zipOf(t, entry{name: "PPC2ARM.app/Contents/Info.plist", body: "p"})
	e, h := newEngine(t, srcFor("PPC2ARM.zip", z))
	e.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "ditto" {
			return nil, errors.New("unexpected " + name)
		}
		return nil, os.Rename(args[0], args[1])
	}
	if err := e.Install(context.Background(), tool, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(e.AppsDir, "PPC2ARM.app", "Contents", "Info.plist")); got != "p" {
		t.Errorf("plist = %q", got)
	}
	if err := e.Remove(tool); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.AppsDir, "PPC2ARM.app")); err == nil {
		t.Error("app survived remove")
	}
	if st, _ := h.Load(); len(st.Installed) != 0 {
		t.Error("state not cleared")
	}
}

// ── archive safety ─────────────────────────────────────────────────────

func TestSafeJoin(t *testing.T) {
	dir := filepath.Join(string(filepath.Separator), "d")
	for _, bad := range []string{"../x", "a/../../x", "/etc/passwd", "..", "", `..\x`} {
		if _, err := SafeJoin(dir, bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("SafeJoin(%q) = %v, want ErrUnsafePath", bad, err)
		}
	}
	for _, ok := range []string{"a", "a/b", "./a", "a/../b", "dir/"} {
		if _, err := SafeJoin(dir, ok); err != nil {
			t.Errorf("SafeJoin(%q) = %v", ok, err)
		}
	}
}

func TestExtractRejectsHostileArchives(t *testing.T) {
	cases := map[string]struct {
		file string
		data []byte
		want string
	}{
		"tar zip-slip": {"a.tar.gz", tarGz(t, entry{name: "../evil", body: "x"}), "escapes"},
		"tar symlink":  {"a.tar.gz", tarGz(t, entry{name: "l", typ: tar.TypeSymlink, link: "/etc/passwd"}), "refusing"},
		"tar hardlink": {"a.tar.gz", tarGz(t, entry{name: "l", typ: tar.TypeLink, link: "x"}), "refusing"},
		"zip zip-slip": {"a.zip", zipOf(t, entry{name: "../../evil", body: "x"}), "escapes"},
		"zip absolute": {"a.zip", zipOf(t, entry{name: "/tmp/evil", body: "x"}), "escapes"},
		"zip symlink":  {"a.zip", zipOf(t, entry{name: "l", typ: tar.TypeSymlink, body: "/etc/passwd"}), "symbolic"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			arc := filepath.Join(root, c.file)
			os.WriteFile(arc, c.data, 0o600)
			dest := filepath.Join(root, "out")
			os.MkdirAll(dest, 0o755)
			err := Extract(arc, dest)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to mention %q", err, c.want)
			}
			if _, err := os.Stat(filepath.Join(root, "evil")); err == nil {
				t.Error("a file was written outside the destination")
			}
		})
	}
}

func TestWriteFileRefusesOversize(t *testing.T) {
	err := writeFile(filepath.Join(t.TempDir(), "big"), strings.NewReader("x"), 0o644, maxEntry+1)
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("err = %v", err)
	}
}

func TestExtractUnknownType(t *testing.T) {
	if err := Extract("x.rar", t.TempDir()); err == nil {
		t.Error("want an error")
	}
}

// ── url allow-list ─────────────────────────────────────────────────────

func TestAllowedURL(t *testing.T) {
	good := "https://github.com/007Style/lsx/releases/download/v1/a.tar.gz"
	if err := AllowedURL("007Style/lsx", good); err != nil {
		t.Errorf("good url refused: %v", err)
	}
	for _, bad := range []string{
		"http://github.com/007Style/lsx/releases/download/v1/a",
		"https://evil.example/007Style/lsx/releases/download/v1/a",
		"https://github.com/other/lsx/releases/download/v1/a",
		"https://github.com/007Style/lsx-evil/releases/download/v1/a",
		"https://github.com/007Style/lsx/archive/main.zip",
	} {
		if err := AllowedURL("007Style/lsx", bad); err == nil {
			t.Errorf("%s was allowed", bad)
		}
	}
}

func TestVerify(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("abc"), 0o600)
	if err := Verify(p, "f", sum([]byte("abc"))); err != nil {
		t.Error(err)
	}
	if err := Verify(p, "f", strings.ToUpper(sum([]byte("abc")))); err != nil {
		t.Errorf("upper-case sum refused: %v", err)
	}
	if err := Verify(p, "f", sum([]byte("abd"))); err == nil {
		t.Error("wrong sum accepted")
	}
	if err := Verify(p, "f", ""); err == nil {
		t.Error("empty sum accepted")
	}
}

func TestChecksumFileMissingAsset(t *testing.T) {
	n, b := archiveFor(t, "1.0.0", "v1")
	src := srcFor(n, b)
	src.sums = sum(b) + "  something-else.tar.gz\n"
	e, _ := newEngine(t, src)
	err := e.Install(context.Background(), archiveTool("1.0.0"), nil)
	if err == nil || !strings.Contains(err.Error(), "does not list") {
		t.Errorf("err = %v", err)
	}
	if src.downloads != 0 {
		t.Error("downloaded before checking the checksum exists")
	}
}
