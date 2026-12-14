package manifest

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type fakeFetcher struct {
	rel  map[string]*Release // key repo@tag
	text map[string]string
}

func (f fakeFetcher) Release(_ context.Context, repo, tag string) (*Release, error) {
	if r, ok := f.rel[repo+"@"+tag]; ok {
		return r, nil
	}
	return nil, fmt.Errorf("no release %s in %s", tag, repo)
}

func (f fakeFetcher) Text(_ context.Context, url string) (string, error) {
	if s, ok := f.text[url]; ok {
		return s, nil
	}
	return "", fmt.Errorf("404 %s", url)
}

const h1 = "1111111111111111111111111111111111111111111111111111111111111111"
const h2 = "2222222222222222222222222222222222222222222222222222222222222222"

func liveTool() *Manifest {
	m := good()
	t := &m.Tools[0]
	t.Install.Targets = []string{"macos/arm64"}
	t.Platforms = map[string]string{"macos": Full}
	return m
}

func relWith(assets ...Asset) fakeFetcher {
	return fakeFetcher{rel: map[string]*Release{"007Style/lsdisk@v1.0.0": {Tag: "v1.0.0", Assets: assets}},
		text: map[string]string{}}
}

func TestLiveClean(t *testing.T) {
	f := relWith(
		Asset{Name: "lsdisk-1.0.0-darwin-arm64.tar.gz", Digest: "sha256:" + h1},
		Asset{Name: "SHA256SUMS.txt", URL: "https://x/sums"})
	f.text["https://x/sums"] = h1 + "  lsdisk-1.0.0-darwin-arm64.tar.gz\n"
	if ps := CheckLive(context.Background(), liveTool(), f); len(ps) != 0 {
		t.Fatalf("clean release flagged: %v", ps)
	}
}

func TestLiveProblems(t *testing.T) {
	asset := Asset{Name: "lsdisk-1.0.0-darwin-arm64.tar.gz", Digest: "sha256:" + h1}
	sums := Asset{Name: "SHA256SUMS.txt", URL: "https://x/sums"}
	cases := []struct {
		name string
		f    fakeFetcher
		mut  func(m *Manifest)
		want string
	}{
		{"no release", fakeFetcher{rel: map[string]*Release{}}, nil, "no release"},
		{"missing asset", relWith(sums), nil, "is not in release"},
		{"missing checksum file", relWith(asset), nil, "checksum file SHA256SUMS.txt"},
		{"sums does not list asset", func() fakeFetcher {
			f := relWith(asset, sums)
			f.text["https://x/sums"] = h1 + "  other.tar.gz\n"
			return f
		}(), nil, "does not list"},
		{"sums disagree with digest", func() fakeFetcher {
			f := relWith(asset, sums)
			f.text["https://x/sums"] = h2 + "  lsdisk-1.0.0-darwin-arm64.tar.gz\n"
			return f
		}(), nil, "GitHub's digest"},
		{"digest required but absent", relWith(Asset{Name: "lsdisk-1.0.0-darwin-arm64.tar.gz"}),
			func(m *Manifest) { m.Tools[0].Install.Checksums = "digest" }, "no GitHub digest"},
		{"sums unreadable", relWith(asset, sums), nil, "cannot read"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := liveTool()
			if c.mut != nil {
				c.mut(m)
			}
			ps := CheckLive(context.Background(), m, c.f)
			if len(ps) == 0 {
				t.Fatal("expected a problem")
			}
			joined := fmt.Sprint(ps)
			if !strings.Contains(joined, c.want) {
				t.Fatalf("want %q in %v", c.want, ps)
			}
		})
	}
}

func TestLiveSharedUniversalAssetCheckedOnce(t *testing.T) {
	m := liveTool()
	m.Tools[0].Install.Asset = "lsdisk-universal.tar.gz"
	m.Tools[0].Install.Targets = []string{"macos/arm64", "macos/amd64"}
	m.Tools[0].Install.Checksums = "digest"
	f := relWith(Asset{Name: "lsdisk-universal.tar.gz", Digest: "sha256:" + h1})
	if ps := CheckLive(context.Background(), m, f); len(ps) != 0 {
		t.Fatalf("universal asset flagged: %v", ps)
	}
}

func TestParseSums(t *testing.T) {
	got := ParseSums(h1 + "  a.tar.gz\n" + h2 + " *b.zip\nnot a sum line\n")
	if got["a.tar.gz"] != h1 || got["b.zip"] != h2 || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}
