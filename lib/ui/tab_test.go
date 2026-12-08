package ui

import (
	"sync"
	"testing"
)

type nopDrawable struct{}

func (nopDrawable) Draw(*Context) {}
func (nopDrawable) Invalidate()   {}

// Tabs.Add is called from goroutines (e.g. a failed send reopening its
// composer) while the main loop reads the tabs. Run with -race.
func TestTabsAddConcurrent(t *testing.T) {
	tabs := NewTabs(nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			// Background tabs: selecting one would queue a redraw.
			tabs.Add(nopDrawable{}, "tab", true)
			_ = tabs.Names()
		})
	}
	wg.Wait()
	if n := len(tabs.Names()); n != 8 {
		t.Fatalf("%d tabs, want 8", n)
	}
}
