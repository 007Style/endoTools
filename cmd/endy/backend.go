package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/007Style/endoTools/internal/install"
	"github.com/007Style/endoTools/internal/launch"
	"github.com/007Style/endoTools/internal/manifest"
	"github.com/007Style/endoTools/internal/platform"
	"github.com/007Style/endoTools/internal/state"
	"github.com/007Style/endoTools/internal/tui"
)

type diskStatInfo struct {
	Mount   string
	Percent int
}

// backend is the real tui.Backend: it calls the engine and nothing else, so
// the menu itself never touches the disk (design section 5).
type backend struct {
	e             *env
	m             *manifest.Manifest
	h             *state.Home
	eng           *install.Engine
	mu            sync.Mutex
	help          map[string]string // "name@version" -> -h output
	themeOverride bool
	netHistory    []int
	diskHistory   []int
}

func newBackend(e *env, m *manifest.Manifest, h *state.Home) *backend {
	return &backend{e: e, m: m, h: h, eng: e.engine(h), help: map[string]string{}}
}

func (b *backend) Manifest() *manifest.Manifest { return b.m }
func (b *backend) Target() platform.Target      { return b.e.target }
func (b *backend) Version() string              { return version }
func (b *backend) Now() time.Time               { return time.Now() }
func (b *backend) State() (*state.State, error) { return b.h.Load() }

func (b *backend) Host() string {
	h, _ := os.Hostname()
	return h
}

func (b *backend) Config() state.Config {
	c, _ := b.h.LoadConfig() // a bad file gives the defaults; doctor reports it
	return c
}

func (b *backend) Uptime() string {
	d := getUptimeDuration()
	if d <= 0 {
		return ""
	}
	days := int(d.Hours() / 24)
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("up %dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("up %dh %dm", hours, mins)
	}
	return fmt.Sprintf("up %dm", mins)
}

func (b *backend) SysStats() tui.SysStats {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ds []tui.DiskStat
	for _, d := range sampleDisks() {
		ds = append(ds, tui.DiskStat{Mount: d.Mount, Percent: d.Percent})
	}
	b.netHistory = append(b.netHistory, sampleNetActivity())
	if len(b.netHistory) > 30 {
		b.netHistory = b.netHistory[len(b.netHistory)-30:]
	}
	b.diskHistory = append(b.diskHistory, sampleDiskActivity())
	if len(b.diskHistory) > 30 {
		b.diskHistory = b.diskHistory[len(b.diskHistory)-30:]
	}
	return tui.SysStats{
		CPUPercent:  sampleCPU(),
		MemPercent:  sampleMem(),
		NetHistory:  append([]int(nil), b.netHistory...),
		DiskHistory: append([]int(nil), b.diskHistory...),
		Disks:       ds,
	}
}

func (b *backend) Health() []tui.HealthItem {
	var items []tui.HealthItem
	for _, d := range sampleDisks() {
		if d.Percent >= 90 {
			items = append(items, tui.HealthItem{
				Tool:    "lsdisk",
				Level:   "warn",
				Summary: fmt.Sprintf("%s %d%% full", d.Mount, d.Percent),
			})
		}
	}
	if len(items) == 0 {
		items = append(items, tui.HealthItem{
			Tool:    "system",
			Level:   "ok",
			Summary: "All systems healthy",
		})
	}
	return items
}

func (b *backend) History(limit int) ([]state.HistoryEntry, error) {
	return b.h.History(limit)
}

func (b *backend) Install(ctx context.Context, t *manifest.Tool, p func(install.Event)) error {
	return b.eng.Install(ctx, t, p)
}

func (b *backend) Remove(t *manifest.Tool) error   { return b.eng.Remove(t) }
func (b *backend) Rollback(t *manifest.Tool) error { return b.eng.Rollback(t) }

func (b *backend) SetPin(name string, pinned bool) error { return b.eng.SetPin(name, pinned) }

func (b *backend) SetFavourite(name string, fav bool) error {
	st, err := b.h.Load()
	if err != nil {
		return err
	}
	var keep []string
	for _, n := range st.Favourites {
		if n != name {
			keep = append(keep, n)
		}
	}
	if fav {
		keep = append(keep, name)
	}
	st.Favourites = keep
	return b.h.Save(st)
}

func (b *backend) SaveTheme(name string) error {
	if b.themeOverride {
		return nil
	}
	return b.h.SaveTheme(name)
}

// Help runs the endoTools copy of the tool with -h and caches the text per
// version for the life of the menu (design section 8.6).
func (b *backend) Help(ctx context.Context, t *manifest.Tool) (string, error) {
	st, err := b.h.Load()
	if err != nil {
		return "", err
	}
	key := t.Name + "@" + st.Installed[t.Name].Version
	b.mu.Lock()
	if s, ok := b.help[key]; ok {
		b.mu.Unlock()
		return s, nil
	}
	b.mu.Unlock()
	req, path, err := launch.Build(b.h, b.m, b.e.appsDir, t.Name, []string{"-h"}, false)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	// A tool that rejects -h may still print its usage; keep what it printed.
	if _, err := launch.Child(ctx, path, req.Argv, strings.NewReader(""), &out, &out); err != nil {
		return "", err
	}
	b.mu.Lock()
	b.help[key] = out.String()
	b.mu.Unlock()
	return out.String(), nil
}

// Open shows a GitHub URL in the browser. Anything else is refused: a manifest
// is data, and data does not get to open arbitrary addresses.
func (b *backend) Open(url string) error {
	if !strings.HasPrefix(url, "https://github.com/") {
		return fmt.Errorf("refusing to open %s", url)
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	return c.Start()
}

func (b *backend) CheckRun(t *manifest.Tool) error {
	_, _, err := launch.Build(b.h, b.m, b.e.appsDir, t.Name, nil, false)
	return err
}

// Copy puts text on the system clipboard with the platform's own command.
func (b *backend) Copy(text string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("pbcopy")
	case "windows":
		c = exec.Command("clip")
	default:
		switch {
		case os.Getenv("WAYLAND_DISPLAY") != "" && haveCmd("wl-copy"):
			c = exec.Command("wl-copy")
		case haveCmd("xclip"):
			c = exec.Command("xclip", "-selection", "clipboard")
		case haveCmd("xsel"):
			c = exec.Command("xsel", "--clipboard", "--input")
		default:
			return fmt.Errorf("no clipboard command found (tried wl-copy, xclip, xsel)")
		}
	}
	c.Stdin = strings.NewReader(text)
	return c.Run()
}

func haveCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
