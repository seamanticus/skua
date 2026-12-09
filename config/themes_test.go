package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-ini/ini"
	"github.com/seamanticus/skua"
)

func TestSetTheme(t *testing.T) {
	tests := []struct {
		name, conf, want string
	}{
		{"empty file", "", "[ui]\ntheme = nord\n"},
		{"no ui section", "[general]\nlog-level=debug\n", "[general]\nlog-level=debug\n\n[ui]\ntheme = nord\n"},
		{"commented default", "[ui]\n#theme=tokyo-night\nmouse-enabled=true\n", "[ui]\ntheme = nord\n#theme=tokyo-night\nmouse-enabled=true\n"},
		{"replaced", "[ui]\nmouse-enabled=true\n  theme=dracula\n[viewer]\n", "[ui]\nmouse-enabled=true\ntheme = nord\n[viewer]\n"},
		{"global ui only", "[ui:account=Work]\ntheme=dracula\n[ui]\n", "[ui:account=Work]\ntheme=dracula\n[ui]\ntheme = nord\n"},
		{"other sections untouched", "[ui]\nfoo=1\n[viewer]\ntheme=x\n", "[ui]\ntheme = nord\nfoo=1\n[viewer]\ntheme=x\n"},
		{"theme-dirs is another option", "[ui]\ntheme-dirs=~/t\n", "[ui]\ntheme = nord\ntheme-dirs=~/t\n"},
		{"no final newline", "[ui]\ntheme=dracula", "[ui]\ntheme = nord\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(setTheme([]byte(tt.conf), "nord")); got != tt.want {
				t.Errorf("setTheme(%q) =\n%q\nwant\n%q", tt.conf, got, tt.want)
			}
		})
	}
}

// proof: exhaustive - every built-in theme.
func TestBuiltinThemesParse(t *testing.T) {
	// LoadTheme writes built-in themes to the cache for the filters.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	entries, err := fs.ReadDir(skua.Themes(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no built-in themes")
	}
	for _, e := range entries {
		ss := NewTheme()
		if err := ss.LoadTheme(e.Name(), nil); err != nil {
			t.Errorf("%s: %v", e.Name(), err)
		}
	}
	if _, err := fs.Stat(skua.Themes(), "tokyo-night"); err != nil {
		t.Errorf("default theme tokyo-night is not built in: %v", err)
	}
}

func TestThemesListing(t *testing.T) {
	dir := t.TempDir()
	mine := "*.default=true\n\n[meta]\nname=Mine\ndark=false\n"
	if err := os.WriteFile(filepath.Join(dir, "mine"), []byte(mine), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file named like a built-in theme replaces it.
	if err := os.WriteFile(filepath.Join(dir, "nord"), []byte("*.default=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	themes := Themes([]string{dir})
	if !slices.IsSortedFunc(themes, func(a, b ThemeInfo) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}) {
		t.Error("themes are not sorted by name")
	}
	byID := make(map[string]ThemeInfo)
	for _, th := range themes {
		byID[th.ID] = th
	}
	if got := byID["mine"]; got.Name != "Mine" || got.Shade != "light" {
		t.Errorf("mine = %+v", got)
	}
	if got := byID["nord"]; got.Name != "nord" || got.Shade != "" {
		t.Errorf("nord = %+v, want the file on disk without [meta]", got)
	}
	if got := byID["tokyo-night"]; got.Name != "Tokyo Night" || got.Shade != "dark" {
		t.Errorf("tokyo-night = %+v", got)
	}
}

func TestSaveThemeThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles-skua.conf")
	if err := os.WriteFile(real, []byte("[ui]\ntheme=dracula\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "skua.conf")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	saved := rlst.conf
	t.Cleanup(func() { rlst.conf = saved })
	rlst.conf = link
	if _, err := SaveTheme("nord"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("skua.conf is no longer a symlink: %v", err)
	}
	b, err := os.ReadFile(real)
	if err != nil || string(b) != "[ui]\ntheme = nord\n" {
		t.Errorf("target = %q, %v", b, err)
	}
	if fi, err := os.Stat(real); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode not kept: %v", err)
	}
}

// evidence: witnesses
func TestParseThemeBackgroundAlpha(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{"1", 1, true},
		{"0.85", 0.85, true},
		{"0", 0, true},
		{"-0.1", 0, false},
		{"1.01", 0, false},
		{"NaN", 0, false},
		{"opaque", 0, false},
	}
	for _, tt := range tests {
		f, err := ini.Load([]byte("theme-background-alpha=" + tt.value))
		if err != nil {
			t.Fatal(err)
		}
		got, err := (*UIConfig)(nil).ParseThemeBackgroundAlpha(nil, f.Section("").Key("theme-background-alpha"))
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("%s: got %v, %v", tt.value, got, err)
		}
	}
}
