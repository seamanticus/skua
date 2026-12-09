package maildir

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/emersion/go-maildir"
	"github.com/emersion/go-sasl"

	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/pop3"
)

// After this many consecutive rejected logins the fetcher stops trying until
// aerc restarts: servers may lock an account after repeated failures, and
// the password, read once at startup, cannot change before then.
const maxLoginFailures = 2

// pop3Fetcher is the POP3 fetcher of one account. check-mail runs it from
// its own goroutine.
type pop3Fetcher struct {
	conf          pop3Config
	loginFailures atomic.Int32
}

func (f *pop3Fetcher) fetch(ctx context.Context, inbox maildir.Dir, now time.Time) (int, error) {
	if f.loginFailures.Load() >= maxLoginFailures {
		return 0, errors.New("pop3: login failed twice; not trying again until aerc restarts")
	}
	// Failures count only when consecutive: any accepted login resets them.
	n, err := fetchPop3(ctx, f.conf, inbox, now, func() { f.loginFailures.Store(0) })
	if ae, ok := errors.AsType[*pop3.AuthError](err); ok && !ae.Temporary() {
		if f.loginFailures.Add(1) >= maxLoginFailures {
			return n, fmt.Errorf("%w; giving up until aerc restarts", err)
		}
		return n, fmt.Errorf("%w; trying once more at the next check", err)
	}
	return n, err
}

// fetchPop3 delivers the messages of the POP3 maildrop that were not fetched
// before into inbox and applies the server retention. It returns the number
// of messages delivered. loggedIn is called once the server accepts the login.
func fetchPop3(
	ctx context.Context, conf pop3Config, inbox maildir.Dir, now time.Time, loggedIn func(),
) (int, error) {
	// Never created here: a mistyped name would hide new mail in a folder
	// nobody looks at.
	for _, sub := range []string{"tmp", "new", "cur"} {
		if fi, err := os.Stat(filepath.Join(string(inbox), sub)); err != nil || !fi.IsDir() {
			return 0, fmt.Errorf("pop3-folder %q: %s is not a maildir folder", conf.folder, inbox)
		}
	}
	// Locked before connecting: a second aerc must not fetch the same
	// messages concurrently.
	state, err := openUidlState(ctx, conf.statePath)
	if err != nil {
		return 0, err
	}
	defer state.close()
	c, err := pop3.Dial(ctx, conf.addr, conf.options)
	if err != nil {
		return 0, err
	}
	defer func() { _ = c.Close() }()
	if err := login(ctx, c, conf); err != nil {
		return 0, err
	}
	loggedIn()
	return syncPop3(ctx, c, state, conf.retention, conf.maxMessageSize, inbox, now)
}

func login(ctx context.Context, c *pop3.Client, conf pop3Config) error {
	method := conf.login
	if method == loginAuto {
		caps, err := c.Capa(ctx)
		if err != nil {
			return err
		}
		method = loginUser
		if caps.SASL("PLAIN") {
			method = loginPlain
		}
	}
	switch method {
	case loginPlain:
		return c.Auth(ctx, sasl.NewPlainClient("", conf.user, conf.password))
	case loginUser:
		return c.User(ctx, conf.user, conf.password)
	case loginAuto:
		panic("invariant: loginAuto resolved above")
	default:
		panic("invariant: unknown loginMethod")
	}
}

// syncPop3 follows mpop's order so that a crash never loses a message and
// never fetches it twice: deliver, record the UIDL, then DELE, which the
// server only applies on QUIT.
func syncPop3(
	ctx context.Context, c *pop3.Client, state *uidlState,
	retention serverRetention, maxSize int64, inbox maildir.Dir, now time.Time,
) (int, error) {
	msgs, err := c.Uidl(ctx)
	if _, ok := errors.AsType[*pop3.ServerError](err); ok {
		return 0, fmt.Errorf("pop3: server does not support UIDL, which is required: %w", err)
	}
	if err != nil {
		return 0, err
	}
	// The state is keyed by UID: a second message with the same UID would
	// count as fetched and could be deleted without ever being delivered.
	listed := make(map[string]struct{}, len(msgs))
	for _, m := range msgs {
		if _, dup := listed[m.UID]; dup {
			return 0, fmt.Errorf("pop3: server lists unique-id %q twice; nothing fetched", m.UID)
		}
		listed[m.UID] = struct{}{}
	}
	var sizes map[int]int64
	if maxSize > 0 {
		if sizes, err = c.List(ctx); err != nil {
			return 0, err
		}
	}
	delivered := 0
	var skipped []error
	for _, m := range msgs {
		firstSeen, ok := state.seen[m.UID]
		if !ok {
			if size := sizes[m.Number]; size > maxSize && maxSize > 0 {
				skipped = append(skipped, fmt.Errorf(
					"message %s: %d bytes, over pop3-max-message-size", m.UID, size))
				continue
			}
			err := deliver(ctx, inbox, func(w io.Writer) error {
				if maxSize > 0 {
					w = &limitWriter{w: w, left: maxSize}
				}
				return c.Retr(ctx, m.Number, w)
			})
			// The server refused this message only: leave it unrecorded
			// and on the server, and try it again at the next check.
			if se, ok := errors.AsType[*pop3.ServerError](err); ok {
				skipped = append(skipped, fmt.Errorf("message %s: %w", m.UID, se))
				continue
			}
			if err != nil {
				return delivered, fmt.Errorf("pop3: message %s: %w", m.UID, err)
			}
			if err := state.record(m.UID, now); err != nil {
				return delivered, err
			}
			firstSeen = now
			delivered++
		}
		if expired(retention, firstSeen, now) {
			if err := c.Dele(ctx, m.Number); err != nil {
				return delivered, err
			}
			// A server may give this unique-id to a new message once
			// this one is gone (RFC 1939 only forbids reuse while it
			// exists); remembering it would skip and delete that one.
			delete(listed, m.UID)
		}
	}
	// Forgotten on disk before QUIT applies the DELEs. If QUIT fails, the
	// messages stay on the server and are fetched again: a duplicate,
	// never a loss.
	if err := state.keepOnly(listed); err != nil {
		return delivered, err
	}
	if err := c.Quit(ctx); err != nil {
		return delivered, err
	}
	if len(skipped) > 0 {
		return delivered, &skippedError{errors.Join(skipped...)}
	}
	return delivered, nil
}

// skippedError reports messages the server refused to send. The session
// itself succeeded: everything else was fetched.
type skippedError struct {
	err error
}

func (e *skippedError) Error() string {
	return "pop3: messages left on the server, retried at the next check: " + e.err.Error()
}

func (e *skippedError) Unwrap() error { return e.err }

var errTooLarge = errors.New("larger than pop3-max-message-size; the server reported a smaller size")

// limitWriter fails once more than left bytes are written. It stops a
// server that sends more than its LIST size from filling the disk; the
// session then ends, as the rest of the message cannot be skipped.
type limitWriter struct {
	w    io.Writer
	left int64
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > l.left {
		return 0, errTooLarge
	}
	l.left -= int64(len(p))
	return l.w.Write(p)
}

// expired reports whether a message first seen at firstSeen is deleted
// from the server at now.
func expired(r serverRetention, firstSeen, now time.Time) bool {
	return r.Match(
		func() bool { return false },
		func() bool { return true },
		func(days int) bool {
			return now.Sub(firstSeen) >= time.Duration(days)*24*time.Hour
		})
}

// deliver writes a message into inbox/tmp, syncs it to disk and only then
// moves it into inbox/new, so new/ never holds a partial message.
func deliver(ctx context.Context, inbox maildir.Dir, write func(io.Writer) error) error {
	// File I/O cannot be interrupted: a cancelled check stops before the
	// next message, never inside one.
	if err := ctx.Err(); err != nil {
		return err
	}
	host, err := os.Hostname()
	if err != nil {
		host = "localhost"
	}
	// Maildir names are time.unique.host; '/' and ':' are escaped in host.
	host = strings.NewReplacer("/", `\057`, ":", `\072`).Replace(host)
	name := fmt.Sprintf("%d.R%s.%s", time.Now().Unix(), rand.Text(), host)
	tmp := filepath.Join(string(inbox), "tmp", name)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(f)
	err = write(bw)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	newDir := filepath.Join(string(inbox), "new")
	if err := os.Rename(tmp, filepath.Join(newDir, name)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDir(newDir)
}

// mkdirAllSync is os.MkdirAll that also syncs the parent of every directory
// it creates, so the state directory survives a crash right after.
func mkdirAllSync(dir string) error {
	if fi, err := os.Stat(dir); err == nil {
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a directory", dir)
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := mkdirAllSync(parent); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return syncDir(parent)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// uidlState is the list of UIDLs already delivered, with the time each was
// first seen, in a text file of "<unix seconds> <uidl>" lines. Deliveries
// are appended and synced one by one; keepOnly rewrites the file atomically.
type uidlState struct {
	path string
	seen map[string]time.Time
	file *os.File
	lock *os.File
}

func openUidlState(ctx context.Context, path string) (*uidlState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := mkdirAllSync(filepath.Dir(path)); err != nil {
		return nil, fmt.Errorf("pop3 state: %w", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("pop3 state: %w", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("pop3: another fetch for this account is running")
		}
		return nil, fmt.Errorf("pop3 state: lock: %w", err)
	}
	s := &uidlState{path: path, seen: make(map[string]time.Time), lock: lock}
	if err := s.open(); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

// open opens the state file for appending, creating it if needed, and loads
// it. A last line without '\n' is the record of an interrupted run: its
// message was delivered but never deleted, so dropping the line costs a
// duplicate, while trusting a truncated unique-id could match another
// message and delete it unfetched. The line is cut off so that the next
// record starts on a line of its own.
func (s *uidlState) open() error {
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_EXCL|os.O_RDWR|os.O_APPEND, 0o600)
	if err == nil {
		s.file = f
		// Persist the new directory entry before any record relies on it.
		return syncDir(filepath.Dir(s.path))
	}
	if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("pop3 state: %w", err)
	}
	if s.file, err = os.OpenFile(s.path, os.O_RDWR|os.O_APPEND, 0o600); err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	data, err := io.ReadAll(s.file)
	if err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	complete := data[:bytes.LastIndexByte(data, '\n')+1]
	n := 0
	for line := range strings.Lines(string(complete)) {
		n++
		unix, uid, ok := parseStateLine(strings.TrimSuffix(line, "\n"))
		if !ok {
			// Refuse rather than guess which messages were fetched.
			return fmt.Errorf("pop3 state: %s:%d: malformed line", s.path, n)
		}
		s.seen[uid] = time.Unix(unix, 0)
	}
	if len(complete) < len(data) {
		log.Warnf("pop3 state: %s: dropping an incomplete last line", s.path)
		if err := s.file.Truncate(int64(len(complete))); err != nil {
			return fmt.Errorf("pop3 state: %w", err)
		}
		if err := s.file.Sync(); err != nil {
			return fmt.Errorf("pop3 state: %w", err)
		}
	}
	return nil
}

func parseStateLine(line string) (int64, string, bool) {
	ts, uid, ok := strings.Cut(line, " ")
	if !ok || !pop3.ValidUID(uid) {
		return 0, "", false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return unix, uid, true
}

func (s *uidlState) record(uid string, t time.Time) error {
	if _, err := fmt.Fprintf(s.file, "%d %s\n", t.Unix(), uid); err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	if err := s.file.Sync(); err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	s.seen[uid] = t
	return nil
}

// keepOnly forgets every unique-id not in keep: those the server no longer
// lists and those deleted in this session.
func (s *uidlState) keepOnly(keep map[string]struct{}) error {
	changed := false
	for uid := range s.seen {
		if _, ok := keep[uid]; !ok {
			delete(s.seen, uid)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	bw := bufio.NewWriter(f)
	for _, uid := range slices.Sorted(maps.Keys(s.seen)) {
		_, err = fmt.Fprintf(bw, "%d %s\n", s.seen[uid].Unix(), uid)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, s.path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("pop3 state: %w", err)
	}
	if err := syncDir(filepath.Dir(s.path)); err != nil {
		return err
	}
	// The append handle still refers to the replaced file.
	_ = s.file.Close()
	if s.file, err = os.OpenFile(s.path, os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
		return fmt.Errorf("pop3 state: %w", err)
	}
	return nil
}

// close releases the lock.
func (s *uidlState) close() {
	if s.file != nil {
		_ = s.file.Close()
	}
	_ = s.lock.Close()
}
