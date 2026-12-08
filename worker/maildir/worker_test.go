package maildir

import (
	"strings"
	"testing"
	"time"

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
