package maildir

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/seamanticus/aerc/lib/pop3"
	"github.com/seamanticus/aerc/worker/types"
)

func TestNewWorkerFSEvents(t *testing.T) {
	for name, newWorker := range map[string]func(*types.Worker) (types.Backend, error){
		"maildir":   NewWorker,
		"maildirpp": NewMaildirppWorker,
	} {
		t.Run(name, func(t *testing.T) {
			b, err := newWorker(types.NewWorker(name, nil))
			if err != nil {
				t.Skipf("cannot create file system watcher: %v", err)
			}
			// Run() selects on fsEvents. Sending to a nil channel
			// blocks forever, so file system changes would never be
			// processed.
			if b.(*Worker).fsEvents == nil {
				t.Fatal("fsEvents channel is not initialized")
			}
		})
	}
}

func TestRunCheckMailCmd(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string // error substring, "" for success
	}{
		{"success", "true", ""},
		{"exit status with stderr", "echo boom >&2; exit 3", "boom"},
		// A background child keeps stdout open after sh is killed. With a
		// one-hour wait delay, only killing the process group lets the
		// call return; a regression shows up as a test timeout.
		{"timeout kills children", "sleep 3600 & sleep 3600", "timed out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runCheckMailCmd(tt.command, 200*time.Millisecond, time.Hour)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// evidence: witnesses
func TestParseServerRetention(t *testing.T) {
	days := func(n int) serverRetention {
		r, ok := keepDays(n)
		if !ok {
			t.Fatalf("keepDays(%d) rejected", n)
		}
		return r
	}
	tests := []struct {
		in   string
		want serverRetention
		ok   bool
	}{
		{"keep", serverRetention{}, true},
		{"delete", deleteRetention(), true},
		{"1d", days(1), true},
		{"30d", days(30), true},
		{"036500d", days(maxKeepDays), true},
		{"0d", serverRetention{}, false},
		{"36501d", serverRetention{}, false},
		{"99999999999999999999d", serverRetention{}, false},
		{"-1d", serverRetention{}, false},
		{"+1d", serverRetention{}, false},
		{"d", serverRetention{}, false},
		{"7", serverRetention{}, false},
		{"7h", serverRetention{}, false},
		{"Keep", serverRetention{}, false},
		{"", serverRetention{}, false},
	}
	for _, tt := range tests {
		got, err := parseServerRetention(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("parseServerRetention(%q) = %v, %v; want %v, ok=%v",
				tt.in, got, err, tt.want, tt.ok)
		}
		// Round trip through String for every accepted value.
		if err == nil {
			if back, err := parseServerRetention(got.String()); err != nil || back != got {
				t.Errorf("round trip of %q: %v, %v", tt.in, back, err)
			}
		}
	}
}

func TestParsePop3Config(t *testing.T) {
	const timeout = 10 * time.Second
	tests := []struct {
		name     string
		source   string
		params   map[string]string
		addr     string
		security pop3.Security
		login    loginMethod
		timeout  time.Duration
		err      string // error substring, "" for success
	}{
		{
			name: "pop3s default port", source: "pop3s://u%40x:pw@pop.example",
			addr: "pop.example:995", security: pop3.SecurityTLS, timeout: timeout,
		},
		{
			name: "starttls default port", source: "pop3://u:pw@pop.example",
			addr: "pop.example:110", security: pop3.SecuritySTARTTLS, timeout: timeout,
		},
		{
			name: "insecure explicit port and plain", source: "pop3+insecure+plain://u:pw@127.0.0.1:1110",
			addr: "127.0.0.1:1110", security: pop3.SecurityNone, login: loginPlain, timeout: timeout,
		},
		{
			name: "user login and pop3-timeout wins", source: "pop3s+user://u:pw@[::1]",
			params: map[string]string{"pop3-timeout": "1m"},
			addr:   "[::1]:995", security: pop3.SecurityTLS, login: loginUser, timeout: time.Minute,
		},
		{name: "oauth refused", source: "pop3s+xoauth2://u:pw@h", err: "auth method"},
		{name: "imap scheme refused", source: "imaps://u:pw@h", err: "scheme"},
		{name: "no password", source: "pop3s://u@h", err: "password"},
		{name: "no host", source: "pop3s://u:pw@", err: "host"},
		{name: "path", source: "pop3s://u:pw@h/INBOX", err: "path"},
		{
			name: "bad timeout", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-timeout": "0s"}, err: "pop3-timeout",
		},
		{
			name: "bad retention", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-server-retention": "never"}, err: "retention",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := parsePop3Config(tt.source, maps.Clone(tt.params), timeout)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c.addr != tt.addr || c.options.Security != tt.security ||
				c.login != tt.login || c.options.Timeout != tt.timeout ||
				c.password != "pw" {
				t.Errorf("got %+v", c)
			}
		})
	}
}
