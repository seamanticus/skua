package imap

import (
	"cmp"
	"slices"

	sortthread "github.com/emersion/go-imap-sortthread"

	"github.com/seamanticus/skua/worker/types"
)

func (imapw *IMAPWorker) handleOpenDirectory(msg *types.OpenDirectory) error {
	imapw.worker.Debugf("Opening %s", msg.Directory)

	sel, err := imapw.client.Select(msg.Directory, false)
	if err != nil {
		return err
	}
	select {
	case <-msg.Context().Done():
		return msg.Context().Err()
	default:
		imapw.selected = sel
	}
	return nil
}

func (imapw *IMAPWorker) handleFetchDirectoryContents(
	msg *types.FetchDirectoryContents,
) error {
	if msg.Context().Err() != nil {
		return msg.Context().Err()
	}
	if err := imapw.ensureSelected(msg.Directory); err != nil {
		return err
	}
	imapw.worker.Tracef("Fetching UID list")

	// Try Gmail X-GM-EXT-1 filtering first if available
	if imapw.caps.Has("X-GM-EXT-1") && imapw.handleGmailFilter(msg) {
		return nil
	}

	searchCriteria := translateSearch(msg.Filter)
	sortCriteria := translateSortCriterions(msg.SortCriteria)
	hasSortCriteria := len(sortCriteria) > 0

	var err error
	var uids []uint32

	// If the server supports the SORT extension, do the sorting server side
	switch {
	case imapw.caps.Sort && hasSortCriteria:
		uids, err = imapw.client.sort.UidSort(sortCriteria, searchCriteria)
		if err != nil {
			return err
		}
		// copy in reverse as msgList displays backwards
		for i, j := 0, len(uids)-1; i < j; i, j = i+1, j-1 {
			uids[i], uids[j] = uids[j], uids[i]
		}
	default:
		if hasSortCriteria {
			imapw.worker.Warnf("SORT is not supported but requested: list messages by UID")
		}
		uids, err = imapw.client.UidSearch(searchCriteria)
		if err != nil {
			return err
		}
	}
	if msg.Context().Err() != nil {
		return msg.Context().Err()
	}
	imapw.worker.Tracef("Found %d UIDs", len(uids))
	if msg.Filter == nil {
		// Only initialize if we are not filtering
		imapw.seqMap.Initialize(uids)
	}

	imapw.worker.PostMessage(&types.DirectoryContents{
		Message:   types.RespondTo(msg),
		Directory: msg.Directory,
		Filter:    msg.Filter,
		Uids:      imapw.Uint32ToUidList(uids),
	}, nil)
	return nil
}

// imapSortField returns the IMAP SORT key (RFC 5256) for f; false when SORT
// has none, so the criterion is dropped.
func imapSortField(f types.SortField) (sortthread.SortField, bool) {
	switch f {
	case types.SortArrival:
		return sortthread.SortArrival, true
	case types.SortCc:
		return sortthread.SortCc, true
	case types.SortDate:
		return sortthread.SortDate, true
	case types.SortFrom:
		return sortthread.SortFrom, true
	case types.SortSize:
		return sortthread.SortSize, true
	case types.SortSubject:
		return sortthread.SortSubject, true
	case types.SortTo:
		return sortthread.SortTo, true
	case types.SortRead, types.SortFlagged:
		return "", false
	}
	return "", false
}

func translateSortCriterions(
	cs []*types.SortCriterion,
) []sortthread.SortCriterion {
	result := make([]sortthread.SortCriterion, 0, len(cs))
	for _, c := range cs {
		if f, ok := imapSortField(c.Field); ok {
			result = append(result, sortthread.SortCriterion{Field: f, Reverse: c.Reverse})
		}
	}
	return result
}

func (imapw *IMAPWorker) handleDirectoryThreaded(
	msg *types.FetchDirectoryThreaded,
) error {
	if msg.Context().Err() != nil {
		return msg.Context().Err()
	}
	if err := imapw.ensureSelected(msg.Directory); err != nil {
		return err
	}
	imapw.worker.Tracef("Fetching threaded UID list")

	searchCriteria := translateSearch(msg.Filter)
	threads, err := imapw.client.thread.UidThread(imapw.threadAlgorithm,
		searchCriteria)
	if err != nil {
		return err
	}
	skuaThreads, count := imapw.convertThreads(threads, nil)
	slices.SortFunc(skuaThreads, func(a, b *types.Thread) int {
		return cmp.Compare(a.MaxUid(), b.MaxUid())
	})
	imapw.worker.Tracef("Found %d threaded messages", count)
	if msg.Filter == nil {
		// Only initialize if we are not filtering
		var uids []uint32
		for _, skuaThread := range slices.Backward(skuaThreads) {
			skuaThread.Walk(func(t *types.Thread, level int, currentErr error) error { //nolint:errcheck // error indicates skipped threads
				uids = append(uids, imapw.UidToUint32(t.Uid))
				return nil
			})
		}
		imapw.seqMap.Initialize(uids)
	}
	if msg.Context().Err() != nil {
		return msg.Context().Err()
	}
	imapw.worker.PostMessage(&types.DirectoryThreaded{
		Message:   types.RespondTo(msg),
		Directory: msg.Directory,
		Filter:    msg.Filter,
		Threads:   skuaThreads,
	}, nil)
	return nil
}

func (imapw *IMAPWorker) convertThreads(threads []*sortthread.Thread, parent *types.Thread) ([]*types.Thread, int) {
	if threads == nil {
		return nil, 0
	}
	conv := make([]*types.Thread, len(threads))
	count := 0

	for i := range threads {
		t := threads[i]
		conv[i] = &types.Thread{
			Uid: imapw.Uint32ToUid(t.Id),
		}

		// Set the first child node
		children, childCount := imapw.convertThreads(t.Children, conv[i])
		if len(children) > 0 {
			conv[i].FirstChild = children[0]
		}

		// Set the parent node
		if parent != nil {
			conv[i].Parent = parent

			// elements of threads are siblings
			if i > 0 {
				conv[i].PrevSibling = conv[i-1]
				conv[i-1].NextSibling = conv[i]
			}
		}

		count += childCount + 1
	}
	return conv, count
}
