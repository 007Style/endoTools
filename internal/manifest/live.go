package manifest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Asset is what a release says about one downloadable file.
type Asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"` // "sha256:<hex>", empty on very old uploads
	URL    string `json:"browser_download_url"`
}

// Release is the part of a GitHub release the live check needs.
type Release struct {
	Tag    string  `json:"tag_name"`
	Assets []Asset `json:"assets"`
}

// Fetcher gets release data and small text files. Tests supply a fake.
type Fetcher interface {
	Release(ctx context.Context, repo, tag string) (*Release, error)
	Text(ctx context.Context, url string) (string, error)
}

// GitHub is the real Fetcher. Token is optional but lifts the rate limit.
type GitHub struct {
	Token  string
	Client *http.Client
}

func (g *GitHub) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (g *GitHub) get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "endy-lint")
	if g.Token != "" && strings.HasPrefix(url, "https://api.github.com/") {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	return g.client().Do(req)
}

// Release implements Fetcher.
func (g *GitHub) Release(ctx context.Context, repo, tag string) (*Release, error) {
	resp, err := g.get(ctx, fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/%s", repo, tag), "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("no release %s in %s", tag, repo)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("github returned %s for %s %s: %s", resp.Status, repo, tag, strings.TrimSpace(string(b)))
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Text implements Fetcher. It refuses anything that is not https.
func (g *GitHub) Text(ctx context.Context, url string) (string, error) {
	if !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("refusing non-https url %s", url)
	}
	resp, err := g.get(ctx, url, "text/plain")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s returned %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

// ParseSums reads a SHA256SUMS file into name -> hex digest. Both "hash  name"
// and "hash *name" forms are accepted.
func ParseSums(text string) map[string]string {
	out := map[string]string{}
	for _, ln := range strings.Split(text, "\n") {
		f := strings.Fields(ln)
		if len(f) != 2 || len(f[0]) != 64 {
			continue
		}
		out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
	}
	return out
}

// CheckLive resolves every target of every tool against the real releases and
// reports what is missing or inconsistent (design rule 5). Network failures are
// reported as problems for the tool they hit, not as a crash.
func CheckLive(ctx context.Context, m *Manifest, f Fetcher) []Problem {
	var ps []Problem
	add := func(tool, f string, a ...any) {
		ps = append(ps, Problem{Tool: tool, Rule: 5, Msg: fmt.Sprintf(f, a...)})
	}
	for i := range m.Tools {
		t := &m.Tools[i]
		rel, err := f.Release(ctx, t.Repo, t.Tag())
		if err != nil {
			add(t.Name, "%v", err)
			continue
		}
		have := map[string]Asset{}
		for _, a := range rel.Assets {
			have[a.Name] = a
		}
		var sums map[string]string
		if c := t.Install.Checksums; c != "" && c != "digest" {
			a, ok := have[c]
			if !ok {
				add(t.Name, "checksum file %s is not an asset of %s", c, t.Tag())
			} else if txt, err := f.Text(ctx, a.URL); err != nil {
				add(t.Name, "cannot read %s: %v", c, err)
			} else {
				sums = ParseSums(txt)
			}
		}
		seen := map[string]bool{}
		for _, tg := range t.Targets() {
			name := t.AssetName(tg)
			if seen[name] {
				continue // universal builds serve several targets with one file
			}
			seen[name] = true
			a, ok := have[name]
			if !ok {
				add(t.Name, "target %s: asset %s is not in release %s", tg, name, t.Tag())
				continue
			}
			digest := strings.TrimPrefix(a.Digest, "sha256:")
			switch {
			case t.Install.Checksums == "digest" && digest == "":
				add(t.Name, "asset %s has no GitHub digest, so it cannot be verified", name)
			case sums != nil:
				want, listed := sums[name]
				if !listed {
					add(t.Name, "%s does not list %s", t.Install.Checksums, name)
				} else if digest != "" && !strings.EqualFold(want, digest) {
					add(t.Name, "%s says %s for %s but GitHub's digest is %s", t.Install.Checksums, want[:12], name, digest[:12])
				}
			}
		}
	}
	return ps
}
