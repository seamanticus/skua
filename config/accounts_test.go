package config

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-ini/ini"
)

func TestParseURLRedacted(t *testing.T) {
	tests := []struct {
		in string
		ok bool
	}{
		{"imaps://me:hunter2@host:993", true},
		{"/usr/sbin/sendmail", true},
		{"imaps://me:hunter2@host:99x3", false},
		{"imaps://me:hun%zzter2@host", false},
		{"imaps://me:hunter2@ho st", false},
		{":hunter2", false},
	}
	for _, tt := range tests {
		_, err := ParseURLRedacted(tt.in)
		if (err == nil) != tt.ok {
			t.Errorf("ParseURLRedacted(%q): err = %v, want ok=%v", tt.in, err, tt.ok)
		}
		if err != nil && strings.Contains(err.Error(), "hunter2") {
			t.Errorf("ParseURLRedacted(%q): error %q shows the password", tt.in, err)
		}
	}
}

// pop3-source is refused on other backends before pop3-cred-cmd runs.
func TestParsePop3SourceBackend(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	sources := map[string]bool{
		"maildir://~/mail":   true,
		"maildirpp://~/mail": true,
		"imaps://u@h":        false,
	}
	for _, source := range slices.Sorted(maps.Keys(sources)) {
		ok := sources[source]
		conf := "[A]\nsource = " + source + "\nfrom = a <a@b.c>\n" +
			"pop3-source = pop3s://u@h\npop3-cred-cmd = touch " + marker + "; echo pw\n"
		file, err := ini.Load([]byte(conf))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(marker)
		_, err = ParseAccountConfig("A", file.Section("A"))
		_, statErr := os.Stat(marker)
		if (err == nil) != ok || (statErr == nil) != ok {
			t.Errorf("source %s: err = %v, cred-cmd ran = %v; want ok = %v", source, err, statErr == nil, ok)
		}
	}
}
