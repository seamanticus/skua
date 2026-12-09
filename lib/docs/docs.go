// Package docs finds skua's Markdown documentation for :help and prepares
// it for reading in a terminal.
package docs

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Page is one documentation page.
type Page struct {
	// Topic is the :help argument: the file name without .md.
	Topic string
	// Path of the Markdown file.
	Path        string
	Title       string
	Description string
}

// Pages lists the documentation pages found under the docs directories of
// dirs (the data search path), the first directory winning for a topic.
// Section indexes (_index.md) are not pages.
func Pages(dirs []string) map[string]Page {
	pages := make(map[string]Page)
	for _, dir := range dirs {
		root := filepath.Join(dir, "docs")
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") || strings.HasPrefix(d.Name(), "_") {
				return nil
			}
			topic := strings.TrimSuffix(d.Name(), ".md")
			if _, ok := pages[topic]; ok {
				return nil
			}
			page := Page{Topic: topic, Path: p}
			if b, err := os.ReadFile(p); err == nil {
				meta, _ := split(b)
				page.Title = meta["title"]
				page.Description = meta["description"]
			}
			pages[topic] = page
			return nil
		})
	}
	return pages
}

// Topics returns the topics of pages, sorted.
func Topics(pages map[string]Page) []string {
	return slices.Sorted(maps.Keys(pages))
}

// split separates the Hugo front matter ("---" lines around "key: value"
// pairs) from the body. Without front matter, meta is empty.
func split(b []byte) (meta map[string]string, body []byte) {
	meta = make(map[string]string)
	rest, ok := bytes.CutPrefix(b, []byte("---\n"))
	if !ok {
		return meta, b
	}
	head, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return meta, b
	}
	for line := range strings.Lines(string(head)) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return meta, bytes.TrimLeft(body, "\n")
}

// ShortcutsTopic is the page of basic keys, shown by :help keys and by the
// account wizard.
const ShortcutsTopic = "shortcuts"

// relref links of the site: [label]({{< relref "/section/page" >}}).
var relref = regexp.MustCompile(`\[([^\]]+)\]\(\{\{< relref "[^"]*/([^"/]+)" >\}\}\)`)

// commandHeading matches the h4 headings that index commands for the site;
// in a terminal they only repeat the usage line below them.
var commandHeading = regexp.MustCompile(`(?m)^#### .*\n\n?`)

// Render returns the page as terminal text: the title, the description,
// then the body without front matter or command headings, links to other
// pages written as "label (:help topic)".
func Render(page Page) ([]byte, error) {
	b, err := os.ReadFile(page.Path)
	if err != nil {
		return nil, fmt.Errorf("help: %w", err)
	}
	meta, body := split(b)
	var out bytes.Buffer
	if t := meta["title"]; t != "" {
		fmt.Fprintf(&out, "# %s\n\n", t)
	}
	if d := meta["description"]; d != "" {
		fmt.Fprintf(&out, "%s\n\n", d)
	}
	body = commandHeading.ReplaceAll(body, nil)
	out.Write(relref.ReplaceAll(body, []byte("$1 (:help $2)")))
	return out.Bytes(), nil
}

// Command renders the page of topic, without its Hugo front matter, into a
// temporary file in tmpDir and returns the command showing it in pager
// (then $PAGER, then less), which removes the file when it exits.
func Command(dirs []string, topic, tmpDir, pager string) ([]string, error) {
	page, ok := Pages(dirs)[topic]
	if !ok {
		return nil, fmt.Errorf("unknown help topic %q", topic)
	}
	text, err := Render(page)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(tmpDir, "skua-help-*.md")
	if err != nil {
		return nil, err
	}
	_, err = f.Write(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return nil, err
	}
	if pager == "" {
		pager = os.Getenv("PAGER")
	}
	if pager == "" {
		pager = "less -R"
	}
	// sh outlives the pager, its child: the file is removed after reading.
	return []string{"sh", "-c", `trap 'rm -f "$1"' EXIT; ` + pager + ` "$1"`, "skua-help", f.Name()}, nil
}
