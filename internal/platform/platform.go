// Package platform names the OS and architecture endy runs on and expands
// install templates for them.
package platform

import (
	"runtime"
	"strings"
)

// Target is one OS and architecture, in manifest vocabulary (macos, linux,
// windows; amd64, arm64).
type Target struct {
	OS   string
	Arch string
}

// String renders "macos/arm64".
func (t Target) String() string { return t.OS + "/" + t.Arch }

// Current is the machine endy is running on.
func Current() Target { return FromGo(runtime.GOOS, runtime.GOARCH) }

// FromGo converts GOOS/GOARCH names to manifest names.
func FromGo(goos, goarch string) Target {
	os := goos
	if goos == "darwin" {
		os = "macos"
	}
	return Target{OS: os, Arch: goarch}
}

// Parse reads "macos/arm64". The second result is false when the text is not
// of that form.
func Parse(s string) (Target, bool) {
	os, arch, ok := strings.Cut(s, "/")
	if !ok || os == "" || arch == "" || strings.Contains(arch, "/") {
		return Target{}, false
	}
	return Target{OS: os, Arch: arch}, true
}

// ValidOS reports whether s is a manifest OS name.
func ValidOS(s string) bool { return s == "macos" || s == "linux" || s == "windows" }

// ValidArch reports whether s is a manifest architecture name.
func ValidArch(s string) bool { return s == "amd64" || s == "arm64" }

// Vars holds the values a template can use.
type Vars struct {
	Name      string
	Version   string
	Target    Target
	OSNames   map[string]string
	ArchNames map[string]string
}

// Expand fills {name} {version} {os} {arch} {ext} {exe} {base} in tmpl.
// {base} is the asset name without its archive extension, so it is only
// meaningful in a bins path, and Expand takes it as an argument.
func Expand(tmpl string, v Vars, base string) string {
	os := v.Target.OS
	if n, ok := v.OSNames[os]; ok {
		os = n
	}
	arch := v.Target.Arch
	if n, ok := v.ArchNames[arch]; ok {
		arch = n
	}
	ext, exe := "tar.gz", ""
	if v.Target.OS == "windows" {
		ext, exe = "zip", ".exe"
	}
	r := strings.NewReplacer(
		"{name}", v.Name,
		"{version}", v.Version,
		"{os}", os,
		"{arch}", arch,
		"{ext}", ext,
		"{exe}", exe,
		"{base}", base,
	)
	return r.Replace(tmpl)
}

// StripArchiveExt removes .tar.gz or .zip from an asset name.
func StripArchiveExt(name string) string {
	for _, e := range []string{".tar.gz", ".zip"} {
		if strings.HasSuffix(name, e) {
			return strings.TrimSuffix(name, e)
		}
	}
	return name
}
