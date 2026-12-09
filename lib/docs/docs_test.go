package docs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writePage(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, "docs", rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPagesAndRender(t *testing.T) {
	user, system := t.TempDir(), t.TempDir()
	writePage(t, system, "protocols/imap.md", "---\ntitle: \"IMAP\"\ndescription: \"IMAP configuration\"\nweight: 1\n---\n\n## Synopsis\n\nSee [accounts]({{< relref \"/configuration/accounts\" >}}).\n\n#### :check-mail\n\n**:check-mail**\n")
	writePage(t, system, "protocols/_index.md", "---\ntitle: \"Protocols\"\n---\n")
	writePage(t, system, "configuration/accounts.md", "no front matter\n")
	// the first directory wins
	writePage(t, user, "imap.md", "---\ntitle: \"Mine\"\n---\nbody\n")

	pages := Pages([]string{user, system, filepath.Join(t.TempDir(), "missing")})
	if got := Topics(pages); !slices.Equal(got, []string{"accounts", "imap"}) {
		t.Fatalf("topics = %q", got)
	}
	if pages["imap"].Title != "Mine" {
		t.Errorf("imap from %s, want the first directory", pages["imap"].Path)
	}

	pages = Pages([]string{system})
	out, err := Render(pages["imap"])
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{"# IMAP\n\nIMAP configuration\n\n## Synopsis", "See accounts (:help accounts).\n\n**:check-mail**\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered page lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "weight:") || strings.Contains(got, "---") || strings.Contains(got, "relref") || strings.Contains(got, "####") {
		t.Errorf("front matter, shortcode or command heading left:\n%s", got)
	}
	if out, _ := Render(pages["accounts"]); string(out) != "no front matter\n" {
		t.Errorf("page without front matter changed: %q", out)
	}
}
