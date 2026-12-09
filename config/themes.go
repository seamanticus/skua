package config

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/go-ini/ini"
	"github.com/seamanticus/skua"
	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/xdg"
)

// ThemeInfo describes one theme that :theme can offer.
type ThemeInfo struct {
	// ID is the file name, the value of the theme option.
	ID string
	// Name is the [meta] name, or the ID when the file has none.
	Name string
	// Shade is "dark" or "light" from [meta], empty when unknown.
	Shade string
}

// themeSource is one theme file: read from disk, or built in when path is
// empty.
type themeSource struct {
	name string
	path string
	data []byte
}

// findTheme looks for name in dirs, then among the built-in themes.
func findTheme(name string, dirs []string) (themeSource, error) {
	for _, dir := range dirs {
		p := xdg.ExpandHome(dir, name)
		if b, err := os.ReadFile(p); err == nil {
			return themeSource{name: name, path: p, data: b}, nil
		}
	}
	if b, err := fs.ReadFile(skua.Themes(), name); err == nil {
		return themeSource{name: name, data: b}, nil
	}
	return themeSource{}, fmt.Errorf("can't find theme %q in any of %v or the built-in themes", name, dirs)
}

// filterPath is a file the colorize filter can read: built-in themes are
// written once to the cache directory, which only rewrites them when they
// change.
func (t themeSource) filterPath() (string, error) {
	if t.path != "" {
		return t.path, nil
	}
	p := xdg.CachePath("skua", "themes", t.name)
	if b, err := os.ReadFile(p); err == nil && bytes.Equal(b, t.data) {
		return p, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, t.data, 0o600); err != nil {
		return "", err
	}
	return p, os.Rename(tmp, p)
}

// Themes lists the themes in dirs and the built-in ones, sorted by name. A
// file in dirs hides a built-in theme of the same ID.
func Themes(dirs []string) []ThemeInfo {
	ids := make(map[string]bool)
	for _, dir := range dirs {
		entries, err := os.ReadDir(xdg.ExpandHome(dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				ids[e.Name()] = true
			}
		}
	}
	if entries, err := fs.ReadDir(skua.Themes(), "."); err == nil {
		for _, e := range entries {
			ids[e.Name()] = true
		}
	}
	themes := make([]ThemeInfo, 0, len(ids))
	for id := range ids {
		info := ThemeInfo{ID: id, Name: id}
		if src, err := findTheme(id, dirs); err == nil {
			if f, err := ini.Load(src.data); err == nil {
				meta := f.Section("meta")
				info.Name = meta.Key("name").MustString(id)
				switch meta.Key("dark").String() {
				case "true":
					info.Shade = "dark"
				case "false":
					info.Shade = "light"
				}
			}
		}
		themes = append(themes, info)
	}
	// The ID breaks ties, so the order never depends on map iteration.
	slices.SortFunc(themes, func(a, b ThemeInfo) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.ID, b.ID))
	})
	return themes
}

var (
	sectionRe = regexp.MustCompile(`^\s*\[([^\]]*)\]`)
	themeRe   = regexp.MustCompile(`^\s*theme\s*=`)
)

// SaveTheme sets theme = name in the [ui] section of the skua.conf skua
// was started with, keeping every other line as written.
func SaveTheme(name string) (string, error) {
	path := rlst.conf
	if path == "" {
		return "", errors.New("no skua.conf loaded")
	}
	// Write through a symlink (a dotfiles checkout) rather than replace it.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return path, err
	}
	out := setTheme(b, name)
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, mode); err != nil {
		return path, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return path, err
	}
	log.Debugf("theme %s saved to %s", name, path)
	return path, nil
}

// setTheme returns conf with theme = name in its [ui] section: the existing
// line replaced, or a new line after the section header, or a new section.
func setTheme(conf []byte, name string) []byte {
	line := "theme = " + name
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(conf))
	sc.Buffer(nil, len(conf)+1)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	section, header := "", -1
	for i, l := range lines {
		if m := sectionRe.FindStringSubmatch(l); m != nil {
			section = strings.TrimSpace(m[1])
			if section == "ui" && header < 0 {
				header = i
			}
			continue
		}
		if section == "ui" && themeRe.MatchString(l) {
			lines[i] = line
			return []byte(strings.Join(lines, "\n") + "\n")
		}
	}
	if header >= 0 {
		lines = slices.Insert(lines, header+1, line)
	} else {
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		lines = append(lines, "[ui]", line)
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}
