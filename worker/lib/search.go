package lib

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode"

	"git.sr.ht/~rjarry/go-opt/v2"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"
	"github.com/seamanticus/aerc/lib"
	"github.com/seamanticus/aerc/lib/log"
	"github.com/seamanticus/aerc/lib/rfc822"
	"github.com/seamanticus/aerc/models"
	"github.com/seamanticus/aerc/worker/types"
)

func Search(messages []rfc822.RawMessage, criteria *types.SearchCriteria) ([]models.UID, error) {
	criteria.PrepareHeader()
	requiredParts := GetRequiredParts(criteria)

	var matchedUids []models.UID
	for _, m := range messages {
		success, err := SearchMessage(m, criteria, requiredParts)
		if err != nil {
			return nil, err
		} else if success {
			matchedUids = append(matchedUids, m.UID())
		}
	}

	return matchedUids, nil
}

// SearchMessage executes the search criteria for the given RawMessage,
// returns true if search succeeded. parts must be GetRequiredParts(criteria).
func SearchMessage(
	message rfc822.RawMessage, criteria *types.SearchCriteria, parts MsgParts,
) (bool, error) {
	if criteria == nil {
		return true, nil
	}
	d, err := loadSearchData(message, parts, headerNames(criteria, parts))
	if err != nil {
		return false, err
	}
	if criteria.Exclude != nil && d.matches(criteria.Exclude, parts) {
		return false, nil
	}
	return d.matches(criteria.Match, parts), nil
}

// CachedHeaderer is a message that can answer header searches from a cache:
// CachedHeader returns a header holding at least names, or false when one
// of them is not cached.
type CachedHeaderer interface {
	CachedHeader(names []string) (*mail.Header, bool)
}

// headerNames lists the headers a search looks at.
func headerNames(criteria *types.SearchCriteria, parts MsgParts) []string {
	var names []string
	for _, p := range []*types.SearchCriteriaPart{criteria.Match, criteria.Exclude} {
		if p != nil {
			for k := range p.Headers {
				names = append(names, k)
			}
		}
	}
	if parts&SUBJECT > 0 {
		names = append(names, "Subject")
	}
	if parts&DATE > 0 {
		names = append(names, "Date")
	}
	return names
}

// searchData is what the criteria of one search look at in a message.
type searchData struct {
	flags  models.Flags
	header *mail.Header
	// text is what the terms are searched in: the first text part with
	// BODY, the whole message with ALL, the subject otherwise.
	text string
}

// loadSearchData reads only what parts needs: nothing for flags, which come
// from the message (the file name for maildir), the header block for
// headers, dates and subject terms, the whole message for BODY and ALL.
func loadSearchData(raw rfc822.RawMessage, parts MsgParts, names []string) (*searchData, error) {
	var d searchData
	var err error
	if parts&FLAGS > 0 {
		if d.flags, err = raw.ModelFlags(); err != nil {
			return nil, err
		}
	}
	switch {
	case parts&BODY > 0:
		info, err := rfc822.MessageInfo(raw)
		if err != nil {
			return nil, err
		}
		d.header = info.RFC822Headers
		path := lib.FindFirstNonMultipart(info.BodyStructure, nil)
		reader, err := raw.NewReader()
		if err != nil {
			return nil, err
		}
		defer func() { _ = reader.Close() }()
		msg, err := rfc822.ReadMessage(reader)
		if err != nil {
			return nil, err
		}
		part, err := rfc822.FetchEntityPartReader(msg, path)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		d.text = string(b)
	case parts&ALL > 0:
		reader, err := raw.NewReader()
		if err != nil {
			return nil, err
		}
		defer func() { _ = reader.Close() }()
		b, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		d.text = string(b)
		if parts&(HEADER|DATE) > 0 {
			h, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(b)))
			if err != nil {
				return nil, fmt.Errorf("could not read header: %w", err)
			}
			d.header = &mail.Header{Header: message.Header{Header: h}}
		}
	case parts&(HEADER|DATE|SUBJECT) > 0:
		if ch, ok := raw.(CachedHeaderer); ok {
			d.header, _ = ch.CachedHeader(names)
		}
		if d.header == nil {
			if d.header, err = rfc822.ReadHeader(raw); err != nil {
				return nil, err
			}
		}
		if parts&SUBJECT > 0 {
			d.text = rfc822.Subject(d.header)
		}
	}
	return &d, nil
}

// matches reports whether the loaded message satisfies criteria; all of its
// conditions must hold.
func (d *searchData) matches(criteria *types.SearchCriteriaPart, parts MsgParts) bool {
	if criteria == nil {
		return true
	}
	for k, v := range criteria.Headers {
		headerValue := d.header.Get(k)
		for _, text := range v {
			if !containsSmartCase(headerValue, text) {
				return false
			}
		}
	}
	args := opt.LexArgs(strings.Join(criteria.Terms, " "))
	for _, searchTerm := range args.Args() {
		if !containsSmartCase(d.text, searchTerm) {
			return false
		}
	}
	if criteria.WithFlags != 0 && !d.flags.Has(criteria.WithFlags) {
		return false
	}
	if criteria.WithoutFlags != 0 && d.flags.Has(criteria.WithoutFlags) {
		return false
	}
	if parts&DATE > 0 && (!criteria.StartDate.IsZero() || !criteria.EndDate.IsZero()) {
		date, err := d.header.Date()
		if err != nil {
			log.Errorf("Failed to get date from header: %v", err)
			return true
		}
		if !criteria.StartDate.IsZero() && date.Before(criteria.StartDate) {
			return false
		}
		if !criteria.EndDate.IsZero() && date.After(criteria.EndDate) {
			return false
		}
	}
	return true
}

// containsSmartCase is a smarter version of strings.Contains for searching.
// Is case-insensitive unless substr contains an upper case character
func containsSmartCase(s string, substr string) bool {
	if hasUpper(substr) {
		return strings.Contains(s, substr)
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

func hasUpper(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// The parts of a message, kind of
type MsgParts int

const NONE MsgParts = 0
const (
	FLAGS MsgParts = 1 << iota
	HEADER
	DATE
	BODY
	ALL
	// SUBJECT: terms searched in the subject (neither BODY nor ALL)
	SUBJECT
)

// Returns a bitmask of the parts of the message required to be loaded for the
// given criteria
func GetRequiredParts(criteria *types.SearchCriteria) MsgParts {
	if criteria == nil {
		return NONE
	}
	return getRequiredParts(criteria.Match) | getRequiredParts(criteria.Exclude)
}

func getRequiredParts(criteria *types.SearchCriteriaPart) MsgParts {
	required := NONE
	if criteria == nil {
		return required
	}
	if len(criteria.Headers) > 0 {
		required |= HEADER
	}
	if !criteria.StartDate.IsZero() || !criteria.EndDate.IsZero() {
		required |= DATE
	}
	if criteria.SearchBody {
		required |= BODY
	}
	if criteria.SearchAll {
		required |= ALL
	}
	if criteria.WithFlags != 0 {
		required |= FLAGS
	}
	if criteria.WithoutFlags != 0 {
		required |= FLAGS
	}
	if len(opt.LexArgs(strings.Join(criteria.Terms, " ")).Args()) > 0 &&
		!criteria.SearchBody && !criteria.SearchAll {
		required |= SUBJECT
	}

	return required
}
