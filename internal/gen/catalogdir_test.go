package gen

import (
	"os"
	"path/filepath"
	"testing"
)

func writeCat(t *testing.T, dir string) (string, string) {
	t.Helper()
	cat := filepath.Join(dir, "catalog.json")
	d := filepath.Join(dir, "catalog.d")
	os.MkdirAll(d, 0o755)
	os.WriteFile(cat, []byte(`{"bundle":"1.0.0","categories":["Utilities"],"tools":[{"name":"one","title":"One","category":"Utilities","lang":"go","version":"1.0.0","preset":"go"}]}`), 0o644)
	return cat, d
}

func TestCatalogDirAddsATool(t *testing.T) {
	cat, d := writeCat(t, t.TempDir())
	os.WriteFile(filepath.Join(d, "two.json"), []byte(`{"name":"two","title":"Two","category":"Utilities","lang":"go","version":"1.2.0","preset":"go"}`), 0o644)
	c, err := LoadCatalogDir(cat, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Entries) != 2 || c.Entries[1].Name != "two" {
		t.Fatalf("entries: %+v", c.Entries)
	}
	m, _, err := Build(c, Inputs{}, "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if m.Find("two") == nil || m.Find("two").Repo != "007Style/two" {
		t.Errorf("new tool missing or wrong repo: %+v", m.Find("two"))
	}
}

func TestCatalogDirRejectsMistakes(t *testing.T) {
	for name, tc := range map[string][2]string{
		"duplicate":     {"one.json", `{"name":"one","title":"x","category":"Utilities","lang":"go","version":"1.0.0"}`},
		"name mismatch": {"three.json", `{"name":"four","title":"x","category":"Utilities","lang":"go","version":"1.0.0"}`},
		"unknown key":   {"five.json", `{"name":"five","titel":"x"}`},
	} {
		t.Run(name, func(t *testing.T) {
			cat, d := writeCat(t, t.TempDir())
			os.WriteFile(filepath.Join(d, tc[0]), []byte(tc[1]), 0o644)
			if _, err := LoadCatalogDir(cat, d); err == nil {
				t.Fatal("want an error")
			}
		})
	}
	cat, d := writeCat(t, t.TempDir())
	if _, err := LoadCatalogDir(cat, filepath.Join(d, "nope")); err != nil {
		t.Errorf("a missing catalog.d is fine: %v", err)
	}
}

func TestNewEntryBuilds(t *testing.T) {
	e := NewEntry("zed", "Zed", "Utilities", false)
	if e.Preset != "go" || e.Version != "1.0.0" || e.Spec {
		t.Errorf("%+v", e)
	}
}
