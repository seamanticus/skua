package app

import (
	"slices"
	"testing"
)

// A key press (Expire) keeps sticky messages; Remove takes one off.
func TestStatusLineSticky(t *testing.T) {
	plain := &StatusMessage{message: "plain"}
	code := &StatusMessage{message: "enter code ABCD", sticky: true}
	later := &StatusMessage{message: "later"}
	status := &StatusLine{stack: []*StatusMessage{plain, code, later}}

	status.Expire()
	if !slices.Equal(status.stack, []*StatusMessage{code}) {
		t.Fatalf("after Expire: %v, want only the sticky message", status.stack)
	}
	status.Remove(code)
	if len(status.stack) != 0 {
		t.Fatalf("after Remove: %v, want empty", status.stack)
	}
	// Removing twice (expiry after an explicit Remove) is harmless.
	status.Remove(code)
}
