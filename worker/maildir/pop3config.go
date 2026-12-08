package maildir

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/seamanticus/aerc/config"
	"github.com/seamanticus/aerc/lib/auth"
	"github.com/seamanticus/aerc/lib/pop3"
	"github.com/seamanticus/aerc/lib/xdg"
)

// serverRetention says when fetched messages are deleted from the POP3
// server: never (keep), right after delivery (delete), or once they were
// first seen at least N days ago. The zero value is keep.
type serverRetention struct {
	tag  retentionTag
	days int
}

type retentionTag uint8

const (
	tagKeep retentionTag = iota
	tagDelete
	tagKeepDays
)

// Bounds days so that days*24h cannot overflow time.Duration.
const maxKeepDays = 36500

func deleteRetention() serverRetention {
	return serverRetention{tag: tagDelete}
}

// keepDays returns false unless 1 <= days <= maxKeepDays.
func keepDays(days int) (serverRetention, bool) {
	if days < 1 || days > maxKeepDays {
		return serverRetention{}, false
	}
	return serverRetention{tag: tagKeepDays, days: days}, true
}

// Match is the eliminator: one function per case. Only Match reads the tag.
func (r serverRetention) Match[R any](keep func() R, del func() R, days func(int) R) R {
	switch r.tag {
	case tagKeep:
		return keep()
	case tagDelete:
		return del()
	case tagKeepDays:
		return days(r.days)
	default:
		panic("invariant: unknown retentionTag")
	}
}

func (r serverRetention) String() string {
	return r.Match(
		func() string { return "keep" },
		func() string { return "delete" },
		func(d int) string { return strconv.Itoa(d) + "d" })
}

// parseServerRetention parses "keep", "delete" or "<N>d".
func parseServerRetention(s string) (serverRetention, error) {
	switch s {
	case "keep":
		return serverRetention{}, nil
	case "delete":
		return deleteRetention(), nil
	}
	digits, ok := strings.CutSuffix(s, "d")
	if ok && digits != "" && strings.Trim(digits, "0123456789") == "" {
		if n, err := strconv.Atoi(digits); err == nil {
			if r, ok := keepDays(n); ok {
				return r, nil
			}
		}
		return serverRetention{}, fmt.Errorf(
			"pop3-server-retention: %q: days must be between 1 and %d", s, maxKeepDays)
	}
	return serverRetention{}, fmt.Errorf(
		"pop3-server-retention: %q: expected keep, delete or <N>d", s)
}

// loginMethod selects how the fetcher logs in.
type loginMethod uint8

const (
	// loginAuto uses SASL PLAIN if the server lists it, else USER/PASS.
	loginAuto loginMethod = iota
	loginPlain
	loginUser
	loginMethodCount
)

const (
	defaultMaxMessageMiB = 50
	// 1 TiB; keeps the byte count far from overflowing int64.
	maxMessageMiB = 1 << 20
)

type pop3Config struct {
	addr      string
	options   pop3.Options
	login     loginMethod
	user      string
	password  string
	retention serverRetention
	// maxMessageSize in bytes, 0 for no limit.
	maxMessageSize int64
	// folder is the maildir folder receiving the messages, as named on
	// disk (before folder-map).
	folder string
	// statePath is the UIDL state file, set by the worker.
	statePath string
}

// parsePop3Config reads pop3-source, pop3-server-retention and pop3-timeout.
// pop3-timeout falls back to check-mail-timeout.
func parsePop3Config(
	source string, params map[string]string, checkMailTimeout time.Duration,
) (pop3Config, error) {
	var c pop3Config
	u, err := config.ParseURLRedacted(source)
	if err != nil {
		return c, fmt.Errorf("pop3-source: %w", err)
	}
	protocol, mech, err := auth.ParseScheme(u)
	if err != nil {
		return c, fmt.Errorf("pop3-source: %w", err)
	}
	port := "110"
	switch protocol {
	case "pop3s":
		c.options.Security = pop3.SecurityTLS
		port = "995"
	case "pop3":
		c.options.Security = pop3.SecuritySTARTTLS
	case "pop3+insecure":
		c.options.Security = pop3.SecurityNone
	default:
		return c, fmt.Errorf("pop3-source: unsupported scheme %q", u.Scheme)
	}
	switch mech {
	case "":
		c.login = loginAuto
	case "plain":
		c.login = loginPlain
	case "user":
		c.login = loginUser
	default:
		return c, fmt.Errorf("pop3-source: unsupported auth method %q (use plain or user)", mech)
	}
	host := u.Hostname()
	if host == "" {
		return c, errors.New("pop3-source: missing host")
	}
	if u.Path != "" || u.RawQuery != "" {
		return c, errors.New("pop3-source: unexpected path or query")
	}
	if u.Port() != "" {
		port = u.Port()
	}
	c.addr = net.JoinHostPort(host, port)
	c.options.TLSConfig = &tls.Config{ServerName: host}
	c.user = u.User.Username()
	password, ok := u.User.Password()
	if c.user == "" || !ok {
		return c, errors.New("pop3-source: missing user name or password (set pop3-cred-cmd)")
	}
	c.password = password

	if s, ok := params["pop3-server-retention"]; ok {
		if c.retention, err = parseServerRetention(s); err != nil {
			return c, err
		}
	}
	c.maxMessageSize = defaultMaxMessageMiB << 20
	if s, ok := params["pop3-max-message-size"]; ok {
		mib, err := strconv.ParseInt(s, 10, 64)
		if err != nil || mib < 0 || mib > maxMessageMiB {
			return c, fmt.Errorf(
				"pop3-max-message-size: %q: expected MiB between 0 (no limit) and %d", s, maxMessageMiB)
		}
		c.maxMessageSize = mib << 20
	}
	c.folder = "INBOX"
	if s, ok := params["pop3-folder"]; ok {
		if !validFolderName(s) {
			return c, fmt.Errorf("pop3-folder: %q: expected a folder name inside the maildir", s)
		}
		c.folder = s
	}
	c.options.Timeout = checkMailTimeout
	if s, ok := params["pop3-timeout"]; ok {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return c, fmt.Errorf("pop3-timeout: %q: expected a positive duration", s)
		}
		c.options.Timeout = d
	}
	return c, nil
}

// pop3StatePath returns the state file of an account and server. A server
// or user change thus starts from an empty state: unique-ids are only
// unique within one maildrop, and a stale one matching a new message would
// skip it, or delete it unfetched. The account name becomes a directory, so
// it must be one path element that stays in the state directory.
func pop3StatePath(account string, c pop3Config) (string, error) {
	if err := checkAccountFileName(account); err != nil {
		return "", fmt.Errorf("pop3-source: %w", err)
	}
	// PathEscape turns "/" into %2F and "%" into %25; the last "@" ends the
	// user, since hosts have none. Host names are case insensitive.
	name := url.PathEscape(c.user) + "@" + strings.ToLower(c.addr) + ".uidl"
	return xdg.StatePath("aerc", "pop3", account, name), nil
}

// validFolderName accepts names whose "/"-separated parts are neither empty,
// "." nor "..". The maildir store maps them inside the maildir: "." alone
// would be the root, which plain maildir never lists, and in maildir++ it
// becomes ".." (Store.Dir prefixes a dot), the parent of the maildir.
func validFolderName(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return false
		}
	}
	return true
}

// checkAccountFileName refuses account names that are not one path element
// staying in its directory, for the state and cache paths built from them.
func checkAccountFileName(account string) error {
	if !filepath.IsLocal(account) || strings.ContainsAny(account, "/\x00") {
		return fmt.Errorf("account name %q cannot be used as a file name", account)
	}
	return nil
}
