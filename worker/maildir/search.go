package maildir

import (
	"context"
	"runtime"
	"sync"

	"github.com/emersion/go-maildir"

	"github.com/seamanticus/aerc/lib/log"
	"github.com/seamanticus/aerc/models"
	"github.com/seamanticus/aerc/worker/lib"
	"github.com/seamanticus/aerc/worker/types"
)

// search returns the messages of dir matching criteria, and the full
// listing of dir it searched (for the header cache).
func (w *Worker) search(
	ctx context.Context, dir maildir.Dir, criteria *types.SearchCriteria,
) (matched, listing []models.UID, err error) {
	criteria.PrepareHeader()
	requiredParts := lib.GetRequiredParts(criteria)
	w.worker.Debugf("Required parts bitmask for search: %b", requiredParts)

	keys, err := w.c.UIDs(dir)
	if err != nil {
		return nil, nil, err
	}

	// Flags come from the file names listed by UIDs: no I/O, so goroutines
	// would only add overhead.
	workers := 1
	if requiredParts&^lib.FLAGS != 0 {
		// file reads: keep the disk queue busy
		workers = runtime.NumCPU() * 2
	}
	var matchedUids []models.UID
	var mu sync.Mutex
	var wg sync.WaitGroup
	todo := make(chan models.UID)
	for range workers {
		wg.Go(func() {
			defer log.PanicHandler()
			for key := range todo {
				success, err := w.searchKey(dir, key, criteria, requiredParts)
				if err != nil {
					// don't return early so that we can still get some results
					w.worker.Errorf("Failed to search message %v: %v", key, err)
				} else if success {
					mu.Lock()
					matchedUids = append(matchedUids, key)
					mu.Unlock()
				}
			}
		})
	}
	cancelled := false
feed:
	for _, key := range keys {
		// Checked first: select picks at random among ready cases.
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		select {
		case <-ctx.Done():
			cancelled = true
			break feed
		case todo <- key:
		}
	}
	close(todo)
	wg.Wait()
	if cancelled {
		return nil, nil, context.Canceled
	}
	return matchedUids, keys, nil
}

// Execute the search criteria for the given key, returns true if search succeeded
func (w *Worker) searchKey(
	dir maildir.Dir, key models.UID, criteria *types.SearchCriteria,
	parts lib.MsgParts,
) (bool, error) {
	message, err := w.c.Message(dir, key)
	if err != nil {
		return false, err
	}
	return lib.SearchMessage(message, criteria, parts)
}
