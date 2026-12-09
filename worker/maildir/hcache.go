package maildir

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/syndtr/goleveldb/leveldb"

	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib/log"
	"github.com/seamanticus/skua/lib/xdg"
	"github.com/seamanticus/skua/models"
)

// Bump when hcRecord or the value layout changes: old values are then
// ignored and rebuilt.
const hcacheVersion = 1

// hcRecord is what the header cache keeps per message: enough to sort,
// thread, and answer header, date and subject searches without opening the
// file. Flags are never cached, they live in the file name. Plain fields
// only: gob decodes them several times faster than time.Time, pointers and
// maps, and decoding is most of the cost of loading a folder.
type hcRecord struct {
	// Envelope date: instant and UTC offset; zone names are not kept.
	DateUnixNano                       int64
	DateOffset                         int32
	Subject                            string
	MessageID                          string
	InReplyTo                          string
	From, ReplyTo, Sender, To, Cc, Bcc []hcAddress
	Refs                               []string
	// From the file: the size, and its mtime as the internal date.
	Size  uint32
	MTime int64
	// Raw values of hcSearchHeaders, for header searches.
	RawFrom, RawTo, RawCc, RawSubject, RawDate string
}

type hcAddress struct{ Name, Address string }

func toHCAddresses(as []*mail.Address) []hcAddress {
	if len(as) == 0 {
		return nil
	}
	out := make([]hcAddress, len(as))
	for i, a := range as {
		out[i] = hcAddress{a.Name, a.Address}
	}
	return out
}

func fromHCAddresses(as []hcAddress) []*mail.Address {
	if len(as) == 0 {
		return nil
	}
	out := make([]*mail.Address, len(as))
	for i, a := range as {
		out[i] = &mail.Address{Name: a.Name, Address: a.Address}
	}
	return out
}

// newHCRecord stores env; envelope returns it back. The date keeps its
// instant and offset, as gob would for a time.Time.
func newHCRecord(env *models.Envelope) hcRecord {
	r := hcRecord{
		Subject: env.Subject, MessageID: env.MessageId, InReplyTo: env.InReplyTo,
		From: toHCAddresses(env.From), ReplyTo: toHCAddresses(env.ReplyTo),
		Sender: toHCAddresses(env.Sender), To: toHCAddresses(env.To),
		Cc: toHCAddresses(env.Cc), Bcc: toHCAddresses(env.Bcc),
	}
	if !env.Date.IsZero() {
		_, off := env.Date.Zone()
		r.DateUnixNano, r.DateOffset = env.Date.UnixNano(), int32(off)
	}
	return r
}

func (r *hcRecord) envelope() *models.Envelope {
	env := &models.Envelope{
		Subject: r.Subject, MessageId: r.MessageID, InReplyTo: r.InReplyTo,
		From: fromHCAddresses(r.From), ReplyTo: fromHCAddresses(r.ReplyTo),
		Sender: fromHCAddresses(r.Sender), To: fromHCAddresses(r.To),
		Cc: fromHCAddresses(r.Cc), Bcc: fromHCAddresses(r.Bcc),
	}
	if r.DateUnixNano != 0 || r.DateOffset != 0 {
		env.Date = time.Unix(0, r.DateUnixNano).In(time.FixedZone("", int(r.DateOffset)))
	}
	return env
}

// raw returns the raw value of a header in hcSearchHeaders.
func (r *hcRecord) raw(name string) *string {
	switch name {
	case "From":
		return &r.RawFrom
	case "To":
		return &r.RawTo
	case "Cc":
		return &r.RawCc
	case "Subject":
		return &r.RawSubject
	case "Date":
		return &r.RawDate
	}
	panic("invariant: header not in hcSearchHeaders: " + name)
}

// info is the MessageInfo of MessageHeaders, without flags.
func (r hcRecord) info(uid models.UID) *models.MessageInfo {
	return &models.MessageInfo{
		Envelope:     r.envelope(),
		InternalDate: time.Unix(0, r.MTime),
		Refs:         r.Refs,
		Size:         r.Size,
		Uid:          uid,
	}
}

// hcSearchHeaders are the headers a cached record can answer searches on:
// -f, -t, -c, -H on these names, -d and subject terms.
var hcSearchHeaders = []string{"From", "To", "Cc", "Subject", "Date"}

// hcValue is the gob stream stored under each folder key: this header, then
// Count entries.
type hcValue struct {
	Version int
	Count   int
}

type hcEntry struct {
	Key    string
	Record hcRecord
	// Deleted marks a removal, in delta values only.
	Deleted bool
}

// A folder is rewritten in full once its delta holds more than this share
// of its entries; below, a save writes only the delta.
const hcDeltaRatio = 8

// headerCache keeps one value per maildir folder in a goleveldb database of
// the account. It holds one folder in memory at a time: the one a sort,
// thread or search pass is working on. Entries are not validated against
// the files by default: maildir messages never change once delivered
// (Dovecot and notmuch rely on it too), and a stat per message costs more
// than reading the cache.
type headerCache struct {
	db *leveldb.DB
	// verify compares size and mtime with the file (cache-verify).
	verify bool

	mu      sync.Mutex
	folder  string
	entries map[string]hcRecord
	// changed holds the keys put or deleted since the folder's base value
	// was last written in full, nil when none: saved as a delta value.
	changed map[string]struct{}
	// dirty is set when changed has entries not saved yet.
	dirty bool
	// closed is set by close: a check-mail or search still running on
	// exit then finds a cache that does nothing, not a closed database.
	closed bool
}

// get returns the record of key in folder, loading folder first if it is
// not the one in memory.
func (hc *headerCache) get(folder, key string) (hcRecord, bool) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return hcRecord{}, false
	}
	hc.useLocked(folder)
	r, ok := hc.entries[key]
	return r, ok
}

// fill gives each message of folder found in the cache its headers, under
// one lock: sort and thread passes then read them without contention. Not
// used with verify, which must stat each file first.
func (hc *headerCache) fill(folder string, msgs []*Message) {
	if hc.verify {
		return
	}
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return
	}
	hc.useLocked(folder)
	for _, m := range msgs {
		r, ok := hc.entries[m.key]
		if !ok {
			continue
		}
		if m.rec.Load() == nil {
			m.rec.Store(&r)
		}
		if m.hdr.Load() == nil {
			m.hdr.Store(r.info(m.uid))
		}
	}
}

func (hc *headerCache) put(folder, key string, r hcRecord) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return
	}
	hc.useLocked(folder)
	hc.entries[key] = r
	hc.touch(key)
}

// useLocked makes folder the one in memory, saving the previous one if it
// changed.
func (hc *headerCache) useLocked(folder string) {
	if hc.entries != nil && hc.folder == folder {
		return
	}
	if hc.dirty {
		hc.saveLocked(nil)
	}
	hc.folder = folder
	hc.dirty = false
	hc.changed = nil
	entries, err := hc.load(folder)
	if err != nil {
		// A cache is never a source of truth: start this folder afresh,
		// with a full write at the next save.
		log.Warnf("header cache: %s: %v; rebuilding", folder, err)
		entries = make(map[string]hcRecord)
		hc.changed = map[string]struct{}{"": {}}
		hc.dirty = true
	}
	hc.entries = entries
}

// load reads the base value of folder, then applies its delta value.
// Changes since the base are kept in hc.changed, so the next delta
// includes them.
func (hc *headerCache) load(folder string) (map[string]hcRecord, error) {
	entries := make(map[string]hcRecord)
	v, err := hc.db.Get([]byte(folder), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	if err := decodeValue(v, func(e hcEntry) { entries[e.Key] = e.Record }); err != nil {
		return nil, err
	}
	v, err = hc.db.Get(deltaKey(folder), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	err = decodeValue(v, func(e hcEntry) {
		if e.Deleted {
			delete(entries, e.Key)
		} else {
			entries[e.Key] = e.Record
		}
		if hc.changed == nil {
			hc.changed = make(map[string]struct{})
		}
		hc.changed[e.Key] = struct{}{}
	})
	return entries, err
}

// deltaKey is where the changes of folder since its base value live. NUL
// cannot occur in a folder path, so no folder has this key.
func deltaKey(folder string) []byte {
	return []byte(folder + "\x00delta")
}

// decodeValue decodes a base or delta value, calling fn for each entry.
func decodeValue(v []byte, fn func(hcEntry)) error {
	dec := gob.NewDecoder(bytes.NewReader(v))
	var head hcValue
	if err := dec.Decode(&head); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	if head.Version != hcacheVersion {
		return fmt.Errorf("version %d, want %d", head.Version, hcacheVersion)
	}
	for range head.Count {
		var e hcEntry
		if err := dec.Decode(&e); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		fn(e)
	}
	return nil
}

// touch records that key changed since the last full write.
func (hc *headerCache) touch(key string) {
	if hc.changed == nil {
		hc.changed = make(map[string]struct{})
	}
	hc.changed[key] = struct{}{}
	hc.dirty = true
}

// save writes the folder in memory if it is folder, keeping only the keys
// in live (all of them when live is nil). Called after each sort, thread
// and search pass, which knows the current listing of the folder.
func (hc *headerCache) save(folder string, live map[string]struct{}) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return
	}
	if hc.entries == nil || hc.folder != folder {
		return
	}
	hc.saveLocked(live)
}

func (hc *headerCache) saveLocked(live map[string]struct{}) {
	if live != nil {
		for k := range hc.entries {
			if _, ok := live[k]; !ok {
				delete(hc.entries, k)
				hc.touch(k)
			}
		}
	}
	if !hc.dirty {
		return
	}
	// "" in changed: the base itself is missing or damaged.
	_, rebuild := hc.changed[""]
	full := rebuild || len(hc.changed)*hcDeltaRatio > len(hc.entries)
	batch := new(leveldb.Batch)
	if full {
		// Sorted: the same folder always encodes to the same bytes.
		keys := slices.Sorted(maps.Keys(hc.entries))
		v, err := hc.encode(keys, false)
		if err != nil {
			log.Warnf("header cache: saving %s: %v", hc.folder, err)
			return
		}
		batch.Put([]byte(hc.folder), v)
		batch.Delete(deltaKey(hc.folder))
	} else {
		v, err := hc.encode(slices.Sorted(maps.Keys(hc.changed)), true)
		if err != nil {
			log.Warnf("header cache: saving %s: %v", hc.folder, err)
			return
		}
		batch.Put(deltaKey(hc.folder), v)
	}
	// One batch: a crash leaves the old or the new pair, never a mix.
	if err := hc.db.Write(batch, nil); err != nil {
		log.Warnf("header cache: saving %s: %v", hc.folder, err)
		return
	}
	if full {
		hc.changed = nil
	}
	hc.dirty = false
}

// encode writes keys as a value; with delta, keys absent from the entries
// are written as deletions.
func (hc *headerCache) encode(keys []string, delta bool) ([]byte, error) {
	var b bytes.Buffer
	enc := gob.NewEncoder(&b)
	if err := enc.Encode(hcValue{Version: hcacheVersion, Count: len(keys)}); err != nil {
		return nil, err
	}
	for _, k := range keys {
		r, ok := hc.entries[k]
		if !ok && !delta {
			continue
		}
		if err := enc.Encode(hcEntry{Key: k, Record: r, Deleted: !ok}); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), nil
}

// forget deletes the value of folder.
func (hc *headerCache) forget(folder string) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return
	}
	if hc.folder == folder {
		hc.entries, hc.changed, hc.dirty = nil, nil, false
	}
	batch := new(leveldb.Batch)
	batch.Delete([]byte(folder))
	batch.Delete(deltaKey(folder))
	if err := hc.db.Write(batch, nil); err != nil {
		log.Warnf("header cache: forgetting %s: %v", folder, err)
	}
}

// prune deletes the values of the folders not in keep.
func (hc *headerCache) prune(keep map[string]struct{}) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return
	}
	it := hc.db.NewIterator(nil, nil)
	var stale []string
	for it.Next() {
		folder, _ := strings.CutSuffix(string(it.Key()), "\x00delta")
		if _, ok := keep[folder]; !ok {
			stale = append(stale, string(it.Key()))
		}
	}
	it.Release()
	for _, key := range stale {
		folder, _ := strings.CutSuffix(key, "\x00delta")
		if hc.folder == folder {
			hc.entries, hc.changed, hc.dirty = nil, nil, false
		}
		if err := hc.db.Delete([]byte(key), nil); err != nil {
			log.Warnf("header cache: pruning %s: %v", folder, err)
		}
	}
}

// close saves the folder in memory and closes the database.
func (hc *headerCache) close() error {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return nil
	}
	if hc.dirty {
		hc.saveLocked(nil)
	}
	hc.entries, hc.closed = nil, true
	return hc.db.Close()
}

// configureHeaderCache opens the account's header cache unless
// cache-headers is false. A cache that cannot be opened is reported and
// left off: aerc works without it.
func (w *Worker) configureHeaderCache(conf *config.AccountConfig) error {
	enabled, verify := true, false
	for key, dst := range map[string]*bool{"cache-headers": &enabled, "cache-verify": &verify} {
		if s, ok := conf.Params[key]; ok {
			v, err := strconv.ParseBool(s)
			if err != nil {
				return fmt.Errorf("%s: %q: expected true or false", key, s)
			}
			*dst = v
		}
	}
	if !enabled {
		return nil
	}
	p, err := xdg.PrivateCachePath("maildir", accountFileName(conf.Name))
	if err != nil {
		w.worker.Errorf("header cache: %v", err)
		return nil
	}
	db, err := leveldb.OpenFile(p, nil)
	if err != nil {
		w.worker.Errorf("header cache: opening %s: %v", p, err)
		return nil
	}
	w.c.hcache = &headerCache{db: db, verify: verify}
	// Walks the whole maildir: off the worker loop.
	go func() {
		defer log.PanicHandler()
		w.c.PruneHeaderCache()
	}()
	w.worker.Debugf("header cache: %s", p)
	return nil
}

// Close implements io.Closer for app.CloseBackends: the folder in memory is
// saved and the database closed.
func (w *Worker) Close() error {
	if w.c == nil || w.c.hcache == nil {
		return nil
	}
	return w.c.hcache.close()
}
