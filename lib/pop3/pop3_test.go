package pop3

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/emersion/go-sasl"
)

// step is one exchange of the scripted server: it reads the line recv from
// the client (skipped when empty), writes send, then upgrades to TLS if
// startTLS is set.
type step struct {
	recv     string
	send     string
	startTLS bool
}

const greeting = "+OK ready\r\n"

// serve plays steps on conn and closes it at the end.
func serve(conn net.Conn, cfg *tls.Config, steps []step) error {
	defer func() { _ = conn.Close() }()
	br := bufio.NewReader(conn)
	for _, s := range steps {
		if s.recv != "" {
			line, err := br.ReadString('\n')
			if err != nil {
				return fmt.Errorf("server: waiting for %q: %w", s.recv, err)
			}
			if got := strings.TrimSuffix(line, "\r\n"); got != s.recv {
				return fmt.Errorf("server: got %q, want %q", got, s.recv)
			}
		}
		// A zero-length write on net.Pipe blocks until the peer reads.
		if s.send != "" {
			if _, err := conn.Write([]byte(s.send)); err != nil {
				return fmt.Errorf("server: write: %w", err)
			}
		}
		if s.startTLS {
			tc := tls.Server(conn, cfg)
			if err := tc.Handshake(); err != nil {
				return fmt.Errorf("server: TLS handshake: %w", err)
			}
			conn = tc
			br = bufio.NewReader(conn)
		}
	}
	return nil
}

// dialScript connects a client to a scripted server. With strict set, the
// test fails unless the server played the whole script; scripts the client
// is expected to abandon are not strict.
func dialScript(t *testing.T, opts Options, cfg *tls.Config, steps []step, strict bool) (*Client, error) {
	t.Helper()
	srv, cli := net.Pipe()
	var wg sync.WaitGroup
	var srvErr error
	wg.Go(func() { srvErr = serve(srv, cfg, steps) })
	t.Cleanup(func() {
		_ = cli.Close()
		wg.Wait()
		if strict && srvErr != nil {
			t.Error(srvErr)
		}
	})
	return NewClient(t.Context(), cli, opts)
}

type failingNext struct{}

func (failingNext) Start() (string, []byte, error) { return "X-TEST", nil, nil }

func (failingNext) Next([]byte) ([]byte, error) { return nil, errors.New("bad challenge") }

func TestExchanges(t *testing.T) {
	longPass := strings.Repeat("p", 300)
	tests := []struct {
		name  string
		steps []step
		run   func(context.Context, *Client) error
		// check validates the error of run.
		check func(error) bool
		// lenient: the client hangs up before the script ends.
		lenient bool
	}{
		{
			name:  "user pass",
			steps: []step{{"USER alice", "+OK\r\n", false}, {"PASS secret", "+OK logged in\r\n", false}},
			run:   func(ctx context.Context, c *Client) error { return c.User(ctx, "alice", "secret") },
			check: isNil,
		},
		{
			name:  "user pass rejected",
			steps: []step{{"USER alice", "+OK\r\n", false}, {"PASS bad", "-ERR [AUTH] invalid\r\n", false}},
			run:   func(ctx context.Context, c *Client) error { return c.User(ctx, "alice", "bad") },
			check: isAuthError,
		},
		{
			name:  "injection refused before sending",
			steps: []step{{"NOOP", "+OK\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				if err := c.User(ctx, "alice\r\nDELE 1", "x"); err == nil {
					return errors.New("CR LF accepted")
				}
				_, err := c.cmd(ctx, "NOOP")
				return err
			},
			check: isNil,
		},
		{
			name:  "auth plain initial response",
			steps: []step{{"AUTH PLAIN AGFsaWNlAHNlY3JldA==", "+OK\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				return c.Auth(ctx, sasl.NewPlainClient("", "alice", "secret"))
			},
			check: isNil,
		},
		{
			name: "auth plain long initial response after continuation",
			steps: []step{
				{"AUTH PLAIN", "+ \r\n", false},
				{plainB64("alice", longPass), "+OK\r\n", false},
			},
			run: func(ctx context.Context, c *Client) error {
				return c.Auth(ctx, sasl.NewPlainClient("", "alice", longPass))
			},
			check: isNil,
		},
		{
			name:  "auth rejected",
			steps: []step{{"AUTH PLAIN AGFsaWNlAHNlY3JldA==", "-ERR nope\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				return c.Auth(ctx, sasl.NewPlainClient("", "alice", "secret"))
			},
			check: isAuthError,
		},
		{
			name: "auth cancelled with star",
			steps: []step{
				{"AUTH X-TEST", "+ Zm9v\r\n", false},
				{"*", "-ERR cancelled\r\n", false},
				{"NOOP", "+OK\r\n", false},
			},
			run: func(ctx context.Context, c *Client) error {
				if err := c.Auth(ctx, failingNext{}); !isAuthError(err) {
					return errors.New("want AuthError, got " + errString(err))
				}
				_, err := c.cmd(ctx, "NOOP")
				return err
			},
			check: isNil,
		},
		{
			name:  "capa",
			steps: []step{{"CAPA", "+OK\r\nUIDL\r\nSASL PLAIN XOAUTH2\r\nSTLS\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				caps, err := c.Capa(ctx)
				if err != nil {
					return err
				}
				if !caps.Has("uidl") || !caps.SASL("plain") || caps.SASL("login") || caps.Has("TOP") {
					return errors.New("wrong capabilities: " + strings.Join(caps, "|"))
				}
				return nil
			},
			check: isNil,
		},
		{
			name:  "capa unsupported",
			steps: []step{{"CAPA", "-ERR\r\n", false}, {"NOOP", "+OK\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				caps, err := c.Capa(ctx)
				if err != nil || caps != nil {
					return errors.New("want no capabilities and no error")
				}
				_, err = c.cmd(ctx, "NOOP")
				return err
			},
			check: isNil,
		},
		{
			name:  "uidl",
			steps: []step{{"UIDL", "+OK\r\n1 abc\r\n2 ..x\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				msgs, err := c.Uidl(ctx)
				// Dot-stuffing applies at line start only; a UID's dots are kept.
				want := []Message{{1, "abc"}, {2, "..x"}}
				if err == nil && !slices.Equal(msgs, want) {
					return errors.New("wrong UIDL list")
				}
				return err
			},
			check: isNil,
		},
		{
			name:  "list",
			steps: []step{{"LIST", "+OK 2 messages\r\n1 120\r\n2 3400 extra\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				sizes, err := c.List(ctx)
				if err == nil && !maps.Equal(sizes, map[int]int64{1: 120, 2: 3400}) {
					return errors.New("wrong LIST sizes")
				}
				return err
			},
			check: isNil,
		},
		{
			name:  "list malformed",
			steps: []step{{"LIST", "+OK\r\n1 -5\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				_, err := c.List(ctx)
				return err
			},
			check: func(err error) bool { return err != nil && !isReply(err) },
		},
		{
			name: "multi-line reply too long",
			// 4000-byte lines, enough to pass maxMultiBytes.
			steps: []step{{"UIDL", "+OK\r\n" + strings.Repeat(
				"1 "+strings.Repeat("x", 3998)+"\r\n", maxMultiBytes/4000+1), false}},
			run: func(ctx context.Context, c *Client) error {
				_, err := c.Uidl(ctx)
				return err
			},
			check:   func(err error) bool { return err != nil && strings.Contains(err.Error(), "longer") },
			lenient: true,
		},
		{
			name:  "uidl unsupported",
			steps: []step{{"UIDL", "-ERR unknown command\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				_, err := c.Uidl(ctx)
				return err
			},
			check: isServerError,
		},
		{
			name:  "uidl malformed closes the session",
			steps: []step{{"UIDL", "+OK\r\n1 has space\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				if _, err := c.Uidl(ctx); err == nil {
					return errors.New("malformed line accepted")
				}
				return c.Dele(ctx, 1)
			},
			check: func(err error) bool { return err != nil && !isReply(err) },
		},
		{
			name: "retr unstuffs dots",
			steps: []step{{"RETR 1", "+OK 30 octets\r\n" +
				"Subject: x\r\n\r\n..leading dot\r\n.\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				var b strings.Builder
				if err := c.Retr(ctx, 1, &b); err != nil {
					return err
				}
				if b.String() != "Subject: x\n\n.leading dot\n" {
					return errors.New("wrong body " + b.String())
				}
				return nil
			},
			check: isNil,
		},
		{
			name:  "dele and quit",
			steps: []step{{"DELE 2", "+OK\r\n", false}, {"QUIT", "+OK bye\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				if err := c.Dele(ctx, 2); err != nil {
					return err
				}
				return c.Quit(ctx)
			},
			check: isNil,
		},
		{
			name:  "line too long",
			steps: []step{{"NOOP", "+OK " + strings.Repeat("a", maxLine) + "\r\n", false}},
			run: func(ctx context.Context, c *Client) error {
				_, err := c.cmd(ctx, "NOOP")
				return err
			},
			check:   func(err error) bool { return err != nil && strings.Contains(err.Error(), "longer") },
			lenient: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps := append([]step{{"", greeting, false}}, tt.steps...)
			c, err := dialScript(t, Options{Security: SecurityNone}, nil, steps, !tt.lenient)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			if err := tt.run(t.Context(), c); !tt.check(err) {
				t.Errorf("unexpected result: %v", err)
			}
		})
	}
}

func plainB64(user, pass string) string {
	_, ir, _ := sasl.NewPlainClient("", user, pass).Start()
	return base64.StdEncoding.EncodeToString(ir)
}

func isNil(err error) bool { return err == nil }

func isAuthError(err error) bool {
	_, ok := errors.AsType[*AuthError](err)
	return ok
}

func isServerError(err error) bool {
	_, ok := errors.AsType[*ServerError](err)
	return ok
}

func errString(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

func TestGreetingRejected(t *testing.T) {
	_, err := dialScript(t, Options{Security: SecurityNone}, nil,
		[]step{{"", "-ERR busy\r\n", false}}, true)
	if !isServerError(err) {
		t.Fatalf("err = %v, want *ServerError", err)
	}
}

func TestCancelUnblocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv, cli := net.Pipe()
		defer func() { _ = srv.Close() }()
		var wg sync.WaitGroup
		defer wg.Wait()
		wg.Go(func() {
			// Greet, then read the command and never answer.
			_, _ = srv.Write([]byte(greeting))
			_, _ = bufio.NewReader(srv).ReadString('\n')
		})
		c, err := NewClient(t.Context(), cli, Options{Security: SecurityNone})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		var deleErr error
		wg.Go(func() { deleErr = c.Dele(ctx, 1) })
		synctest.Wait()
		cancel()
		wg.Wait()
		if err := deleErr; !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if err := c.Dele(t.Context(), 1); err == nil {
			t.Fatal("client usable after cancel")
		}
	})
}

func TestIdleTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv, cli := net.Pipe()
		defer func() { _ = srv.Close() }()
		var wg sync.WaitGroup
		defer wg.Wait()
		wg.Go(func() {
			// Start a message, then stall forever.
			_, _ = srv.Write([]byte(greeting))
			_, _ = bufio.NewReader(srv).ReadString('\n')
			_, _ = srv.Write([]byte("+OK\r\nSubject: x\r\n"))
		})
		c, err := NewClient(t.Context(), cli,
			Options{Security: SecurityNone, Timeout: 30 * time.Second})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		var b strings.Builder
		err = c.Retr(t.Context(), 1, &b)
		if err == nil || !strings.Contains(err.Error(), "no data from server") {
			t.Fatalf("err = %v, want idle timeout", err)
		}
	})
}

// testTLS returns a server config with a fresh self-signed certificate for
// pop.example and a client config that trusts it.
func testTLS(t *testing.T) (server, client *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{"pop.example"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	server = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	client = &tls.Config{ServerName: "pop.example", RootCAs: pool}
	return server, client
}

func TestTLS(t *testing.T) {
	srvCfg, cliCfg := testTLS(t)
	tests := []struct {
		name     string
		security Security
		client   *tls.Config
		steps    []step
		ok       bool
	}{
		{
			name:     "implicit",
			security: SecurityTLS,
			client:   cliCfg,
			steps:    []step{{"", "", true}, {"", greeting, false}, {"NOOP", "+OK\r\n", false}},
			ok:       true,
		},
		{
			name:     "stls",
			security: SecuritySTARTTLS,
			client:   cliCfg,
			steps: []step{
				{"", greeting, false},
				{"STLS", "+OK begin TLS\r\n", true},
				{"NOOP", "+OK\r\n", false},
			},
			ok: true,
		},
		{
			name:     "stls refused",
			security: SecuritySTARTTLS,
			client:   cliCfg,
			steps:    []step{{"", greeting, false}, {"STLS", "-ERR no\r\n", false}},
		},
		{
			name:     "stls with injected data",
			security: SecuritySTARTTLS,
			client:   cliCfg,
			steps:    []step{{"", greeting, false}, {"STLS", "+OK\r\n+OK injected\r\n", false}},
		},
		{
			name:     "wrong server name",
			security: SecurityTLS,
			client:   &tls.Config{ServerName: "other.example", RootCAs: cliCfg.RootCAs},
			steps:    []step{{"", "", true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := dialScript(t, Options{Security: tt.security, TLSConfig: tt.client},
				srvCfg, tt.steps, tt.ok)
			if !tt.ok {
				if err == nil {
					t.Fatal("connection accepted")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			if _, err := c.cmd(t.Context(), "NOOP"); err != nil {
				t.Fatalf("NOOP over TLS: %v", err)
			}
		})
	}
}

func TestParseUidl(t *testing.T) {
	tests := []struct {
		line string
		want Message
		ok   bool
	}{
		{"1 a", Message{1, "a"}, true},
		{"10 " + strings.Repeat("x", 70), Message{10, strings.Repeat("x", 70)}, true},
		{"", Message{}, false},
		{"1", Message{}, false},
		{"0 a", Message{}, false},
		{"-1 a", Message{}, false},
		{"x a", Message{}, false},
		{"1 a b", Message{}, false},
		{"1 " + strings.Repeat("x", 71), Message{}, false},
		{"1 caf\u00e9", Message{}, false},
		{"99999999999999999999 a", Message{}, false},
	}
	for _, tt := range tests {
		got, ok := parseUidl(tt.line)
		if got != tt.want || ok != tt.ok {
			t.Errorf("parseUidl(%q) = %v, %v; want %v, %v", tt.line, got, ok, tt.want, tt.ok)
		}
	}
}

// evidence: witnesses
func TestAuthErrorTemporary(t *testing.T) {
	tests := []struct {
		msg  string
		want bool
	}{
		{"[IN-USE] maildrop locked", true},
		{"[login-delay] wait", true},
		{"[SYS/TEMP] try later", true},
		{"[AUTH] invalid password", false},
		{"[SYS/PERM] account disabled", false},
		{"invalid password [IN-USE]", false},
		{"[IN-USE", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := (&AuthError{Message: tt.msg}).Temporary(); got != tt.want {
			t.Errorf("Temporary(%q) = %v, want %v", tt.msg, got, tt.want)
		}
	}
}
