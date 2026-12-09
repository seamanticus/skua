package maildir

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/emersion/go-maildir"

	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/models"
	"github.com/seamanticus/skua/worker/lib"
)

// A Container is a directory which contains other directories which adhere to
// the Maildir spec
type Container struct {
	sync.RWMutex
	Store      *lib.MaildirStore
	recentUIDS map[models.UID]struct{} // used to set the recent flag
	msgCache   map[models.UID]*Message
	root       string
	// hcache is nil when cache-headers is off. Set by Configure only.
	hcache *headerCache
}

// NewContainer creates a new container at the specified directory
func NewContainer(dir string, maildirpp bool) (*Container, error) {
	store, err := lib.NewMaildirStore(dir, maildirpp)
	if err != nil {
		return nil, err
	}
	return &Container{
		Store:      store,
		recentUIDS: make(map[models.UID]struct{}),
		msgCache:   make(map[models.UID]*Message),
		root:       dir,
	}, nil
}

func (c *Container) newMessage(d maildir.Dir, uid models.UID) *Message {
	m := &Message{dir: d, uid: uid, key: string(uid), hc: c.hcache}
	if c.hcache != nil {
		m.folder = c.folderKey(d)
	}
	return m
}

// folderKey names d in the header cache: its path relative to the maildir
// root, "." for the maildir++ INBOX.
func (c *Container) folderKey(d maildir.Dir) string {
	rel, err := filepath.Rel(c.root, string(d))
	if err != nil {
		return string(d)
	}
	return rel
}

// FillHeaders gives the messages uids of d their cached headers, loading
// the folder from the cache once. Only passes that need every header call
// it: a plain folder listing never loads the cache. The uids are passed in,
// not taken from msgCache, which holds whichever folder was listed last
// (check-mail lists every folder concurrently).
func (c *Container) FillHeaders(d maildir.Dir, uids []models.UID) {
	if c.hcache == nil {
		return
	}
	msgs := make([]*Message, 0, len(uids))
	for _, uid := range uids {
		if m, err := c.Message(d, uid); err == nil {
			msgs = append(msgs, m)
		}
	}
	c.hcache.fill(c.folderKey(d), msgs)
}

// SaveHeaderCache writes the cached headers of d, keeping only the
// messages in listing, the full listing of d made by the pass.
func (c *Container) SaveHeaderCache(d maildir.Dir, listing []models.UID) {
	if c.hcache == nil {
		return
	}
	live := make(map[string]struct{}, len(listing))
	for _, uid := range listing {
		live[string(uid)] = struct{}{}
	}
	c.hcache.save(c.folderKey(d), live)
}

// ForgetHeaderCache drops the cached headers of a removed folder.
func (c *Container) ForgetHeaderCache(d maildir.Dir) {
	if c.hcache != nil {
		c.hcache.forget(c.folderKey(d))
	}
}

// PruneHeaderCache drops the cached headers of folders that no longer exist,
// e.g. renamed or removed by another program.
func (c *Container) PruneHeaderCache() {
	if c.hcache == nil {
		return
	}
	dirs, err := c.Store.FolderMap()
	if err != nil {
		return
	}
	keep := make(map[string]struct{}, len(dirs)+1)
	for _, d := range dirs {
		keep[c.folderKey(d)] = struct{}{}
	}
	// FolderMap leaves out the maildir++ INBOX, the root.
	keep[c.folderKey(c.Store.Dir("INBOX"))] = struct{}{}
	c.hcache.prune(keep)
}

// SyncNewMail adds emails from new to cur, tracking them
func (c *Container) SyncNewMail(dir maildir.Dir) error {
	unseen, err := dir.Unseen()
	if err != nil {
		return err
	}
	c.Lock()
	for _, msg := range unseen {
		c.recentUIDS[models.UID(msg.Key())] = struct{}{}
	}
	c.Unlock()
	return nil
}

// OpenDirectory opens an existing maildir in the container by name, moves new
// messages into cur, and registers the new keys in the UIDStore.
func (c *Container) OpenDirectory(name string) (maildir.Dir, error) {
	dir := c.Store.Dir(name)
	if err := c.SyncNewMail(dir); err != nil {
		return dir, err
	}
	return dir, nil
}

// IsRecent returns if a uid has the Recent flag set
func (c *Container) IsRecent(uid models.UID) bool {
	c.RLock()
	_, ok := c.recentUIDS[uid]
	c.RUnlock()
	return ok
}

// ClearRecentFlag removes the Recent flag from the message with the given uid
func (c *Container) ClearRecentFlag(uid models.UID) {
	c.Lock()
	delete(c.recentUIDS, uid)
	c.Unlock()
}

// UIDs fetches the unique message identifiers for the maildir
func (c *Container) UIDs(d maildir.Dir) ([]models.UID, error) {
	// messages, err := d.Keys()
	messages, err := d.Messages()
	if err != nil && len(messages) == 0 {
		return nil, fmt.Errorf("could not get keys for %s: %w", d, err)
	}
	if err != nil {
		log.Errorf("could not get all keys for %s: %s", d, err.Error())
	}

	// Reconstruct the cache rather than modifying it, so any stale entries
	// are purged.
	newCache := make(map[models.UID]*Message)
	var uids []models.UID
	c.Lock()
	defer c.Unlock()
	for _, msg := range messages {
		key := msg.Key()
		uid := models.UID(key)
		if m, ok := c.msgCache[uid]; ok && m.dir == d {
			// If cached message is already present, update msg so
			// any path (flag) changes by external programs are
			// picked up.
			m.msg.Store(msg)
			newCache[uid] = m
		} else {
			m := c.newMessage(d, uid)
			m.msg.Store(msg)
			newCache[uid] = m
		}
		uids = append(uids, uid)
	}
	c.msgCache = newCache

	slices.Sort(uids)
	return uids, err
}

// Message returns a Message struct for the given UID and maildir
func (c *Container) Message(d maildir.Dir, uid models.UID) (*Message, error) {
	c.Lock()
	defer c.Unlock()
	return c.messageLocked(d, uid)
}

// messageLocked is the implementation of Message. The caller must hold the
// container write lock.
func (c *Container) messageLocked(d maildir.Dir, uid models.UID) (*Message, error) {
	if m, ok := c.msgCache[uid]; ok && m.dir == d {
		return m, nil
	}
	m := c.newMessage(d, uid)
	c.msgCache[uid] = m
	return m, nil
}

// DeleteAll deletes a set of messages by UID and returns the subset of UIDs
// which were successfully deleted, stopping upon the first error.
func (c *Container) DeleteAll(d maildir.Dir, uids []models.UID) ([]models.UID, error) {
	c.Lock()
	defer c.Unlock()
	var success []models.UID
	for _, uid := range uids {
		msg, err := c.messageLocked(d, uid)
		if err != nil {
			return success, err
		}
		if err := msg.Remove(); err != nil {
			return success, err
		}
		success = append(success, uid)
		delete(c.msgCache, uid)
	}
	return success, nil
}

func (c *Container) CopyAll(
	dest maildir.Dir, src maildir.Dir, uids []models.UID,
) error {
	for _, uid := range uids {
		if err := c.copyMessage(dest, src, uid); err != nil {
			return fmt.Errorf("could not copy message %s: %w", uid, err)
		}
	}
	return nil
}

func (c *Container) copyMessage(
	dest maildir.Dir, src maildir.Dir, uid models.UID,
) error {
	msg, err := src.MessageByKey(string(uid))
	if err != nil {
		return fmt.Errorf("failed to retrieve message %q: %w", uid, err)
	}
	_, err = msg.CopyTo(dest)
	return err
}

func (c *Container) MoveAll(dest maildir.Dir, src maildir.Dir, uids []models.UID) ([]models.UID, error) {
	var success []models.UID
	for _, uid := range uids {
		if err := c.moveMessage(dest, src, uid); err != nil {
			return success, fmt.Errorf("could not move message %s: %w", uid, err)
		}
		success = append(success, uid)
	}
	return success, nil
}

func (c *Container) moveMessage(dest maildir.Dir, src maildir.Dir, uid models.UID) error {
	msg, err := src.MessageByKey(string(uid))
	if err != nil {
		return fmt.Errorf("failed to retrieve message %q: %w", uid, err)
	}
	path := msg.Filename()
	// Remove encoded UID information from the key to prevent sync issues
	name := lib.StripUIDFromMessageFilename(filepath.Base(path))
	destPath := filepath.Join(string(dest), "cur", name)
	return os.Rename(path, destPath)
}
