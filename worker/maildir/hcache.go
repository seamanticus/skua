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
	"sync"
	"time"

	"github.com/syndtr/goleveldb/leveldb"

	"github.com/seamanticus/aerc/config"
	"github.com/seamanticus/aerc/lib/log"
	"github.com/seamanticus/aerc/lib/xdg"
	"github.com/seamanticus/aerc/models"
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
}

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
	// dirty is set when entries changed since load or the last save.
	dirty bool
}

// get returns the record of key in folder, loading folder first if it is
// not the one in memory.
func (hc *headerCache) get(folder, key string) (hcRecord, bool) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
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
	hc.useLocked(folder)
	hc.entries[key] = r
	hc.dirty = true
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
	entries, err := hc.load(folder)
	if err != nil {
		// A cache is never a source of truth: start this folder afresh.
		log.Warnf("header cache: %s: %v; rebuilding", folder, err)
		entries = make(map[string]hcRecord)
		hc.dirty = true
	}
	hc.entries = entries
}

func (hc *headerCache) load(folder string) (map[string]hcRecord, error) {
	v, err := hc.db.Get([]byte(folder), nil)
	if errors.Is(err, leveldb.ErrNotFound) {
		return make(map[string]hcRecord), nil
	}
	if err != nil {
		return nil, err
	}
	dec := gob.NewDecoder(bytes.NewReader(v))
	var head hcValue
	if err := dec.Decode(&head); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if head.Version != hcacheVersion {
		return nil, fmt.Errorf("version %d, want %d", head.Version, hcacheVersion)
	}
	entries := make(map[string]hcRecord, head.Count)
	for range head.Count {
		var e hcEntry
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		entries[e.Key] = e.Record
	}
	return entries, nil
}

// save writes the folder in memory if it is folder, keeping only the keys
// in live (all of them when live is nil). Called after each sort, thread
// and search pass, which knows the current listing of the folder.
func (hc *headerCache) save(folder string, live map[string]struct{}) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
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
				hc.dirty = true
			}
		}
	}
	if !hc.dirty {
		return
	}
	var b bytes.Buffer
	enc := gob.NewEncoder(&b)
	err := enc.Encode(hcValue{Version: hcacheVersion, Count: len(hc.entries)})
	// Sorted: the same folder always encodes to the same bytes.
	for _, k := range slices.Sorted(maps.Keys(hc.entries)) {
		if err != nil {
			break
		}
		err = enc.Encode(hcEntry{Key: k, Record: hc.entries[k]})
	}
	if err == nil {
		err = hc.db.Put([]byte(hc.folder), b.Bytes(), nil)
	}
	if err != nil {
		log.Warnf("header cache: saving %s: %v", hc.folder, err)
		return
	}
	hc.dirty = false
}

// forget deletes the value of folder.
func (hc *headerCache) forget(folder string) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.folder == folder {
		hc.entries, hc.dirty = nil, false
	}
	if err := hc.db.Delete([]byte(folder), nil); err != nil {
		log.Warnf("header cache: forgetting %s: %v", folder, err)
	}
}

// prune deletes the values of the folders not in keep.
func (hc *headerCache) prune(keep map[string]struct{}) {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	it := hc.db.NewIterator(nil, nil)
	var stale []string
	for it.Next() {
		if _, ok := keep[string(it.Key())]; !ok {
			stale = append(stale, string(it.Key()))
		}
	}
	it.Release()
	for _, folder := range stale {
		if hc.folder == folder {
			hc.entries, hc.dirty = nil, false
		}
		if err := hc.db.Delete([]byte(folder), nil); err != nil {
			log.Warnf("header cache: pruning %s: %v", folder, err)
		}
	}
}

// close saves the folder in memory and closes the database.
func (hc *headerCache) close() error {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.dirty {
		hc.saveLocked(nil)
	}
	hc.entries = nil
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
