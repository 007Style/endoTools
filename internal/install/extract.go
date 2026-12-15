// Package install downloads, verifies, extracts and links tools into the
// endy home (design section 6). It has no UI imports. Progress goes through a
// callback so a TUI and plain text can share it.
package install

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxEntry caps one extracted file. The largest real asset is an 82 MB DMG, so
// 1 GiB is far above need and stops a decompression bomb.
const maxEntry = 1 << 30

// ErrUnsafePath means an archive entry tried to leave its directory.
var ErrUnsafePath = errors.New("archive entry escapes the destination")

// SafeJoin joins an archive entry name under dir and refuses any result that
// is not inside dir (zip-slip). Absolute names and ".." are refused.
func SafeJoin(dir, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || path.IsAbs(name) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	return filepath.Join(dir, filepath.FromSlash(clean)), nil
}

// Extract unpacks a .tar.gz or .zip into dir. Symlinks and hard links inside an
// archive are refused: no tool in the bundle needs one, and a link is the usual
// way to write outside the directory.
func Extract(archive, dir string) error {
	switch {
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		return extractTarGz(archive, dir)
	case strings.HasSuffix(archive, ".zip"):
		return extractZip(archive, dir)
	}
	return fmt.Errorf("don't know how to extract %s", filepath.Base(archive))
}

func extractTarGz(archive, dir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%s is not a valid gzip file: %w", filepath.Base(archive), err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", filepath.Base(archive), err)
		}
		dst, err := SafeJoin(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(dst, tr, h.FileInfo().Mode(), h.Size); err != nil {
				return err
			}
		case tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("refusing archive entry %q of type %c: only files and folders are allowed", h.Name, h.Typeflag)
		}
	}
}

func extractZip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("%s is not a valid zip file: %w", filepath.Base(archive), err)
	}
	defer zr.Close()
	for _, zf := range zr.File {
		dst, err := SafeJoin(dir, zf.Name)
		if err != nil {
			return err
		}
		mode := zf.Mode()
		switch {
		case zf.FileInfo().IsDir():
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case mode&os.ModeSymlink != 0:
			return fmt.Errorf("refusing archive entry %q: symbolic links are not allowed", zf.Name)
		case mode.IsRegular():
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			err = writeFile(dst, rc, mode, int64(zf.UncompressedSize64))
			rc.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("refusing archive entry %q: unsupported file type", zf.Name)
		}
	}
	return nil
}

func writeFile(dst string, r io.Reader, mode os.FileMode, declared int64) error {
	if declared > maxEntry {
		return fmt.Errorf("refusing %s: %d bytes is larger than the %d byte limit", filepath.Base(dst), declared, int64(maxEntry))
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxEntry+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxEntry {
		return fmt.Errorf("refusing %s: larger than the %d byte limit", filepath.Base(dst), int64(maxEntry))
	}
	return nil
}

// SHA256File returns the lowercase hex SHA-256 of a file.
func SHA256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ErrChecksum means a download did not match its published checksum.
type ErrChecksum struct{ Asset, Want, Got string }

func (e ErrChecksum) Error() string {
	return fmt.Sprintf("checksum mismatch for %s: expected %s, got %s", e.Asset, short(e.Want), short(e.Got))
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12] + "…"
	}
	return s
}

// Verify checks file against want (hex). An empty want is an error: callers
// decide separately whether "no checksum" is acceptable.
func Verify(file, asset, want string) error {
	if want == "" {
		return errors.New("no checksum to verify against")
	}
	got, err := SHA256File(file)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return ErrChecksum{Asset: asset, Want: strings.ToLower(want), Got: got}
	}
	return nil
}
