package instance

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skua", "skua.lock")
	first, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("lock file: %v, %v; want mode 0600", fi, err)
	}
	// flock conflicts between two open files of one process too.
	_, err = Lock(path)
	if !errors.Is(err, ErrRunning) {
		t.Fatalf("second Lock: %v, want ErrRunning", err)
	}
	if !strings.Contains(err.Error(), strconv.Itoa(os.Getpid())) {
		t.Errorf("error %q does not name the holder", err)
	}
	_ = first.Close()
	second, err := Lock(path)
	if err != nil {
		t.Fatalf("Lock after release: %v", err)
	}
	_ = second.Close()
}
