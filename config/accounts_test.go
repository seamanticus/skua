package config

import (
	"strings"
	"testing"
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
