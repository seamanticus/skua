package maildir

import (
	"bufio"
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-maildir"
	"github.com/syndtr/goleveldb/leveldb"

	"github.com/seamanticus/aerc/config"
	"github.com/seamanticus/aerc/lib/pop3"
	"github.com/seamanticus/aerc/lib/rfc822"
	"github.com/seamanticus/aerc/lib/watchers"
	"github.com/seamanticus/aerc/models"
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

func TestRunCheckMailCmdCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := runCheckMailCmd(ctx, "sleep 3600", time.Minute, time.Hour)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestRunCheckMailCmd(t *testing.T) {
	tests := []struct {
		name    string
		command string
		timeout time.Duration
		want    string // error substring, "" for success
	}{
		// Generous: a loaded machine or -race must not turn these into
		// timeouts.
		{"success", "true", time.Minute, ""},
		{"exit status with stderr", "echo boom >&2; exit 3", time.Minute, "boom"},
		// A background child keeps stdout open after sh is killed. With a
		// wait delay past go test's default 10m timeout, only killing the
		// process group lets the call return; a regression shows up as a
		// test timeout. The children end on their own after 15 minutes, so
		// an interrupted run leaves nothing behind for long.
		{"timeout kills children", "sleep 900 & sleep 900", 200 * time.Millisecond, "timed out"},
		// A stopped child acts on SIGTERM only once continued.
		{
			"timeout ends stopped children", "trap '' HUP; sleep 900 & kill -STOP $!; wait",
			200 * time.Millisecond, "timed out",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := runCheckMailCmd(t.Context(), tt.command, tt.timeout, 11*time.Minute)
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
		folder   string // "" means INBOX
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
		{
			name: "pop3-folder", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-folder": "Lists/pop"},
			addr:   "h:995", security: pop3.SecurityTLS, timeout: timeout, folder: "Lists/pop",
		},
		{
			name: "pop3-folder outside the maildir", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-folder": "../other"}, err: "pop3-folder",
		},
		{
			name: "pop3-folder absolute", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-folder": "/tmp/x"}, err: "pop3-folder",
		},
		{
			name: "pop3-folder empty", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-folder": ""}, err: "pop3-folder",
		},
		{name: "oauth refused", source: "pop3s+xoauth2://u:pw@h", err: "auth method"},
		{name: "imap scheme refused", source: "imaps://u:pw@h", err: "scheme"},
		{name: "no password", source: "pop3s://u@h", err: "password"},
		{name: "no host", source: "pop3s://u:pw@", err: "host"},
		{name: "path", source: "pop3s://u:pw@h/INBOX", err: "path"},
		{name: "invalid URL", source: "pop3s://u:se%zzcret@h", err: "invalid URL"},
		{
			name: "bad timeout", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-timeout": "0s"}, err: "pop3-timeout",
		},
		{
			name: "bad max message size", source: "pop3s://u:pw@h",
			params: map[string]string{"pop3-max-message-size": "25M"}, err: "pop3-max-message-size",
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
				// Errors reach the status line and the log.
				if strings.Contains(err.Error(), "pw") || strings.Contains(err.Error(), "cret") {
					t.Errorf("error %q shows the password", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			wantFolder := tt.folder
			if wantFolder == "" {
				wantFolder = "INBOX"
			}
			if c.addr != tt.addr || c.options.Security != tt.security ||
				c.login != tt.login || c.options.Timeout != tt.timeout ||
				c.password != "pw" || c.folder != wantFolder {
				t.Errorf("got %+v", c)
			}
		})
	}
}

type fakeMsg struct {
	uid  string
	body string
}

// fakeMaildrop is a POP3 server holding msgs. DELE takes effect on QUIT,
// as in RFC 1939. Setting failRetr makes RETR of that number drop the
// connection after half the message.
type fakeMaildrop struct {
	msgs     []fakeMsg
	failRetr int
	// listSize overrides the size LIST reports for a message number.
	listSize map[int]int
	// refuseRetr answers RETR of this number with -ERR.
	refuseRetr int
	// failQuit drops the connection instead of answering QUIT.
	failQuit bool
	deleted  []string // UIDLs removed by QUIT
}

func (m *fakeMaildrop) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	br := bufio.NewReader(conn)
	write := func(s string) { _, _ = conn.Write([]byte(s)) }
	marked := map[int]bool{}
	write("+OK ready\r\n")
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		f := strings.Fields(line)
		n := 0
		if len(f) > 1 {
			n, _ = strconv.Atoi(f[1])
		}
		switch f[0] {
		case "LIST":
			var b strings.Builder
			b.WriteString("+OK\r\n")
			for i, msg := range m.msgs {
				size, ok := m.listSize[i+1]
				if !ok {
					size = len(strings.ReplaceAll(msg.body, "\n", "\r\n"))
				}
				fmt.Fprintf(&b, "%d %d\r\n", i+1, size)
			}
			write(b.String() + ".\r\n")
		case "UIDL":
			var b strings.Builder
			b.WriteString("+OK\r\n")
			for i, msg := range m.msgs {
				fmt.Fprintf(&b, "%d %s\r\n", i+1, msg.uid)
			}
			write(b.String() + ".\r\n")
		case "RETR":
			body := strings.ReplaceAll(m.msgs[n-1].body, "\n", "\r\n")
			if n == m.refuseRetr {
				write("-ERR message corrupt\r\n")
				continue
			}
			if n == m.failRetr {
				write("+OK\r\n" + body[:len(body)/2])
				return
			}
			write("+OK\r\n" + body + ".\r\n")
		case "DELE":
			marked[n] = true
			write("+OK\r\n")
		case "QUIT":
			if m.failQuit {
				return
			}
			var kept []fakeMsg
			for i, msg := range m.msgs {
				if marked[i+1] {
					m.deleted = append(m.deleted, msg.uid)
				} else {
					kept = append(kept, msg)
				}
			}
			m.msgs = kept
			write("+OK bye\r\n")
			return
		default:
			write("-ERR unknown\r\n")
		}
	}
}

// runSync runs one fetch session against m and returns the number of
// messages delivered.
func runSync(
	t *testing.T, m *fakeMaildrop, statePath string, inbox maildir.Dir,
	r serverRetention, now time.Time,
) (int, error) {
	t.Helper()
	return runSyncMax(t, m, statePath, inbox, r, 0, now)
}

// runSyncMax is runSync with a pop3-max-message-size in bytes.
func runSyncMax(
	t *testing.T, m *fakeMaildrop, statePath string, inbox maildir.Dir,
	r serverRetention, maxSize int64, now time.Time,
) (int, error) {
	t.Helper()
	srv, cli := net.Pipe()
	var wg sync.WaitGroup
	wg.Go(func() { m.serve(srv) })
	defer wg.Wait()
	c, err := pop3.NewClient(t.Context(), cli, pop3.Options{Security: pop3.SecurityNone})
	if err != nil {
		return 0, err
	}
	defer func() { _ = c.Close() }()
	state, err := openUidlState(t.Context(), statePath)
	if err != nil {
		return 0, err
	}
	defer state.close()
	known := maps.Clone(state.seen)
	bodies := make(map[string]string, len(m.msgs))
	for _, msg := range m.msgs {
		bodies[msg.uid] = msg.body
	}
	before := len(m.deleted)
	n, err := syncPop3(t.Context(), c, state, r, maxSize, inbox, now)
	// The server returns once the client hangs up (QUIT or an error path).
	_ = c.Close()
	wg.Wait()
	// No loss: a message leaves the server only when it is in new/, or
	// when the state said it was delivered in an earlier session.
	inNew := newBodies(t, inbox)
	for _, uid := range m.deleted[before:] {
		if _, ok := known[uid]; !ok && !slices.Contains(inNew, bodies[uid]) {
			t.Errorf("message %s deleted from the server but not delivered", uid)
		}
	}
	return n, err
}

func newInbox(t *testing.T) maildir.Dir {
	t.Helper()
	inbox := maildir.Dir(filepath.Join(t.TempDir(), "INBOX"))
	if err := inbox.Init(); err != nil {
		t.Fatal(err)
	}
	return inbox
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func newBodies(t *testing.T, inbox maildir.Dir) []string {
	t.Helper()
	var bodies []string
	for _, name := range dirEntries(t, filepath.Join(string(inbox), "new")) {
		b, err := os.ReadFile(filepath.Join(string(inbox), "new", name))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(b))
	}
	slices.Sort(bodies)
	return bodies
}

var (
	msgA = fakeMsg{"uid-a", "Subject: a\n\nfirst\n"}
	msgB = fakeMsg{"uid-b", "Subject: b\n\nsecond\n"}
)

func TestSyncPop3(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	day := 24 * time.Hour
	week, _ := keepDays(7)
	tests := []struct {
		name string
		// state is the initial state file content.
		state     string
		retention serverRetention
		delivered int
		bodies    []string
		deleted   []string
		// wantState is the state file content afterwards.
		wantState string
	}{
		{
			name:      "keep delivers new messages once",
			state:     fmt.Sprintf("%d uid-a\n", now.Unix()),
			delivered: 1,
			bodies:    []string{msgB.body},
			wantState: fmt.Sprintf("%d uid-a\n%d uid-b\n", now.Unix(), now.Unix()),
		},
		{
			name:      "delete removes every message",
			retention: deleteRetention(),
			delivered: 2,
			bodies:    []string{msgA.body, msgB.body},
			deleted:   []string{"uid-a", "uid-b"},
			wantState: "",
		},
		{
			name:      "days deletes only expired messages",
			state:     fmt.Sprintf("%d uid-a\n", now.Add(-7*day).Unix()),
			retention: week,
			delivered: 1,
			bodies:    []string{msgB.body},
			deleted:   []string{"uid-a"},
			wantState: fmt.Sprintf("%d uid-b\n", now.Unix()),
		},
		{
			name:      "uidls gone from the server are forgotten",
			state:     fmt.Sprintf("1 gone\n%d uid-a\n%d uid-b\n", now.Unix(), now.Unix()),
			wantState: fmt.Sprintf("%d uid-a\n%d uid-b\n", now.Unix(), now.Unix()),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inbox := newInbox(t)
			statePath := filepath.Join(t.TempDir(), "acct.uidl")
			if err := os.WriteFile(statePath, []byte(tt.state), 0o600); err != nil {
				t.Fatal(err)
			}
			m := &fakeMaildrop{msgs: []fakeMsg{msgA, msgB}}
			n, err := runSync(t, m, statePath, inbox, tt.retention, now)
			if err != nil {
				t.Fatalf("syncPop3: %v", err)
			}
			if n != tt.delivered {
				t.Errorf("delivered %d, want %d", n, tt.delivered)
			}
			if got := newBodies(t, inbox); !slices.Equal(got, tt.bodies) {
				t.Errorf("new/ = %q, want %q", got, tt.bodies)
			}
			if !slices.Equal(m.deleted, tt.deleted) {
				t.Errorf("deleted %q, want %q", m.deleted, tt.deleted)
			}
			if got, _ := os.ReadFile(statePath); string(got) != tt.wantState {
				t.Errorf("state = %q, want %q", got, tt.wantState)
			}
			// A second session fetches nothing new.
			if n, err := runSync(t, m, statePath, inbox, tt.retention, now); err != nil || n != 0 {
				t.Errorf("second session: delivered %d, err %v", n, err)
			}
		})
	}
}

func TestSyncPop3InterruptedRetr(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	inbox := newInbox(t)
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	m := &fakeMaildrop{msgs: []fakeMsg{msgA, msgB}, failRetr: 2}
	n, err := runSync(t, m, statePath, inbox, deleteRetention(), now)
	if err == nil || n != 1 {
		t.Fatalf("delivered %d, err %v; want 1 and an error", n, err)
	}
	if got := newBodies(t, inbox); !slices.Equal(got, []string{msgA.body}) {
		t.Errorf("new/ = %q, want only the first message", got)
	}
	if tmp := dirEntries(t, filepath.Join(string(inbox), "tmp")); len(tmp) != 0 {
		t.Errorf("tmp/ not cleaned: %q", tmp)
	}
	// No QUIT, so the DELE of the first message was not applied.
	if len(m.deleted) != 0 {
		t.Errorf("deleted %q without QUIT", m.deleted)
	}
	m.failRetr = 0
	n, err = runSync(t, m, statePath, inbox, deleteRetention(), now)
	if err != nil || n != 1 {
		t.Fatalf("retry: delivered %d, err %v; want 1", n, err)
	}
	if got := newBodies(t, inbox); len(got) != 2 {
		t.Errorf("after retry new/ has %d messages, want 2", len(got))
	}
}

func TestUidlStateLock(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	first, err := openUidlState(t.Context(), statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openUidlState(t.Context(), statePath); err == nil {
		t.Fatal("second open succeeded while locked")
	}
	first.close()
	second, err := openUidlState(t.Context(), statePath)
	if err != nil {
		t.Fatalf("open after close: %v", err)
	}
	second.close()
}

func TestUidlStateMalformed(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	for _, content := range []string{
		"x uid\n", "1\n", "1 \n", "1 a b\n", "1 caf\u00e9\n", "\n",
		// Corruption before the last line is not a torn write.
		"\x00\x00\n1 a\n",
	} {
		if err := os.WriteFile(statePath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := openUidlState(t.Context(), statePath); err == nil {
			s.close()
			t.Errorf("state %q accepted", content)
		}
	}
}

// evidence: witnesses
func TestExpired(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	day := 24 * time.Hour
	week, _ := keepDays(7)
	tests := []struct {
		r         serverRetention
		firstSeen time.Time
		want      bool
	}{
		{serverRetention{}, now.Add(-1000 * day), false},
		{deleteRetention(), now, true},
		{week, now.Add(-7*day + time.Second), false},
		{week, now.Add(-7 * day), true},
		{week, now.Add(day), false},
	}
	for _, tt := range tests {
		if got := expired(tt.r, tt.firstSeen, now); got != tt.want {
			t.Errorf("expired(%v, %v) = %v, want %v", tt.r, now.Sub(tt.firstSeen), got, tt.want)
		}
	}
}

func TestSyncPop3DuplicateUID(t *testing.T) {
	inbox := newInbox(t)
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	dup := fakeMsg{"uid-a", "Subject: other\n\nsame uid\n"}
	m := &fakeMaildrop{msgs: []fakeMsg{msgA, dup}}
	n, err := runSync(t, m, statePath, inbox, deleteRetention(), time.Unix(1_800_000_000, 0))
	if err == nil || n != 0 {
		t.Fatalf("delivered %d, err %v; want 0 and an error", n, err)
	}
	if got := newBodies(t, inbox); len(got) != 0 || len(m.deleted) != 0 {
		t.Errorf("new/ = %q, deleted %q; want nothing", got, m.deleted)
	}
}

// A crash while recording leaves a last line without '\n'. It is dropped and
// cut off, so the next record starts on its own line.
func TestUidlStateTornLastLine(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name    string
		content string
		seen    []string
	}{
		{"empty", "", nil},
		{"complete", "1 uid-a\n", []string{"uid-a"}},
		{"truncated unique-id", "1 uid-a\n1800000000 uid-", []string{"uid-a"}},
		{"zero filled", "1 uid-a\n\x00\x00\x00\x00", []string{"uid-a"}},
		{"only a fragment", "18000", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statePath := filepath.Join(t.TempDir(), "acct.uidl")
			if err := os.WriteFile(statePath, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := openUidlState(t.Context(), statePath)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if got := slices.Sorted(maps.Keys(s.seen)); !slices.Equal(got, tt.seen) {
				t.Errorf("seen = %q, want %q", got, tt.seen)
			}
			if err := s.record("uid-b", now); err != nil {
				t.Fatal(err)
			}
			s.close()
			s, err = openUidlState(t.Context(), statePath)
			if err != nil {
				t.Fatalf("reopen after record: %v", err)
			}
			defer s.close()
			want := append(slices.Clone(tt.seen), "uid-b")
			if got := slices.Sorted(maps.Keys(s.seen)); !slices.Equal(got, want) {
				t.Errorf("after record seen = %q, want %q", got, want)
			}
		})
	}
}

// A server may reuse the unique-id of a deleted message (RFC 1939).
func TestSyncPop3ReusedUID(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	inbox := newInbox(t)
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	m := &fakeMaildrop{msgs: []fakeMsg{msgA}}
	if _, err := runSync(t, m, statePath, inbox, deleteRetention(), now); err != nil {
		t.Fatal(err)
	}
	reused := fakeMsg{"uid-a", "Subject: new\n\nreused id\n"}
	m.msgs = []fakeMsg{reused}
	n, err := runSync(t, m, statePath, inbox, deleteRetention(), now)
	if err != nil || n != 1 {
		t.Fatalf("delivered %d, err %v; want the new message", n, err)
	}
	if got := newBodies(t, inbox); !slices.Contains(got, reused.body) {
		t.Errorf("new/ = %q, missing the message with the reused id", got)
	}
}

// When QUIT fails the DELEs are not applied and the ids are already
// forgotten: the messages are fetched again, never lost.
func TestSyncPop3QuitFails(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	inbox := newInbox(t)
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	m := &fakeMaildrop{msgs: []fakeMsg{msgA}, failQuit: true}
	if n, err := runSync(t, m, statePath, inbox, deleteRetention(), now); err == nil || n != 1 {
		t.Fatalf("delivered %d, err %v; want 1 and an error", n, err)
	}
	if len(m.msgs) != 1 || len(m.deleted) != 0 {
		t.Fatalf("server applied DELE without QUIT")
	}
	m.failQuit = false
	n, err := runSync(t, m, statePath, inbox, deleteRetention(), now)
	if err != nil || n != 1 || len(m.msgs) != 0 {
		t.Fatalf("retry: delivered %d, err %v, left %d; want 1, nil, 0", n, err, len(m.msgs))
	}
}

// loginServer accepts connections on loopback and answers PASS on the n-th
// connection (from 1) with passReply(n). After an accepted login it drops the
// connection, a network error; with refusing set it instead lists one
// message, uid-x, and refuses to send it. It counts the connections.
func loginServer(
	t *testing.T, passReply func(n int32) string, refusing bool,
) (addr string, conns *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen on loopback: %v", err)
	}
	conns = new(atomic.Int32)
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			n := conns.Add(1)
			wg.Go(func() {
				defer func() { _ = conn.Close() }()
				br := bufio.NewReader(conn)
				_, _ = conn.Write([]byte("+OK\r\n"))
				for {
					line, err := br.ReadString('\n')
					if err != nil {
						return
					}
					reply := "+OK\r\n"
					switch strings.Fields(line)[0] {
					case "CAPA":
						reply = "-ERR\r\n"
					case "PASS":
						reply = passReply(n) + "\r\n"
					case "UIDL":
						if !refusing {
							return
						}
						reply = "+OK\r\n1 uid-x\r\n.\r\n"
					case "LIST":
						reply = "+OK\r\n1 10\r\n.\r\n"
					case "RETR":
						reply = "-ERR refused\r\n"
					}
					_, _ = conn.Write([]byte(reply))
				}
			})
		}
	})
	return ln.Addr().String(), conns
}

func TestPop3FetcherLoginFailures(t *testing.T) {
	always := func(reply string) func(int32) string {
		return func(int32) string { return reply }
	}
	tests := []struct {
		name      string
		passReply func(int32) string
		// want is the number of connections after four fetches.
		want int32
	}{
		{"rejected password: one retry, then give up", always("-ERR [AUTH] invalid"), maxLoginFailures},
		{"maildrop in use is not a login failure", always("-ERR [IN-USE] locked"), 4},
		{
			// The second login succeeds and the session then fails: the
			// count restarts, so the next rejection is not the second.
			"an accepted login resets the count",
			func(n int32) string {
				if n == 2 {
					return "+OK"
				}
				return "-ERR [AUTH] invalid"
			},
			4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, conns := loginServer(t, tt.passReply, false)
			f := &pop3Fetcher{conf: pop3Config{
				addr:      addr,
				options:   pop3.Options{Security: pop3.SecurityNone, Timeout: time.Minute},
				user:      "u",
				password:  "p",
				statePath: filepath.Join(t.TempDir(), "acct.uidl"),
			}}
			inbox := newInbox(t)
			for i := range 4 {
				if _, err := f.fetch(t.Context(), inbox, time.Now()); err == nil {
					t.Fatalf("fetch %d succeeded", i)
				}
			}
			if got := conns.Load(); got != tt.want {
				t.Errorf("%d connections, want %d", got, tt.want)
			}
		})
	}
}

func TestSyncPop3RefusedRetr(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	inbox := newInbox(t)
	statePath := filepath.Join(t.TempDir(), "acct.uidl")
	m := &fakeMaildrop{msgs: []fakeMsg{msgA, msgB}, refuseRetr: 1}
	n, err := runSync(t, m, statePath, inbox, deleteRetention(), now)
	if _, ok := errors.AsType[*skippedError](err); !ok || n != 1 {
		t.Fatalf("delivered %d, err %v; want 1 and a skippedError", n, err)
	}
	// The refused message stays on the server, the next one was fetched.
	if !slices.Equal(m.deleted, []string{"uid-b"}) || len(m.msgs) != 1 {
		t.Fatalf("deleted %q, left %d; want uid-b deleted and uid-a left", m.deleted, len(m.msgs))
	}
	m.refuseRetr = 0
	if n, err := runSync(t, m, statePath, inbox, deleteRetention(), now); err != nil || n != 1 {
		t.Fatalf("retry: delivered %d, err %v; want 1", n, err)
	}
	if got := newBodies(t, inbox); len(got) != 2 {
		t.Errorf("new/ has %d messages, want 2", len(got))
	}
}

// pop3-folder goes through the maildir store, so both layouts work. The
// folder must already exist; nothing is created and no connection is made.
func TestPop3Folder(t *testing.T) {
	for _, pp := range []bool{false, true} {
		root := t.TempDir()
		c, err := NewContainer(root, pp)
		if err != nil {
			t.Fatal(err)
		}
		if pp {
			// Maildir++: INBOX is the root, other folders are ".a.b".
			if err := maildir.Dir(root).Init(); err != nil {
				t.Fatal(err)
			}
		}
		lists := c.Store.Dir("Lists/pop")
		// Init only creates the last level; plain maildir nests "Lists/".
		if err := os.MkdirAll(string(lists), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := lists.Init(); err != nil {
			t.Fatal(err)
		}
		want := map[bool]string{false: "Lists/pop", true: ".Lists.pop"}[pp]
		if rel, _ := filepath.Rel(root, string(lists)); rel != want {
			t.Errorf("maildirpp=%v: Lists/pop is %s, want %s", pp, rel, want)
		}
		exists := map[string]bool{"Lists/pop": true, "INBOX": pp, "Missing": false}
		for _, name := range slices.Sorted(maps.Keys(exists)) {
			ok := exists[name]
			f := &pop3Fetcher{conf: pop3Config{
				// Port 1 on loopback: a connection attempt fails fast.
				addr:      "127.0.0.1:1",
				options:   pop3.Options{Security: pop3.SecurityNone, Timeout: time.Second},
				folder:    name,
				statePath: filepath.Join(t.TempDir(), "acct.uidl"),
			}}
			_, err := f.fetch(t.Context(), c.Store.Dir(name), time.Now())
			refused := err != nil && strings.Contains(err.Error(), "pop3-folder")
			if refused == ok {
				t.Errorf("maildirpp=%v folder %s: err = %v", pp, name, err)
			}
		}
		if _, err := os.Stat(filepath.Join(root, "Missing")); err == nil {
			t.Errorf("maildirpp=%v: Missing was created", pp)
		}
	}
}

// Configure turns the account options into a fetcher, or fails at startup.
func TestConfigurePop3(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	// handleConfigure also opens the header cache.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tests := []struct {
		name    string
		account string
		pop3    string
		params  map[string]string
		path    string // state file below $XDG_STATE_HOME/aerc/pop3
		err     string // error substring, "" for success
	}{
		{name: "no pop3-source", account: "MAIL"},
		{
			name: "configured", account: "MAIL", pop3: "pop3s://me%40x.org:pw@Pop.X.org",
			path: "MAIL/me@x.org@pop.x.org:995.uidl",
		},
		{
			name: "user with a slash", account: "MAIL", pop3: "pop3://a%2Fb:pw@[::1]:1110",
			path: "MAIL/a%2Fb@[::1]:1110.uidl",
		},
		{name: "bad source", account: "MAIL", pop3: "pop3s://u@h", err: "password"},
		{
			name: "bad retention", account: "MAIL", pop3: "pop3s://u:pw@h",
			params: map[string]string{"pop3-server-retention": "1w"}, err: "retention",
		},
		{
			name: "account name with a slash", account: "a/b", pop3: "pop3s://u:pw@h",
			path: "a%2Fb/u@h:995.uidl",
		},
		{
			name: "account name dot dot", account: "..", pop3: "pop3s://u:pw@h",
			path: "%2E%2E/u@h:995.uidl",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newTestWorker(tt.name, nil)
			t.Cleanup(func() { _ = w.Close() })
			err := w.handleConfigure(&types.Configure{Config: &config.AccountConfig{
				Name:             tt.account,
				Source:           "maildir://" + t.TempDir(),
				Pop3Source:       tt.pop3,
				Params:           maps.Clone(tt.params),
				CheckMailTimeout: 10 * time.Second,
			}})
			switch {
			case tt.err != "":
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.err)
				}
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.pop3 == "" && w.pop3 != nil:
				t.Fatal("fetcher configured without pop3-source")
			case tt.pop3 != "" && (w.pop3 == nil ||
				w.pop3.conf.statePath != filepath.Join(state, "aerc", "pop3", tt.path)):
				t.Fatalf("fetcher = %+v", w.pop3)
			}
		})
	}
}

func TestOpenUidlStateCreatesDirectories(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "aerc", "pop3", "acct.uidl")
	s, err := openUidlState(t.Context(), statePath)
	if err != nil {
		t.Fatal(err)
	}
	s.close()
	if fi, err := os.Stat(statePath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("state file: %v, %v; want mode 0600", fi, err)
	}
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openUidlState(t.Context(), filepath.Join(notDir, "acct.uidl")); err == nil {
		t.Error("state under a regular file accepted")
	}
}

func TestSyncPop3MaxMessageSize(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	big := fakeMsg{"uid-big", "Subject: big\n\n" + strings.Repeat("x", 100) + "\n"}
	const maxSize = 50
	tests := []struct {
		name     string
		listSize map[int]int
		// skipped: the session ends normally with a skippedError;
		// otherwise it is aborted.
		skipped bool
	}{
		{name: "skipped by its LIST size", skipped: true},
		{name: "server under-reports the size", listSize: map[int]int{2: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inbox := newInbox(t)
			statePath := filepath.Join(t.TempDir(), "acct.uidl")
			m := &fakeMaildrop{msgs: []fakeMsg{msgA, big}, listSize: tt.listSize}
			n, err := runSyncMax(t, m, statePath, inbox, deleteRetention(), maxSize, now)
			_, skipped := errors.AsType[*skippedError](err)
			if err == nil || skipped != tt.skipped || n != 1 {
				t.Fatalf("delivered %d, err %v; want 1, skipped=%v", n, err, tt.skipped)
			}
			if got := newBodies(t, inbox); !slices.Equal(got, []string{msgA.body}) {
				t.Errorf("new/ = %q, want only the small message", got)
			}
			if tmp := dirEntries(t, filepath.Join(string(inbox), "tmp")); len(tmp) != 0 {
				t.Errorf("tmp/ not cleaned: %q", tmp)
			}
			// The big message is never deleted from the server.
			if slices.Contains(m.deleted, big.uid) {
				t.Error("oversized message deleted from the server")
			}
		})
	}
}

// evidence: witnesses
func TestParsePop3MaxMessageSize(t *testing.T) {
	tests := []struct {
		value string // "" leaves the option unset
		want  int64
		ok    bool
	}{
		{"", 50 << 20, true},
		{"0", 0, true},
		{"1", 1 << 20, true},
		{"1048576", 1 << 40, true},
		{"1048577", 0, false},
		{"-1", 0, false},
		{"25M", 0, false},
		{"9223372036854775807", 0, false},
	}
	for _, tt := range tests {
		params := map[string]string{}
		if tt.value != "" {
			params["pop3-max-message-size"] = tt.value
		}
		c, err := parsePop3Config("pop3s://u:pw@h", params, time.Second)
		if (err == nil) != tt.ok || (tt.ok && c.maxMessageSize != tt.want) {
			t.Errorf("%q: got %d, %v; want %d, ok=%v", tt.value, c.maxMessageSize, err, tt.want, tt.ok)
		}
	}
}

func TestFetchPop3Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f := &pop3Fetcher{conf: pop3Config{
		addr:      "127.0.0.1:1",
		options:   pop3.Options{Security: pop3.SecurityNone, Timeout: time.Second},
		statePath: filepath.Join(t.TempDir(), "acct.uidl"),
	}}
	if _, err := f.fetch(ctx, newInbox(t), time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// evidence: witnesses
func TestValidFolderName(t *testing.T) {
	tests := []struct {
		name string
		ok   bool
	}{
		{"INBOX", true},
		{"Lists/pop", true},
		{".hidden", true},
		{"a..b", true},
		{"", false},
		{".", false},
		{"..", false},
		{"./INBOX", false},
		{"INBOX/.", false},
		{"a/../b", false},
		{"/abs", false},
		{"a//b", false},
		{"a/", false},
		{"a\x00b", false},
	}
	for _, tt := range tests {
		if got := validFolderName(tt.name); got != tt.ok {
			t.Errorf("validFolderName(%q) = %v, want %v", tt.name, got, tt.ok)
		}
	}
}

// A failed Configure leaves no container; check-mail must not crash aerc.
func TestCheckMailUnconfigured(t *testing.T) {
	messages := make(chan types.WorkerMessage, 1)
	w := newTestWorker("unconfigured", messages)
	w.handleCheckMail(&types.CheckMail{Command: "true", Timeout: time.Minute}, "")
	if _, ok := (<-messages).(*types.Error); !ok {
		t.Fatal("want an error reply")
	}
}

// nopWatcher stands in for the inotify watcher, which has no Close and
// would leak a file descriptor per test.
type nopWatcher struct{}

func (nopWatcher) Configure(string) error         { return nil }
func (nopWatcher) Events() chan *watchers.FSEvent { return nil }
func (nopWatcher) Add(string) error               { return nil }
func (nopWatcher) Remove(string) error            { return nil }

func newTestWorker(name string, messages chan types.WorkerMessage) *Worker {
	return &Worker{worker: types.NewWorker(name, messages), watcher: nopWatcher{}}
}

// A fetch that skipped messages and a failing check-mail-cmd are both
// reported.
func TestCheckMailReportsSkippedAndCommandErrors(t *testing.T) {
	addr, _ := loginServer(t, func(int32) string { return "+OK" }, true)
	messages := make(chan types.WorkerMessage, 16)
	w := newTestWorker("both", messages)
	c, err := NewContainer(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	w.c = c
	if err := c.Store.Dir("INBOX").Init(); err != nil {
		t.Fatal(err)
	}
	w.pop3 = &pop3Fetcher{conf: pop3Config{
		addr:      addr,
		options:   pop3.Options{Security: pop3.SecurityNone, Timeout: time.Minute},
		folder:    "INBOX",
		statePath: filepath.Join(t.TempDir(), "acct.uidl"),
	}}
	w.handleCheckMail(&types.CheckMail{Command: "echo cmdfail >&2; exit 1", Timeout: time.Minute}, "")
	for {
		select {
		case m := <-messages:
			e, ok := m.(*types.Error)
			if !ok {
				continue
			}
			for _, want := range []string{"cmdfail", "uid-x"} {
				if !strings.Contains(e.Error.Error(), want) {
					t.Errorf("error %q does not mention %q", e.Error, want)
				}
			}
			return
		default:
			t.Fatal("no error reply")
		}
	}
}

func TestSearchFolder(t *testing.T) {
	root := t.TempDir()
	c, err := NewContainer(root, false)
	if err != nil {
		t.Fatal(err)
	}
	inbox := c.Store.Dir("INBOX")
	if err := inbox.Init(); err != nil {
		t.Fatal(err)
	}
	for i, flags := range []string{"S", "", "FS"} {
		name := fmt.Sprintf("%d.M%d.host:2,%s", 1700000000+i, i, flags)
		body := fmt.Sprintf("Subject: message %d\n\nbody\n", i)
		if err := os.WriteFile(filepath.Join(string(inbox), "cur", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	w := newTestWorker("search", nil)
	w.c = c
	tests := []struct {
		name string
		part types.SearchCriteriaPart
		want int
	}{
		{"flags only, sequential", types.SearchCriteriaPart{WithFlags: models.SeenFlag}, 2},
		{"subject, worker pool", types.SearchCriteriaPart{Terms: []string{"message 1"}}, 1},
	}
	for _, tt := range tests {
		got, _, err := w.search(t.Context(), inbox, &types.SearchCriteria{Match: &tt.part})
		if err != nil || len(got) != tt.want {
			t.Errorf("%s: %v, %v; want %d results", tt.name, got, err, tt.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	part := types.SearchCriteriaPart{Terms: []string{"message"}}
	if _, _, err := w.search(ctx, inbox, &types.SearchCriteria{Match: &part}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled search: err = %v", err)
	}
}

// hcacheFolder writes msgs into a fresh maildir INBOX and returns a
// container whose header cache uses a database in a temporary directory.
func hcacheFolder(t *testing.T, msgs []string, verify bool) (*Container, maildir.Dir, *headerCache) {
	t.Helper()
	root := t.TempDir()
	c, err := NewContainer(root, false)
	if err != nil {
		t.Fatal(err)
	}
	inbox := c.Store.Dir("INBOX")
	if err := inbox.Init(); err != nil {
		t.Fatal(err)
	}
	for i, body := range msgs {
		name := fmt.Sprintf("%d.M%d.host:2,S", 1700000000+i, i)
		if err := os.WriteFile(filepath.Join(string(inbox), "cur", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := leveldb.OpenFile(filepath.Join(t.TempDir(), "db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	hc := &headerCache{db: db, verify: verify}
	t.Cleanup(func() { _ = hc.close() })
	c.hcache = hc
	return c, inbox, hc
}

var hcacheMessages = []string{
	"From: Alice <alice@example.com>\nTo: Bob <bob@example.com>, carol@example.com\n" +
		"Cc: =?utf-8?q?D=C3=A9sir=C3=A9e?= <d@example.com>\n" +
		"Subject: =?utf-8?b?UmU6IGNhZsOp?=\nDate: Mon, 02 Jan 2026 10:00:00 -0500\n" +
		"Message-ID: <a@example.com>\nIn-Reply-To: <p@example.com>\n" +
		"References: <r@example.com>\n <p@example.com>\n\nbody\n",
	"Subject: no date, no addresses\n\n",
	"From: broken <<\nDate: not a date\nSubject: still parsed\n\nbody\n",
	"From: x@example.com\nSubject: multipart\nContent-Type: multipart/mixed; boundary=b\n\n" +
		"--b\nContent-Type: text/plain\n\nhi\n--b--\n",
}

// proof: none; evidence: witnesses. Headers served by the cache equal the
// ones parsed by rfc822.MessageHeaders, the path used before the cache.
func TestHeaderCacheEquivalence(t *testing.T) {
	c, inbox, hc := hcacheFolder(t, hcacheMessages, false)
	uids, err := c.UIDs(inbox)
	if err != nil {
		t.Fatal(err)
	}
	parsed := map[models.UID]*models.MessageInfo{}
	for _, uid := range uids {
		m, _ := c.Message(inbox, uid)
		info, err := rfc822.MessageHeaders(m)
		if err != nil {
			t.Fatal(err)
		}
		info.Size, _ = m.Size()
		info.InternalDate = m.InternalDate()
		parsed[uid] = info
		// fills the cache
		if _, err := m.MessageHeaders(); err != nil {
			t.Fatal(err)
		}
	}
	c.SaveHeaderCache(inbox, uids)
	// A new container and cache instance: everything comes from the db.
	c2, err := NewContainer(c.root, false)
	if err != nil {
		t.Fatal(err)
	}
	c2.hcache = &headerCache{db: hc.db}
	if _, err := c2.UIDs(inbox); err != nil {
		t.Fatal(err)
	}
	for _, uid := range uids {
		m, _ := c2.Message(inbox, uid)
		got, err := m.MessageHeaders()
		if err != nil {
			t.Fatal(err)
		}
		want := parsed[uid]
		// time.Time: gob keeps the instant and offset, not the zone name.
		ge, we := *got.Envelope, *want.Envelope
		if !ge.Date.Equal(we.Date) || !got.InternalDate.Equal(want.InternalDate) {
			t.Errorf("%s: dates %v/%v, want %v/%v", uid, ge.Date, got.InternalDate, we.Date, want.InternalDate)
		}
		ge.Date, we.Date = time.Time{}, time.Time{}
		if !reflect.DeepEqual(ge, we) || !slices.Equal(got.Refs, want.Refs) ||
			got.Size != want.Size || got.Flags != want.Flags {
			t.Errorf("%s:\n got %+v %v %d %v\nwant %+v %v %d %v", uid,
				ge, got.Refs, got.Size, got.Flags, we, want.Refs, want.Size, want.Flags)
		}
	}
}

// Without cache-verify a cached entry is trusted (maildir files never
// change); with it, a changed file is parsed again.
func TestHeaderCacheVerify(t *testing.T) {
	for _, verify := range []bool{false, true} {
		c, inbox, _ := hcacheFolder(t, []string{"Subject: old\n\n"}, verify)
		uids, _ := c.UIDs(inbox)
		m, _ := c.Message(inbox, uids[0])
		if _, err := m.MessageHeaders(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(string(inbox), "cur", string(uids[0])+":2,S")
		if err := os.WriteFile(path, []byte("Subject: rewritten\n\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		// a fresh Message: no in-memory copy
		c.msgCache = map[models.UID]*Message{}
		m, _ = c.Message(inbox, uids[0])
		info, err := m.MessageHeaders()
		if err != nil {
			t.Fatal(err)
		}
		want := map[bool]string{false: "old", true: "rewritten"}[verify]
		if info.Envelope.Subject != want {
			t.Errorf("verify=%v: subject %q, want %q", verify, info.Envelope.Subject, want)
		}
	}
}

// Saving keeps only listed messages; a damaged or old-version value is
// rebuilt, never an error.
func TestHeaderCacheStore(t *testing.T) {
	_, _, hc := hcacheFolder(t, nil, false)
	rec := hcRecord{Subject: "s", Size: 3}
	hc.put("INBOX", "a", rec)
	hc.put("INBOX", "b", rec)
	hc.save("INBOX", map[string]struct{}{"a": {}})
	first, err := hc.db.Get([]byte("INBOX"), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Loading another folder drops INBOX from memory.
	if _, ok := hc.get("Other", "x"); ok {
		t.Fatal("unexpected entry")
	}
	if got, ok := hc.get("INBOX", "a"); !ok || got.Subject != "s" {
		t.Errorf("a = %+v, %v", got, ok)
	}
	if _, ok := hc.get("INBOX", "b"); ok {
		t.Error("b was not pruned")
	}
	// Same content, same bytes.
	hc.put("INBOX", "a", rec)
	hc.save("INBOX", nil)
	if again, _ := hc.db.Get([]byte("INBOX"), nil); !bytes.Equal(first, again) {
		t.Error("saving the same entries gave different bytes")
	}
	for name, value := range map[string][]byte{
		"garbage":     []byte("not gob"),
		"old version": gobValue(t, hcValue{Version: hcacheVersion + 1}),
		"truncated":   first[:len(first)/2],
	} {
		if err := hc.db.Put([]byte(name), value, nil); err != nil {
			t.Fatal(err)
		}
		if _, ok := hc.get(name, "a"); ok {
			t.Errorf("%s: entry found in a damaged value", name)
		}
	}
}

func gobValue(t *testing.T, v any) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(v); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Header searches are answered from the cache, except on headers it does
// not keep.
func TestHeaderCacheSearch(t *testing.T) {
	c, inbox, _ := hcacheFolder(t, []string{"From: alice@example.com\nX-Tag: blue\nSubject: hi\n\n"}, false)
	uids, _ := c.UIDs(inbox)
	m, _ := c.Message(inbox, uids[0])
	if _, ok := m.CachedHeader([]string{"from", "Subject"}); !ok {
		t.Fatal("From and Subject not served from the cache")
	}
	if _, ok := m.CachedHeader([]string{"X-Tag"}); ok {
		t.Fatal("X-Tag served from the cache, which does not keep it")
	}
	w := newTestWorker("hc", nil)
	w.c = c
	for _, part := range []types.SearchCriteriaPart{
		{From: []string{"alice"}},
		{Headers: textproto.MIMEHeader{"X-Tag": {"blue"}}},
		{Terms: []string{"hi"}},
	} {
		got, _, err := w.search(t.Context(), inbox, &types.SearchCriteria{Match: &part})
		if err != nil || len(got) != 1 {
			t.Errorf("%+v: %v, %v; want one match", part, got, err)
		}
	}
}

// A plain folder listing never loads the cache; a sort does, once, and
// keeps the order of the listing.
func TestHeaderCacheLoadedOnlyForSort(t *testing.T) {
	c, inbox, hc := hcacheFolder(t, hcacheMessages, false)
	uids, err := c.UIDs(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if hc.entries != nil {
		t.Fatal("listing loaded the header cache")
	}
	w := newTestWorker("hc", nil)
	w.c = c
	infos, err := w.sortHeaders(t.Context(), inbox, uids)
	if err != nil {
		t.Fatal(err)
	}
	if hc.entries == nil || len(infos) != len(uids) {
		t.Fatalf("after sort: cache loaded %v, %d infos for %d uids", hc.entries != nil, len(infos), len(uids))
	}
	for i, info := range infos {
		if info.Uid != uids[i] {
			t.Errorf("infos[%d] = %s, want %s", i, info.Uid, uids[i])
		}
	}
}

// check-mail lists other folders while a pass runs (msgCache then holds
// another folder): the pass must neither fill nor prune from that list.
func TestHeaderCacheOtherFolderListed(t *testing.T) {
	c, inbox, hc := hcacheFolder(t, hcacheMessages, false)
	other := c.Store.Dir("Other")
	if err := other.Init(); err != nil {
		t.Fatal(err)
	}
	w := newTestWorker("hc", nil)
	w.c = c
	uids, err := c.UIDs(inbox)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sortHeaders(t.Context(), inbox, uids); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UIDs(other); err != nil {
		t.Fatal(err)
	}
	c.SaveHeaderCache(inbox, uids)
	saved, err := hc.load(c.folderKey(inbox))
	if err != nil || len(saved) != len(uids) {
		t.Fatalf("saved %d entries, %v; want %d", len(saved), err, len(uids))
	}
	// A fresh cache instance: fill must find every message of inbox even
	// though msgCache holds the other folder.
	c.hcache = &headerCache{db: hc.db}
	if _, err := c.UIDs(other); err != nil {
		t.Fatal(err)
	}
	c.FillHeaders(inbox, uids)
	for _, uid := range uids {
		m, _ := c.Message(inbox, uid)
		if m.hdr.Load() == nil {
			t.Errorf("%s not filled from the cache", uid)
		}
	}
}

// proof: none; evidence: witnesses. Each name maps to one path element
// inside the directory, and distinct names never collide.
func TestAccountFileName(t *testing.T) {
	names := []string{"MAIL", "a/b", "a%2Fb", ".", "..", "...", "", "%00", "a b", "x/../y"}
	seen := map[string]string{}
	for _, n := range names {
		f := accountFileName(n)
		if !filepath.IsLocal(f) || strings.ContainsAny(f, "/\x00") || f == "." || f == ".." {
			t.Errorf("%q -> %q: not a single local path element", n, f)
		}
		if prev, ok := seen[f]; ok {
			t.Errorf("%q and %q both map to %q", prev, n, f)
		}
		seen[f] = n
	}
}

// Values of removed folders go: at once through aerc, at the next start
// for folders removed or renamed by other programs.
func TestHeaderCacheForgetFolders(t *testing.T) {
	for _, pp := range []bool{false, true} {
		root := t.TempDir()
		c, err := NewContainer(root, pp)
		if err != nil {
			t.Fatal(err)
		}
		db, err := leveldb.OpenFile(filepath.Join(t.TempDir(), "db"), nil)
		if err != nil {
			t.Fatal(err)
		}
		hc := &headerCache{db: db}
		c.hcache = hc
		names := []string{"INBOX", "Kept", "Removed", "Gone"}
		for _, n := range names {
			d := c.Store.Dir(n)
			if err := d.Init(); err != nil {
				t.Fatal(err)
			}
			hc.put(c.folderKey(d), "k", hcRecord{Subject: n})
			hc.save(c.folderKey(d), nil)
		}
		w := newTestWorker("hc", nil)
		w.c = c
		if err := w.handleRemoveDirectory(&types.RemoveDirectory{Directory: "Removed"}); err != nil {
			t.Fatal(err)
		}
		// removed behind aerc's back
		if err := os.RemoveAll(string(c.Store.Dir("Gone"))); err != nil {
			t.Fatal(err)
		}
		c.PruneHeaderCache()
		for _, n := range names {
			_, err := db.Get([]byte(c.folderKey(c.Store.Dir(n))), nil)
			present := err == nil
			if want := n == "INBOX" || n == "Kept"; present != want {
				t.Errorf("maildirpp=%v %s: cached %v, want %v", pp, n, present, want)
			}
		}
		_ = hc.close()
	}
}

// Few changes are saved as a delta beside the untouched base; past
// 1/hcDeltaRatio of the folder it is rewritten in full and the delta goes.
// Reloading gives the same entries either way.
func TestHeaderCacheDelta(t *testing.T) {
	_, _, hc := hcacheFolder(t, nil, false)
	live := map[string]struct{}{}
	for i := range 80 {
		k := fmt.Sprintf("m%02d", i)
		hc.put("F", k, hcRecord{Subject: k})
		live[k] = struct{}{}
	}
	hc.save("F", live)
	base, _ := hc.db.Get([]byte("F"), nil)

	// 3 changes: a new message, a changed one, a removed one.
	hc.put("F", "new", hcRecord{Subject: "new"})
	hc.put("F", "m01", hcRecord{Subject: "changed"})
	delete(live, "m02")
	live["new"] = struct{}{}
	hc.save("F", live)
	if again, _ := hc.db.Get([]byte("F"), nil); !bytes.Equal(base, again) {
		t.Fatal("base rewritten for 3 changes")
	}
	if _, err := hc.db.Get(deltaKey("F"), nil); err != nil {
		t.Fatalf("no delta: %v", err)
	}
	check := func(want map[string]string) {
		t.Helper()
		fresh := &headerCache{db: hc.db}
		got, err := fresh.load("F")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Errorf("%d entries, want %d", len(got), len(want))
		}
		for k, subj := range want {
			if got[k].Subject != subj {
				t.Errorf("%s: subject %q, want %q", k, got[k].Subject, subj)
			}
		}
	}
	want := map[string]string{}
	for k := range live {
		want[k] = k
	}
	want["m01"] = "changed"
	check(want)

	// Past the ratio: full rewrite, delta deleted.
	for i := range 20 {
		k := fmt.Sprintf("x%02d", i)
		hc.put("F", k, hcRecord{Subject: k})
		live[k] = struct{}{}
		want[k] = k
	}
	hc.save("F", live)
	if _, err := hc.db.Get(deltaKey("F"), nil); !errors.Is(err, leveldb.ErrNotFound) {
		t.Errorf("delta kept after a full rewrite: %v", err)
	}
	check(want)
}

// After close (aerc exiting) the cache does nothing: a pass still running
// parses files as without a cache, and nothing touches the database.
func TestHeaderCacheClosed(t *testing.T) {
	c, inbox, hc := hcacheFolder(t, hcacheMessages, false)
	if err := hc.close(); err != nil {
		t.Fatal(err)
	}
	uids, _ := c.UIDs(inbox)
	w := newTestWorker("hc", nil)
	w.c = c
	infos, err := w.sortHeaders(t.Context(), inbox, uids)
	if err != nil || len(infos) != len(uids) {
		t.Fatalf("after close: %d infos, %v", len(infos), err)
	}
	c.SaveHeaderCache(inbox, uids)
	c.ForgetHeaderCache(inbox)
	c.PruneHeaderCache()
	if err := hc.close(); err != nil {
		t.Errorf("second close: %v", err)
	}
}
