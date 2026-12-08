package maildir

import (
	"fmt"
	"io"
	"net/textproto"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/emersion/go-maildir"
	"github.com/emersion/go-message/mail"

	"github.com/seamanticus/aerc/lib/log"
	"github.com/seamanticus/aerc/lib/parse"
	"github.com/seamanticus/aerc/lib/rfc822"
	"github.com/seamanticus/aerc/models"
	"github.com/seamanticus/aerc/worker/lib"
)

var _ lib.CachedHeaderer = (*Message)(nil)

// A Message is an individual email inside of a maildir.Dir.
//
// Message objects are cached by the Container and shared between goroutines.
// The lazily loaded fields are accessed atomically and the objects they point
// to must never be modified once stored.
type Message struct {
	dir maildir.Dir
	uid models.UID
	key string
	// hc is nil when the header cache is off; folder is the key of dir in
	// it, its path relative to the maildir root.
	hc     *headerCache
	folder string
	msg    atomic.Pointer[maildir.Message]
	hdr    atomic.Pointer[models.MessageInfo]
	// rec is the cached record, once looked up: later reads take no lock.
	rec atomic.Pointer[hcRecord]
}

// loadMsg lazy-loads and caches the underlying maildir.Message.
func (m *Message) loadMsg() (*maildir.Message, error) {
	if msg := m.msg.Load(); msg != nil {
		return msg, nil
	}
	msg, err := m.dir.MessageByKey(m.key)
	if err != nil {
		return nil, fmt.Errorf("failed to find message with key %q: %w", m.key, err)
	}
	m.msg.Store(msg)
	return msg, nil
}

// NewReader reads a message into memory and returns an io.Reader for it.
func (m *Message) NewReader() (io.ReadCloser, error) {
	msg, err := m.loadMsg()
	if err != nil {
		return nil, err
	}
	return msg.Open()
}

// Flags fetches the set of flags currently applied to the message.
func (m *Message) Flags() ([]maildir.Flag, error) {
	msg, err := m.loadMsg()
	if err != nil {
		return nil, err
	}
	// Return a copy, the caller may modify it.
	return slices.Clone(msg.Flags()), nil
}

// ModelFlags fetches the set of models.flags currently applied to the message.
func (m *Message) ModelFlags() (models.Flags, error) {
	msg, err := m.loadMsg()
	if err != nil {
		return 0, err
	}
	return lib.FromMaildirFlags(msg.Flags()), nil
}

// SetFlags replaces the message's flags with a new set.
func (m *Message) SetFlags(flags []maildir.Flag) error {
	msg, err := m.loadMsg()
	if err != nil {
		return err
	}
	// maildir.Message.SetFlags() updates the object in place. Work on a
	// copy since other goroutines may be reading the cached one.
	newMsg := *msg
	err = newMsg.SetFlags(flags)
	m.msg.Store(nil)
	return err
}

// SetOneFlag enables or disables a single message flag on the message.
func (m *Message) SetOneFlag(flag maildir.Flag, enable bool) error {
	flags, err := m.Flags()
	if err != nil {
		return fmt.Errorf("could not read previous flags: %w", err)
	}
	if enable {
		flags = append(flags, flag)
		return m.SetFlags(flags)
	}
	var newFlags []maildir.Flag
	for _, oldFlag := range flags {
		if oldFlag != flag {
			newFlags = append(newFlags, oldFlag)
		}
	}
	return m.SetFlags(newFlags)
}

// MarkForwarded either adds or removes the maildir.FlagForwarded flag
// from the message.
func (m *Message) MarkForwarded(forwarded bool) error {
	return m.SetOneFlag(maildir.FlagPassed, forwarded)
}

// MarkReplied either adds or removes the maildir.FlagReplied flag from the
// message.
func (m *Message) MarkReplied(answered bool) error {
	return m.SetOneFlag(maildir.FlagReplied, answered)
}

// Remove deletes the email immediately.
func (m *Message) Remove() error {
	msg, err := m.loadMsg()
	if err != nil {
		return err
	}
	err = msg.Remove()
	m.msg.Store(nil)
	return err
}

// MessageInfo populates a models.MessageInfo struct for the message.
func (m *Message) MessageInfo(dir string) (*models.MessageInfo, error) {
	info, err := rfc822.MessageInfo(m)
	if err != nil {
		return nil, err
	}
	info.Size, err = m.Size()
	info.Directory = dir
	if err != nil {
		// don't care if size retrieval fails
		log.Debugf("message size: %v", err)
	}
	info.InternalDate = m.InternalDate()
	return info, nil
}

func (m *Message) Size() (uint32, error) {
	msg, err := m.loadMsg()
	if err != nil {
		return 0, err
	}
	size, err := lib.FileSize(msg.Filename())
	if err != nil {
		return 0, fmt.Errorf("failed to get filesize: %w", err)
	}
	return size, nil
}

func (m *Message) InternalDate() time.Time {
	msg, err := m.loadMsg()
	if err != nil {
		return time.Time{}
	}
	info, err := os.Stat(msg.Filename())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// MessageHeaders populates a models.MessageInfo struct for the message with
// minimal information, used for sorting and threading.
func (m *Message) MessageHeaders() (*models.MessageInfo, error) {
	hdr := m.hdr.Load()
	if hdr == nil {
		rec, err := m.record()
		if err != nil {
			return nil, err
		}
		hdr = rec.info(m.uid)
		m.hdr.Store(hdr)
	}
	// Unlike headers, flags change over time. Never return cached ones.
	flags, err := m.ModelFlags()
	if err != nil {
		return nil, err
	}
	info := *hdr
	info.Flags = flags
	return &info, nil
}

// NewBodyPartReader creates a new io.Reader for the requested body part(s) of
// the message.
func (m *Message) NewBodyPartReader(requestedParts []int) (io.Reader, error) {
	msgWrapper, err := m.loadMsg()
	if err != nil {
		return nil, err
	}
	f, err := msgWrapper.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	msg, err := rfc822.ReadMessage(f)
	if err != nil {
		return nil, fmt.Errorf("could not read message: %w", err)
	}
	return rfc822.FetchEntityPartReader(msg, requestedParts)
}

func (m *Message) UID() models.UID {
	return m.uid
}

func (m *Message) Labels() ([]string, error) {
	return nil, nil
}

// record returns the cached headers of the message, parsing the file on a
// cache miss (or a mismatch with cache-verify) and caching the result.
func (m *Message) record() (hcRecord, error) {
	if r := m.rec.Load(); r != nil {
		return *r, nil
	}
	if m.hc != nil {
		if rec, ok := m.hc.get(m.folder, m.key); ok {
			if !m.hc.verify {
				m.rec.Store(&rec)
				return rec, nil
			}
			if size, mtime, err := m.stat(); err == nil && size == rec.Size && mtime == rec.MTime {
				m.rec.Store(&rec)
				return rec, nil
			}
		}
	}
	rec, err := m.parseRecord()
	if err != nil {
		return hcRecord{}, err
	}
	if m.hc != nil {
		m.hc.put(m.folder, m.key, rec)
	}
	m.rec.Store(&rec)
	return rec, nil
}

// parseRecord reads the header block only, not the body.
func (m *Message) parseRecord() (hcRecord, error) {
	h, err := rfc822.ReadHeader(m)
	if err != nil {
		return hcRecord{}, err
	}
	rec := newHCRecord(rfc822.ParseEnvelope(h))
	rec.Refs = parse.MsgIDList(h, "references")
	for _, k := range hcSearchHeaders {
		*rec.raw(k) = h.Get(k)
	}
	// don't care if stat fails: size and date stay zero, as before
	if rec.Size, rec.MTime, err = m.stat(); err != nil {
		log.Debugf("message stat: %v", err)
	}
	return rec, nil
}

func (m *Message) stat() (uint32, int64, error) {
	msg, err := m.loadMsg()
	if err != nil {
		return 0, 0, err
	}
	fi, err := os.Stat(msg.Filename())
	if err != nil {
		return 0, 0, err
	}
	return uint32(fi.Size()), fi.ModTime().UnixNano(), nil
}

// CachedHeader implements lib.CachedHeaderer: a header holding the cached
// raw values, when every name is one the cache keeps.
func (m *Message) CachedHeader(names []string) (*mail.Header, bool) {
	if m.hc == nil {
		return nil, false
	}
	for _, n := range names {
		if !slices.Contains(hcSearchHeaders, textproto.CanonicalMIMEHeaderKey(n)) {
			return nil, false
		}
	}
	rec, err := m.record()
	if err != nil {
		return nil, false
	}
	// An absent header and an empty one both read as "", as in the file.
	// Only the requested names: this runs once per message per search.
	var h mail.Header
	for _, n := range names {
		k := textproto.CanonicalMIMEHeaderKey(n)
		if v := *rec.raw(k); v != "" {
			h.Set(k, v)
		}
	}
	return &h, true
}
