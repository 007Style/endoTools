package install

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/007Style/endoTools/internal/manifest"
)

// Source is where releases and files come from. The real one talks to GitHub.
// Tests supply a fake that serves local files.
type Source interface {
	manifest.Fetcher
	// Download saves url to dst, reporting bytes as it goes (total is -1 when
	// the size is unknown).
	Download(ctx context.Context, url, dst string, progress func(done, total int64)) error
}

// AllowedURL enforces design section 12, decision 5: a download must be a
// GitHub release asset of the tool's own repo, over https.
func AllowedURL(repo, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	prefix := "/" + repo + "/releases/"
	if u.Scheme != "https" || u.Host != "github.com" || !strings.HasPrefix(u.Path, prefix) {
		return fmt.Errorf("refusing to download %s: only https://github.com%s... is allowed for this tool", raw, prefix)
	}
	return nil
}

// HTTP is the real Source.
type HTTP struct {
	manifest.GitHub
}

// NewHTTP builds the real Source. token may be empty.
func NewHTTP(token string) *HTTP {
	return &HTTP{GitHub: manifest.GitHub{Token: token,
		Client: &http.Client{Timeout: 0, // large files: rely on ctx, not a total timeout
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "https" {
					return fmt.Errorf("refusing redirect to non-https %s", req.URL)
				}
				if len(via) > 5 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			}}}}
}

// Download implements Source. It writes to dst only on success.
func (h *HTTP) Download(ctx context.Context, rawurl, dst string, progress func(done, total int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "endy")
	resp, err := h.GitHub.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", rawurl, resp.Status)
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, fn: progress, last: time.Now()}
	_, err = io.Copy(f, pr)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && resp.ContentLength >= 0 && pr.done != resp.ContentLength {
		err = fmt.Errorf("download %s: got %d of %d bytes", rawurl, pr.done, resp.ContentLength)
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	if progress != nil {
		progress(pr.done, pr.total)
	}
	return nil
}

type progressReader struct {
	r           io.Reader
	done, total int64
	fn          func(done, total int64)
	last        time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.fn != nil && time.Since(p.last) > 100*time.Millisecond {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return n, err
}
