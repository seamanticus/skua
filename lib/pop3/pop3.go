// Package pop3 is a POP3 client (RFC 1939) with the extensions a mail
// fetcher needs: CAPA (RFC 2449), STLS (RFC 2595) and SASL AUTH (RFC 5034).
//
// Every method that does network I/O takes a context: cancelling it closes
// the connection, so a stalled server can never block the caller. Any error
// other than a server reply (*ServerError, *AuthError) leaves the session
// out of step with the server, so the client closes the connection and
// every later call returns that error.
package pop3

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-sasl"
)

// Security selects how the connection is protected.
type Security uint8

const (
	// SecurityTLS starts TLS before the greeting (pop3s, port 995).
	SecurityTLS Security = iota
	// SecuritySTARTTLS upgrades a plaintext connection with STLS and fails
	// if the server refuses (pop3, port 110).
	SecuritySTARTTLS
	// SecurityNone never encrypts.
	SecurityNone
	securityCount
)

// Longest response line accepted. RFC 1939 allows 512 octets; CAPA lines of
// some servers are longer.
const maxLine = 4096

// Bounds the memory a multi-line reply (CAPA, UIDL, LIST) may take: about
// 800000 UIDL lines.
const maxMultiBytes = 64 << 20

// RFC 5034: an AUTH command with its initial response must fit in 255
// octets including CRLF, otherwise the response is sent after a "+".
const maxAuthLine = 255

// Bounds a server that keeps sending challenges.
const maxAuthRounds = 16

type Options struct {
	Security Security
	// TLSConfig is used for SecurityTLS and SecuritySTARTTLS; it needs a
	// ServerName unless verification is disabled.
	TLSConfig *tls.Config
	// Timeout fails an operation when the connection stays idle this long
	// (no byte read or written); it also bounds connecting. Zero disables it.
	Timeout time.Duration
}

// ServerError is a -ERR reply. The session stays usable.
type ServerError struct {
	Command string
	Message string
}

func (e *ServerError) Error() string {
	return fmt.Sprintf("pop3: %s: %s", e.Command, e.Message)
}

// AuthError is a rejected login (USER/PASS or AUTH).
type AuthError struct {
	Message string
}

func (e *AuthError) Error() string {
	return "pop3: authentication failed: " + e.Message
}

// Temporary reports whether the server said the credentials may be right
// but the login cannot proceed now: the maildrop is locked by another
// client ([IN-USE], [LOGIN-DELAY], RFC 2449) or the server has a transient
// problem ([SYS/TEMP], RFC 3206).
func (e *AuthError) Temporary() bool {
	code, _, ok := strings.Cut(strings.TrimPrefix(e.Message, "["), "]")
	if !ok || !strings.HasPrefix(e.Message, "[") {
		return false
	}
	switch strings.ToUpper(code) {
	case "IN-USE", "LOGIN-DELAY", "SYS/TEMP":
		return true
	}
	return false
}

// Message identifies a message in the maildrop of the current session.
type Message struct {
	// Number is only valid in this session.
	Number int
	// UID is the server's unique-id, stable across sessions (UIDL).
	UID string
}

// Capabilities are the lines of a CAPA reply, e.g. "SASL PLAIN", "UIDL".
type Capabilities []string

// Has reports whether the capability name (the first word of a line) is
// listed.
func (c Capabilities) Has(name string) bool {
	for _, line := range c {
		if f := strings.Fields(line); len(f) > 0 && strings.EqualFold(f[0], name) {
			return true
		}
	}
	return false
}

// SASL reports whether the SASL capability lists the mechanism.
func (c Capabilities) SASL(mech string) bool {
	for _, line := range c {
		f := strings.Fields(line)
		if len(f) == 0 || !strings.EqualFold(f[0], "SASL") {
			continue
		}
		for _, m := range f[1:] {
			if strings.EqualFold(m, mech) {
				return true
			}
		}
	}
	return false
}

type Client struct {
	conn    net.Conn
	br      *bufio.Reader
	text    *textproto.Reader
	timeout time.Duration
	// err is set once the connection is closed or out of step.
	err error
}

// Dial connects to addr (host:port), sets up TLS as opts.Security says and
// reads the greeting.
func Dial(ctx context.Context, addr string, opts Options) (*Client, error) {
	d := net.Dialer{Timeout: opts.Timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("pop3: dial %s: %w", addr, err)
	}
	return NewClient(ctx, conn, opts)
}

// NewClient is Dial on an established connection. It closes conn on error.
func NewClient(ctx context.Context, conn net.Conn, opts Options) (*Client, error) {
	c := &Client{timeout: opts.Timeout}
	c.setConn(&idleConn{Conn: conn, timeout: opts.Timeout})
	err := c.do(ctx, func() error {
		switch opts.Security {
		case SecurityTLS:
			if err := c.startTLS(ctx, opts.TLSConfig); err != nil {
				return err
			}
		case SecuritySTARTTLS, SecurityNone:
		default:
			panic("invariant: unknown pop3.Security")
		}
		_, err := c.reply("greeting")
		return err
	})
	if err == nil && opts.Security == SecuritySTARTTLS {
		err = c.stls(ctx, opts.TLSConfig)
	}
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) stls(ctx context.Context, cfg *tls.Config) error {
	if _, err := c.cmd(ctx, "STLS"); err != nil {
		if _, ok := errors.AsType[*ServerError](err); ok {
			return fmt.Errorf("pop3: server refused STARTTLS: %w", err)
		}
		return err
	}
	return c.do(ctx, func() error {
		// Bytes sent before the handshake would be trusted as if they
		// came over TLS (STARTTLS command injection).
		if c.br.Buffered() > 0 {
			return errors.New("pop3: unexpected data after STLS reply")
		}
		return c.startTLS(ctx, cfg)
	})
}

func (c *Client) startTLS(ctx context.Context, cfg *tls.Config) error {
	tc := tls.Client(c.conn, cfg)
	if err := tc.HandshakeContext(ctx); err != nil {
		return fmt.Errorf("pop3: TLS handshake: %w", err)
	}
	c.setConn(tc)
	return nil
}

func (c *Client) setConn(conn net.Conn) {
	c.conn = conn
	c.br = bufio.NewReaderSize(conn, maxLine)
	c.text = textproto.NewReader(c.br)
}

// Close closes the connection without QUIT: messages marked with Dele are
// not removed.
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	if c.err == nil {
		c.err = errors.New("pop3: connection closed")
	}
	return c.conn.Close()
}

// Capa returns the server capabilities; empty if the server does not
// implement CAPA. Ask again after STLS and after login, the list may change.
func (c *Client) Capa(ctx context.Context) (Capabilities, error) {
	var caps Capabilities
	err := c.do(ctx, func() error {
		if err := c.writeLine("CAPA"); err != nil {
			return err
		}
		if _, err := c.reply("CAPA"); err != nil {
			return err
		}
		lines, err := c.readMulti()
		caps = lines
		return err
	})
	if _, ok := errors.AsType[*ServerError](err); ok {
		return nil, nil
	}
	return caps, err
}

// User logs in with USER and PASS.
func (c *Client) User(ctx context.Context, username, password string) error {
	if _, err := c.cmd(ctx, "USER", username); err != nil {
		return authError(err)
	}
	_, err := c.cmd(ctx, "PASS", password)
	return authError(err)
}

func authError(err error) error {
	if se, ok := errors.AsType[*ServerError](err); ok {
		return &AuthError{Message: se.Message}
	}
	return err
}

// Auth logs in with a SASL mechanism (RFC 5034).
func (c *Client) Auth(ctx context.Context, s sasl.Client) error {
	mech, ir, err := s.Start()
	if err != nil {
		return fmt.Errorf("pop3: AUTH: %w", err)
	}
	line := "AUTH " + mech
	// nil means the mechanism has no initial response; empty is sent as "=".
	pending := ir
	if ir != nil {
		enc := "="
		if len(ir) > 0 {
			enc = base64.StdEncoding.EncodeToString(ir)
		}
		if len(line)+1+len(enc)+2 <= maxAuthLine {
			line += " " + enc
			pending = nil
		}
	}
	if err := checkLine(line); err != nil {
		return err
	}
	return c.do(ctx, func() error {
		if err := c.writeLine(line); err != nil {
			return err
		}
		for range maxAuthRounds {
			reply, err := c.readLine()
			if err != nil {
				return err
			}
			switch {
			case isOK(reply):
				return nil
			case isErr(reply):
				return &AuthError{Message: errText(reply)}
			case reply != "+" && !strings.HasPrefix(reply, "+ "):
				return fmt.Errorf("pop3: AUTH: unexpected reply %q", reply)
			}
			resp := pending
			pending = nil
			if resp == nil {
				chal, err := base64.StdEncoding.DecodeString(strings.TrimSpace(reply[1:]))
				if err != nil {
					return fmt.Errorf("pop3: AUTH: malformed challenge: %w", err)
				}
				resp, err = s.Next(chal)
				if err != nil {
					return c.cancelAuth(err)
				}
			}
			if err := c.writeLine(base64.StdEncoding.EncodeToString(resp)); err != nil {
				return err
			}
		}
		return errors.New("pop3: AUTH: too many challenges")
	})
}

// cancelAuth aborts the exchange with "*" (RFC 5034); the server answers
// -ERR and the session stays usable.
func (c *Client) cancelAuth(cause error) error {
	if err := c.writeLine("*"); err != nil {
		return err
	}
	reply, err := c.readLine()
	if err != nil {
		return err
	}
	if !isErr(reply) {
		return fmt.Errorf("pop3: AUTH: unexpected reply %q to cancel", reply)
	}
	return &AuthError{Message: cause.Error()}
}

// List returns the size in octets of each message, by message number. The
// size is the server's claim: a message may turn out longer.
func (c *Client) List(ctx context.Context) (map[int]int64, error) {
	var sizes map[int]int64
	err := c.do(ctx, func() error {
		if err := c.writeLine("LIST"); err != nil {
			return err
		}
		if _, err := c.reply("LIST"); err != nil {
			return err
		}
		lines, err := c.readMulti()
		if err != nil {
			return err
		}
		sizes = make(map[int]int64, len(lines))
		for _, line := range lines {
			n, size, ok := parseList(line)
			if !ok {
				return fmt.Errorf("pop3: LIST: malformed line %q", line)
			}
			sizes[n] = size
		}
		return nil
	})
	return sizes, err
}

func parseList(line string) (int, int64, bool) {
	f := strings.Fields(line)
	if len(f) < 2 {
		return 0, 0, false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil || n < 1 {
		return 0, 0, false
	}
	size, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || size < 0 {
		return 0, 0, false
	}
	return n, size, true
}

// Uidl lists the messages with their unique-ids. A server without UIDL
// returns a *ServerError.
func (c *Client) Uidl(ctx context.Context) ([]Message, error) {
	var msgs []Message
	err := c.do(ctx, func() error {
		if err := c.writeLine("UIDL"); err != nil {
			return err
		}
		if _, err := c.reply("UIDL"); err != nil {
			return err
		}
		lines, err := c.readMulti()
		if err != nil {
			return err
		}
		msgs = make([]Message, 0, len(lines))
		for _, line := range lines {
			m, ok := parseUidl(line)
			if !ok {
				return fmt.Errorf("pop3: UIDL: malformed line %q", line)
			}
			msgs = append(msgs, m)
		}
		return nil
	})
	return msgs, err
}

func parseUidl(line string) (Message, bool) {
	f := strings.Fields(line)
	if len(f) != 2 {
		return Message{}, false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil || n < 1 || !ValidUID(f[1]) {
		return Message{}, false
	}
	return Message{Number: n, UID: f[1]}, true
}

// ValidUID reports whether s is a unique-id as RFC 1939 defines it: 1 to 70
// characters in the range 0x21 to 0x7E. Uidl only returns valid ones.
func ValidUID(s string) bool {
	if len(s) < 1 || len(s) > 70 {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// Retr writes message n to w, dot-unstuffed and with LF line endings.
func (c *Client) Retr(ctx context.Context, n int, w io.Writer) error {
	return c.do(ctx, func() error {
		if err := c.writeLine("RETR " + strconv.Itoa(n)); err != nil {
			return err
		}
		if _, err := c.reply("RETR"); err != nil {
			return err
		}
		_, err := io.Copy(w, c.text.DotReader())
		return err
	})
}

// Dele marks message n for deletion; the server removes it on Quit.
func (c *Client) Dele(ctx context.Context, n int) error {
	_, err := c.cmd(ctx, "DELE", strconv.Itoa(n))
	return err
}

// Quit ends the session, which makes the server remove the messages marked
// with Dele, and closes the connection.
func (c *Client) Quit(ctx context.Context) error {
	_, err := c.cmd(ctx, "QUIT")
	if cerr := c.Close(); err == nil {
		err = cerr
	}
	return err
}

// cmd sends a one-line command and returns the text after +OK.
func (c *Client) cmd(ctx context.Context, verb string, args ...string) (string, error) {
	line := strings.Join(append([]string{verb}, args...), " ")
	if err := checkLine(line); err != nil {
		return "", err
	}
	var text string
	err := c.do(ctx, func() error {
		if err := c.writeLine(line); err != nil {
			return err
		}
		var err error
		text, err = c.reply(verb)
		return err
	})
	return text, err
}

// do runs one exchange. Cancelling ctx closes the connection so a blocked
// read or write returns; errors other than server replies close it too.
func (c *Client) do(ctx context.Context, exchange func() error) error {
	if c.conn == nil {
		return errors.New("pop3: client not connected")
	}
	if c.err != nil {
		return c.err
	}
	conn := c.conn
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	err := exchange()
	if !stop() {
		err = fmt.Errorf("pop3: %w", context.Cause(ctx))
	}
	if err == nil || isReply(err) {
		return err
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = fmt.Errorf("pop3: no data from server for %v: %w", c.timeout, err)
	}
	c.err = err
	_ = c.conn.Close()
	return err
}

func isReply(err error) bool {
	_, server := errors.AsType[*ServerError](err)
	_, auth := errors.AsType[*AuthError](err)
	return server || auth
}

// checkLine refuses CR and LF, which would let an argument (a password, a
// username) inject a second command.
func checkLine(line string) error {
	if strings.ContainsAny(line, "\r\n") {
		return errors.New("pop3: CR or LF in command")
	}
	return nil
}

func (c *Client) writeLine(line string) error {
	_, err := io.WriteString(c.conn, line+"\r\n")
	return err
}

func (c *Client) readLine() (string, error) {
	b, err := c.br.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return "", fmt.Errorf("pop3: response line longer than %d bytes", maxLine)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), nil
}

// reply reads a status line and returns the text after +OK, or a
// *ServerError for -ERR.
func (c *Client) reply(verb string) (string, error) {
	line, err := c.readLine()
	switch {
	case err != nil:
		return "", err
	case isOK(line):
		return strings.TrimPrefix(strings.TrimPrefix(line, "+OK"), " "), nil
	case isErr(line):
		return "", &ServerError{Command: verb, Message: errText(line)}
	default:
		return "", fmt.Errorf("pop3: %s: unexpected reply %q", verb, line)
	}
}

// readMulti reads the body of a multi-line reply up to the "." line.
func (c *Client) readMulti() ([]string, error) {
	var lines []string
	total := 0
	for {
		line, err := c.readLine()
		if err != nil {
			return nil, err
		}
		if line == "." {
			return lines, nil
		}
		if total += len(line); total > maxMultiBytes {
			return nil, fmt.Errorf("pop3: reply longer than %d bytes", maxMultiBytes)
		}
		lines = append(lines, strings.TrimPrefix(line, "."))
	}
}

func isOK(line string) bool {
	return line == "+OK" || strings.HasPrefix(line, "+OK ")
}

func isErr(line string) bool {
	return line == "-ERR" || strings.HasPrefix(line, "-ERR ")
}

func errText(line string) string {
	if msg := strings.TrimSpace(strings.TrimPrefix(line, "-ERR")); msg != "" {
		return msg
	}
	return "no reason given"
}

// idleConn refreshes the deadline before every read and write, so Timeout
// bounds a stall, not a long download that keeps making progress.
type idleConn struct {
	net.Conn
	timeout time.Duration
}

func (c *idleConn) Read(p []byte) (int, error) {
	if c.timeout > 0 {
		if err := c.SetReadDeadline(time.Now().Add(c.timeout)); err != nil {
			return 0, err
		}
	}
	return c.Conn.Read(p)
}

func (c *idleConn) Write(p []byte) (int, error) {
	if c.timeout > 0 {
		if err := c.SetWriteDeadline(time.Now().Add(c.timeout)); err != nil {
			return 0, err
		}
	}
	return c.Conn.Write(p)
}
