package templates

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seamanticus/skua"
)

func TestFindTemplate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "new_message"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	builtin, err := fs.ReadFile(skua.Templates(), "quoted_reply")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		want string
		ok   bool
	}{
		{"new_message", "mine", true},           // on disk, hiding the built-in one
		{"quoted_reply", string(builtin), true}, // built in only
		{"no_such_template", "", false},
	}
	for _, tt := range tests {
		got, err := findTemplate(tt.name, []string{filepath.Join(dir, "missing"), dir})
		if (err == nil) != tt.ok || string(got) != tt.want {
			t.Errorf("findTemplate(%q) = %q, %v", tt.name, got, err)
		}
	}
}

func TestParseTemplateFromFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "t"), []byte(`{{"x" | toUpper}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := ParseTemplateFromFile("t", []string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	if got := strings.TrimSpace(string(b)); got != "X" {
		t.Errorf("rendered %q, want X", got)
	}
}
