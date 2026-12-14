package manifest

import (
	"fmt"
	"sort"

	"github.com/007Style/endoTools/internal/platform"
)

var allArchs = []string{"amd64", "arm64"}

// Targets lists every OS/arch this tool installs on. With install.targets set
// it is exactly that list. Otherwise it is every OS whose platform level is not
// "none", crossed with both architectures, minus install.exclude. Results are
// sorted so output is stable.
func (t *Tool) Targets() []platform.Target {
	var out []platform.Target
	if len(t.Install.Targets) > 0 {
		for _, s := range t.Install.Targets {
			if tg, ok := platform.Parse(s); ok {
				out = append(out, tg)
			}
		}
	} else {
		for _, os := range OSes {
			if t.Platforms[os] == "" || t.Platforms[os] == None {
				continue
			}
			for _, a := range allArchs {
				out = append(out, platform.Target{OS: os, Arch: a})
			}
		}
	}
	if len(t.Install.Exclude) > 0 {
		skip := map[string]bool{}
		for _, e := range t.Install.Exclude {
			skip[e] = true
		}
		kept := out[:0]
		for _, tg := range out {
			if !skip[tg.String()] {
				kept = append(kept, tg)
			}
		}
		out = kept
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// Supports reports whether tg is one of the tool's targets.
func (t *Tool) Supports(tg platform.Target) bool {
	for _, x := range t.Targets() {
		if x == tg {
			return true
		}
	}
	return false
}

func (t *Tool) vars(tg platform.Target) platform.Vars {
	return platform.Vars{Name: t.Name, Version: t.Version, Target: tg,
		OSNames: t.Install.OSNames, ArchNames: t.Install.ArchNames}
}

// AssetName expands the asset template for tg.
func (t *Tool) AssetName(tg platform.Target) string {
	tmpl := t.Install.Asset
	if o, ok := t.Install.AssetByOS[tg.OS]; ok {
		tmpl = o
	}
	return platform.Expand(tmpl, t.vars(tg), "")
}

// Tag expands the release tag. The default is v{version}.
func (t *Tool) Tag() string {
	tmpl := t.Install.Tag
	if tmpl == "" {
		tmpl = "v{version}"
	}
	return platform.Expand(tmpl, platform.Vars{Name: t.Name, Version: t.Version}, "")
}

// BinPaths returns, for tg, each command name with its path inside the asset.
// For a bare asset the path is empty.
func (t *Tool) BinPaths(tg platform.Target) []Bin {
	base := platform.StripArchiveExt(t.AssetName(tg))
	out := make([]Bin, 0, len(t.Install.Bins))
	for _, b := range t.Install.Bins {
		out = append(out, Bin{Name: b.Name, Path: platform.Expand(b.Path, t.vars(tg), base)})
	}
	return out
}

// ReleaseURL is the download URL of the asset for tg.
func (t *Tool) ReleaseURL(tg platform.Target) string {
	return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", t.Repo, t.Tag(), t.AssetName(tg))
}

// ChecksumURL is the URL of the named checksum file, or "" when the tool uses
// the GitHub digest or has none.
func (t *Tool) ChecksumURL() string {
	c := t.Install.Checksums
	if c == "" || c == "digest" {
		return ""
	}
	return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", t.Repo, t.Tag(), c)
}
