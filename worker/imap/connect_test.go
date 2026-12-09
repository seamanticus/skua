package imap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/seamanticus/skua/lib/auth"
	"github.com/seamanticus/skua/worker/types"
	"golang.org/x/oauth2"
)

func TestAuthError(t *testing.T) {
	retrieve := func(code int) error {
		return fmt.Errorf("oauth2: %w", &oauth2.RetrieveError{
			Response: &http.Response{StatusCode: code},
		})
	}
	vectors := []struct {
		name string
		err  error
		auth bool
	}{
		// the server or provider gave a verdict on the credentials
		{"imap NO", errors.New("AUTHENTICATE failed."), true},
		{"login required", fmt.Errorf("no OAuth2 token: %w", auth.ErrLoginRequired), true},
		{"token endpoint 400", retrieve(400), true},
		{"decrypt command", errors.New("oauth2-decrypt-cmd: exit status 2"), true},
		// no verdict: retrying cannot count as a failed login
		{"dial timeout", &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}, false},
		{"refresh timeout", &url.Error{Op: "Post", URL: "https://t", Err: context.DeadlineExceeded}, false},
		{"eof", fmt.Errorf("read: %w", io.EOF), false},
		{"connection closed", errors.New(errMsgConnClosed), false},
		{"token endpoint 503", retrieve(503), false},
	}
	for _, v := range vectors {
		t.Run(v.name, func(t *testing.T) {
			err := authError(v.err)
			if got := errors.Is(err, types.ErrAuth); got != v.auth {
				t.Errorf("errors.Is(authError(%v), ErrAuth) = %t, want %t",
					v.err, got, v.auth)
			}
			if !errors.Is(err, v.err) {
				t.Errorf("authError(%v) lost the original error", v.err)
			}
		})
	}
}

// A failed Connect reports one ConnError carrying the real cause, in
// response to the Connect, and no generic observer error.
func TestConnectFailureReportedOnce(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen on loopback: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // nothing listens: the dial is refused

	messages := make(chan types.WorkerMessage, 8)
	b, err := NewIMAPWorker(types.NewWorker("imap", messages))
	if err != nil {
		t.Fatal(err)
	}
	w := b.(*IMAPWorker)
	w.config.url = &url.URL{Scheme: "imap+insecure", Host: addr}
	w.config.connection_timeout = 5 * time.Second
	connect := &types.Connect{}
	if err := w.handleMessage(connect); !errors.Is(err, types.ErrNoop) {
		t.Fatalf("handleMessage = %v, want ErrNoop", err)
	}
	close(messages)
	var got []types.WorkerMessage
	for m := range messages {
		got = append(got, m)
	}
	if len(got) != 1 {
		t.Fatalf("%d messages, want 1: %v", len(got), got)
	}
	ce, ok := got[0].(*types.ConnError)
	if !ok || ce.InResponseTo() != connect {
		t.Fatalf("got %#v, want a ConnError answering the Connect", got[0])
	}
	if !strings.Contains(ce.Error.Error(), "refused") {
		t.Errorf("error %q does not carry the cause", ce.Error)
	}
}
