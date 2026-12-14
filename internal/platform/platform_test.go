package platform

import "testing"

func TestCurrentUsesManifestNames(t *testing.T) {
	c := Current()
	if c.OS == "darwin" {
		t.Fatalf("OS must be macos, got darwin")
	}
	if c.OS == "" || c.Arch == "" {
		t.Fatalf("empty target %+v", c)
	}
}

func TestFromGo(t *testing.T) {
	if got := FromGo("darwin", "arm64"); got != (Target{"macos", "arm64"}) {
		t.Fatalf("got %+v", got)
	}
	if got := FromGo("linux", "amd64"); got != (Target{"linux", "amd64"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestParse(t *testing.T) {
	good, ok := Parse("macos/arm64")
	if !ok || good != (Target{"macos", "arm64"}) {
		t.Fatalf("good: %+v %v", good, ok)
	}
	for _, bad := range []string{"", "macos", "/arm64", "macos/", "a/b/c"} {
		if _, ok := Parse(bad); ok {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}

func TestExpand(t *testing.T) {
	v := Vars{Name: "lsdisk", Version: "1.0.0", Target: Target{"macos", "arm64"},
		OSNames: map[string]string{"macos": "darwin"}}
	got := Expand("{name}-{version}-{os}-{arch}.{ext}", v, "")
	if got != "lsdisk-1.0.0-darwin-arm64.tar.gz" {
		t.Fatalf("got %q", got)
	}
	v.Target = Target{"windows", "amd64"}
	got = Expand("{name}-{version}-{os}-{arch}.{ext}", v, "")
	if got != "lsdisk-1.0.0-windows-amd64.zip" {
		t.Fatalf("got %q", got)
	}
	if got := Expand("{base}/{name}{exe}", v, "lsdisk-1.0.0-windows-amd64"); got != "lsdisk-1.0.0-windows-amd64/lsdisk.exe" {
		t.Fatalf("got %q", got)
	}
}

func TestArchNames(t *testing.T) {
	v := Vars{Name: "endoshell", Version: "1.0.0", Target: Target{"linux", "amd64"},
		ArchNames: map[string]string{"amd64": "x86_64"}}
	if got := Expand("{name}-{os}-{arch}.tar.gz", v, ""); got != "endoshell-linux-x86_64.tar.gz" {
		t.Fatalf("got %q", got)
	}
}

func TestStripArchiveExt(t *testing.T) {
	cases := map[string]string{"a.tar.gz": "a", "b.zip": "b", "c": "c", "d.whl": "d.whl"}
	for in, want := range cases {
		if got := StripArchiveExt(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
