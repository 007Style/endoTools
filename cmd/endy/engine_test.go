package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
)

// ── a fake GitHub ──────────────────────────────────────────────────────

type fakeSrc struct {
	files   map[string][]byte
	failNet bool
}

func (f *fakeSrc) Release(_ context.Context, repo, tag string) (*manifest.Release, error) {
	if f.failNet {
		return nil, errors.New("dial tcp: no route")
	}
	r := &manifest.Release{Tag: tag}
	for n, b := range f.files {
		s := sha256.Sum256(b)
		r.Assets = append(r.Assets, manifest.Asset{Name: n, Digest: "sha256:" + hex.EncodeToString(s[:]),
			URL: "https://github.com/" + repo + "/releases/download/" + tag + "/" + n})
	}
	return r, nil
}
func (f *fakeSrc) Text(context.Context, string) (string, error) { return "", errors.New("no text") }
func (f *fakeSrc) Download(_ context.Context, url, dst string, _ func(int64, int64)) error {
	b, ok := f.files[url[strings.LastIndex(url, "/")+1:]]
	if !ok {
		return errors.New("404")
	}
	return os.WriteFile(dst, b, 0o600)
}

func gz(name, body string) []byte {
	var buf bytes.Buffer
	g := gzip.NewWriter(&buf)
	tw := tar.NewWriter(g)
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write([]byte(body))
	tw.Close()
	g.Close()
	return buf.Bytes()
}

func tool(name, version string, macOnly bool) manifest.Tool {
	t := manifest.Tool{Name: name, Version: version, Repo: "007Style/" + name,
		Platforms: map[string]string{"macos": "full", "linux": "full"},
		Install: manifest.Install{Kind: manifest.KindArchive, Asset: name + "-{version}.tar.gz", Checksums: "digest",
			Bins: []manifest.Bin{{Path: name, Name: name}}}}
	if macOnly {
		t.Platforms = map[string]string{"macos": "full"}
	}
	return t
}

func asset(name, version, script string) (string, []byte) {
	return name + "-" + version + ".tar.gz", gz(name, "#!/bin/sh\n"+script+"\n")
}

type rig struct {
	e        *env
	out, err *bytes.Buffer
	src      *fakeSrc
}

func newRig(t *testing.T, tools ...manifest.Tool) *rig {
	t.Helper()
	r := &rig{out: &bytes.Buffer{}, err: &bytes.Buffer{}, src: &fakeSrc{files: map[string][]byte{}}}
	for _, tl := range tools {
		n, b := asset(tl.Name, tl.Version, "echo "+tl.Name+" "+tl.Version)
		r.src.files[n] = b
	}
	r.e = &env{out: r.out, errw: r.err, root: filepath.Join(t.TempDir(), "home"),
		m:   &manifest.Manifest{Bundle: "1.0.0", Categories: []string{"c"}, Tools: tools},
		src: r.src, runner: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no") },
		target:  platform.Target{OS: "macos", Arch: "arm64"},
		appsDir: t.TempDir(), path: "/usr/bin", stdin: strings.NewReader(""),
		exec:    func(string, []string) error { return errors.New("exec not stubbed") },
		network: func(context.Context) error { return nil }}
	return r
}

func (r *rig) do(args ...string) int {
	r.out.Reset()
	r.err.Reset()
	return runEnv(r.e, args)
}

func (r *rig) setVersion(name, v string) {
	for i := range r.e.m.Tools {
		if r.e.m.Tools[i].Name == name {
			r.e.m.Tools[i].Version = v
		}
	}
	n, b := asset(name, v, "echo "+name+" "+v)
	r.src.files[n] = b
}

// ── tests ──────────────────────────────────────────────────────────────

func TestInstallAndRun(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false))
	if c := r.do("install", "lsx"); c != 0 {
		t.Fatalf("exit %d: %s%s", c, r.out, r.err)
	}
	for _, step := range []string{"resolve", "download", "verify", "extract", "stage", "link", "record"} {
		if !strings.Contains(r.out.String(), step) {
			t.Errorf("progress lacks %q:\n%s", step, r.out)
		}
	}
	// --script prints the command and runs nothing.
	if c := r.do("run", "--script", "lsx", "--", "-w", "two words"); c != 0 || strings.TrimSpace(r.out.String()) != "lsx -w 'two words'" {
		t.Errorf("--script: %d %q", c, r.out)
	}
	// run hands the exact path and argv to exec, after writing history.
	var gotPath string
	var gotArgv []string
	r.e.exec = func(p string, a []string) error { gotPath, gotArgv = p, a; return errors.New("stop") }
	r.do("run", "lsx", "--", "-w")
	if !strings.HasSuffix(gotPath, filepath.Join("home", "bin", "lsx")) || strings.Join(gotArgv, " ") != "lsx -w" {
		t.Errorf("exec(%q, %q)", gotPath, gotArgv)
	}
	h, _ := r.e.openHome()
	if es, _ := h.History(0); len(es) != 1 || es[0].Command != "lsx -w" {
		t.Errorf("history = %+v", es)
	}
}

func TestRunStayReturnsToolExitCode(t *testing.T) {
	r := newRig(t)
	h, _ := r.e.openHome()
	bin := filepath.Join(t.TempDir(), "lsx")
	os.WriteFile(bin, []byte("#!/bin/sh\necho hi $1\nexit 7\n"), 0o755)
	os.Symlink(bin, filepath.Join(h.Bin(), "lsx"))
	r.e.m.Tools = []manifest.Tool{tool("lsx", "1.0.0", false)}
	if c := r.do("run", "--stay", "lsx", "--", "there"); c != 7 {
		t.Errorf("exit = %d, want the tool's 7", c)
	}
	if strings.TrimSpace(r.out.String()) != "hi there" {
		t.Errorf("out = %q", r.out)
	}
}

func TestInstallErrorsMapToExitCodes(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false), tool("macy", "1.0.0", true))

	r.src.failNet = true
	if c := r.do("install", "lsx"); c != exitNetwork || !strings.Contains(r.err.String(), "(resolve)") {
		t.Errorf("network: %d %q", c, r.err)
	}
	r.src.failNet = false

	// The release publishes one digest but Download delivers different bytes.
	r.e.src = &tamperSrc{fakeSrc: r.src}
	if c := r.do("install", "lsx"); c != exitVerify || !strings.Contains(r.err.String(), "(verify)") {
		t.Errorf("verify: %d %q", c, r.err)
	}
	r.e.src = r.src

	r.e.target = platform.Target{OS: "linux", Arch: "amd64"}
	if c := r.do("install", "macy"); c != exitPlatform {
		t.Errorf("platform: %d %q", c, r.err)
	}
	r.e.target = platform.Target{OS: "macos", Arch: "arm64"}

	if c := r.do("remove", "lsx"); c != exitMissing {
		t.Errorf("not installed: %d %q", c, r.err)
	}
	if c := r.do("install", "nosuch"); c != exitUsage {
		t.Errorf("unknown: %d", c)
	}
	if c := r.do("install"); c != exitUsage {
		t.Errorf("no args: %d", c)
	}
	if c := r.do("run", "lsx"); c != exitMissing || !strings.Contains(r.err.String(), "endy install lsx") {
		t.Errorf("run missing: %d %q", c, r.err)
	}
}

// tamperSrc serves different bytes than the release's published digest.
type tamperSrc struct{ *fakeSrc }

func (s *tamperSrc) Download(ctx context.Context, url, dst string, p func(int64, int64)) error {
	if err := s.fakeSrc.Download(ctx, url, dst, p); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte("tampered"), 0o600)
}

func TestInstallAllSummaryContinuesPastFailure(t *testing.T) {
	r := newRig(t, tool("aaa", "1.0.0", false), tool("bad", "1.0.0", false),
		tool("macy", "1.0.0", true), tool("zzz", "1.0.0", false))
	delete(r.src.files, "bad-1.0.0.tar.gz") // 404 on download
	r.e.target = platform.Target{OS: "linux", Arch: "amd64"}
	// Make bad's release lookup succeed but download fail: add it back to Release only.
	r.e.src = &listOnly{fakeSrc: r.src, extra: "bad-1.0.0.tar.gz"}

	c := r.do("install", "--all")
	if c == 0 {
		t.Errorf("a failure must give a non-zero exit")
	}
	out := r.out.String()
	for _, want := range []string{"installed 2, failed 1, skipped 1", "failed   bad", "skipped  macy: no build for linux/amd64"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	// A second run skips what is installed.
	r.do("install", "--all")
	if !strings.Contains(r.out.String(), "aaa: already installed") {
		t.Errorf("second run:\n%s", r.out)
	}
}

type listOnly struct {
	*fakeSrc
	extra string
}

func (s *listOnly) Release(ctx context.Context, repo, tag string) (*manifest.Release, error) {
	rel, err := s.fakeSrc.Release(ctx, repo, tag)
	if err == nil && strings.HasSuffix(repo, "/bad") {
		rel.Assets = append(rel.Assets, manifest.Asset{Name: s.extra, Digest: "sha256:00"})
	}
	return rel, err
}

func TestUpgradePinRollbackRemove(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false), tool("lsy", "1.0.0", false))
	if c := r.do("install", "lsx", "lsy"); c != 0 {
		t.Fatalf("install: %d %s", c, r.err)
	}
	if c := r.do("upgrade"); c != 0 || !strings.Contains(r.out.String(), "everything is up to date") {
		t.Errorf("nothing to do: %d %q", c, r.out)
	}

	r.setVersion("lsx", "1.1.0")
	r.setVersion("lsy", "1.1.0")
	if c := r.do("pin", "lsy"); c != 0 {
		t.Fatalf("pin: %d %s", c, r.err)
	}
	if c := r.do("upgrade", "-n"); c != 0 || !strings.Contains(r.out.String(), "lsx 1.0.0 → 1.1.0") || strings.Contains(r.out.String(), "lsy") {
		t.Errorf("dry run: %q", r.out)
	}
	if c := r.do("upgrade"); c != 0 {
		t.Fatalf("upgrade: %d %s", c, r.err)
	}
	h, _ := r.e.openHome()
	st, _ := h.Load()
	if st.Installed["lsx"].Version != "1.1.0" || st.Installed["lsy"].Version != "1.0.0" {
		t.Errorf("after upgrade: lsx %s, lsy %s (pinned must hold)", st.Installed["lsx"].Version, st.Installed["lsy"].Version)
	}
	if c := r.do("upgrade", "lsy"); c != 0 || !strings.Contains(r.out.String(), "pinned") {
		t.Errorf("named pinned upgrade: %d %q", c, r.out)
	}

	if c := r.do("pin", "lsx@9.9.9"); c != exitUsage || !strings.Contains(r.err.String(), "pins what is installed") {
		t.Errorf("pin at other version: %d %q", c, r.err)
	}
	if c := r.do("rollback", "lsx"); c != 0 {
		t.Fatalf("rollback: %d %s", c, r.err)
	}
	if st, _ := h.Load(); st.Installed["lsx"].Version != "1.0.0" || !st.Installed["lsx"].Pinned {
		t.Errorf("after rollback: %+v", st.Installed["lsx"])
	}
	if c := r.do("unpin", "lsx"); c != 0 {
		t.Fatal(r.err)
	}
	if st, _ := h.Load(); st.Installed["lsx"].Pinned {
		t.Error("unpin did not clear the pin")
	}
	if c := r.do("remove", "lsx", "lsy"); c != 0 {
		t.Fatalf("remove: %d %s", c, r.err)
	}
	if st, _ := h.Load(); len(st.Installed) != 0 {
		t.Errorf("state = %+v", st.Installed)
	}
}

func TestRemoveToolMissingFromManifest(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false))
	if c := r.do("install", "lsx"); c != 0 {
		t.Fatal(r.err)
	}
	r.e.m.Tools = nil // a later manifest dropped it
	if c := r.do("remove", "lsx"); c != 0 {
		t.Errorf("remove of a dropped tool: %d %q", c, r.err)
	}
}

func TestRunBrokenLinkHintsRemoveThenInstall(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false))
	h, _ := r.e.openHome()
	os.Symlink("/no/such/file", filepath.Join(h.Bin(), "lsx"))
	if c := r.do("run", "lsx"); c != exitMissing || !strings.Contains(r.err.String(), "endy remove lsx && endy install lsx") {
		t.Errorf("%d %q", c, r.err)
	}
}

func TestDoctorExitCode(t *testing.T) {
	r := newRig(t, tool("lsx", "1.0.0", false))
	r.e.path = "/usr/bin" + string(os.PathListSeparator) + filepath.Join(r.e.root, "bin")
	if c := r.do("doctor"); c != 0 || !strings.Contains(r.out.String(), "0 problems, 0 warnings") {
		t.Errorf("clean: %d\n%s", c, r.out)
	}
	r.do("install", "lsx")
	h, _ := r.e.openHome()
	os.RemoveAll(h.Version("lsx", "1.0.0"))
	if c := r.do("doctor", "-offline"); c != 1 || !strings.Contains(r.out.String(), "✖ lsx: lsx does not resolve") {
		t.Errorf("broken: %d\n%s", c, r.out)
	}
}

func TestUsageListsEveryCommand(t *testing.T) {
	_, out, _ := do("help")
	for _, c := range []string{"install", "upgrade", "remove", "pin", "unpin", "rollback", "run", "doctor", "list", "info", "lint"} {
		if !strings.Contains(out, "endy "+c) {
			t.Errorf("usage lacks %q", c)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(out), manifest.Tagline) {
		t.Error("usage lacks the tagline")
	}
}
