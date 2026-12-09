package config

import (
	"path"
	"strings"

	"github.com/seamanticus/skua/lib/xdg"
)

// Set at build time
var (
	shareDir string
	libDir   string
)

func buildDefaultDirs() []string {
	var defaultDirs []string

	prefixes := []string{
		xdg.ConfigPath(),
		"~/.local/lib",
		xdg.DataPath(),
	}

	// Add XDG_CONFIG_HOME and XDG_DATA_HOME
	for _, v := range prefixes {
		if v != "" {
			defaultDirs = append(defaultDirs, xdg.ExpandHome(v, "skua"))
		}
	}

	// Trim null chars inserted post-build by systems like Conda
	shareDir := strings.TrimRight(shareDir, "\x00")
	libDir := strings.TrimRight(libDir, "\x00")

	// Add custom buildtime dirs
	if libDir != "" && libDir != "/usr/local/lib/skua" {
		defaultDirs = append(defaultDirs, xdg.ExpandHome(libDir))
	}
	if shareDir != "" && shareDir != "/usr/local/share/skua" {
		defaultDirs = append(defaultDirs, xdg.ExpandHome(shareDir))
	}

	// Add fixed fallback locations
	defaultDirs = append(defaultDirs, "/usr/local/lib/skua")
	defaultDirs = append(defaultDirs, "/usr/local/share/skua")
	defaultDirs = append(defaultDirs, "/usr/lib/skua")
	defaultDirs = append(defaultDirs, "/usr/share/skua")

	return defaultDirs
}

var SearchDirs = buildDefaultDirs()

// ResourceDirs returns a list of directories to search for specific resources
func ResourceDirs(resource string) []string {
	var dirs []string

	for _, dir := range SearchDirs {
		dirs = append(dirs, path.Join(dir, resource))
	}

	return dirs
}
