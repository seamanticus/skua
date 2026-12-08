package lib

import (
	"io"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/seamanticus/aerc/models"
	"github.com/seamanticus/aerc/worker/types"
)

const testMessage = "From: Alice <alice@example.com>\r\n" +
	"To: Bob <bob@example.com>\r\n" +
	"Subject: Weekly report\r\n" +
	"Date: Mon, 02 Jan 2026 10:00:00 +0000\r\n" +
	"Content-Type: text/plain\r\n" +
	"\r\n" +
	"The deployment went fine.\r\n"

// testRaw is an in-memory RawMessage that counts reads of the file.
type testRaw struct {
	flags models.Flags
	reads *int
}

func (m testRaw) NewReader() (io.ReadCloser, error) {
	*m.reads++
	return io.NopCloser(strings.NewReader(testMessage)), nil
}
func (m testRaw) ModelFlags() (models.Flags, error) { return m.flags, nil }
func (m testRaw) Labels() ([]string, error)         { return nil, nil }
func (m testRaw) UID() models.UID                   { return "1" }

// evidence: witnesses
func TestSearchMessage(t *testing.T) {
	jan := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name  string
		match types.SearchCriteriaPart
		excl  *types.SearchCriteriaPart
		want  bool
		reads int // file opens: 0 for flags only
	}{
		{"nil criteria part matches all", types.SearchCriteriaPart{}, nil, true, 0},
		{"with flag", types.SearchCriteriaPart{WithFlags: models.SeenFlag}, nil, true, 0},
		{"without flag", types.SearchCriteriaPart{WithoutFlags: models.SeenFlag}, nil, false, 0},
		{"subject term", types.SearchCriteriaPart{Terms: []string{"weekly"}}, nil, true, 1},
		{"subject term smart case", types.SearchCriteriaPart{Terms: []string{"Weekly"}}, nil, true, 1},
		{"subject term case mismatch", types.SearchCriteriaPart{Terms: []string{"WEEKLY"}}, nil, false, 1},
		{"term only in body", types.SearchCriteriaPart{Terms: []string{"deployment"}}, nil, false, 1},
		{"body term", types.SearchCriteriaPart{Terms: []string{"deployment"}, SearchBody: true}, nil, true, 2},
		{"all term in header", types.SearchCriteriaPart{Terms: []string{"bob@"}, SearchAll: true}, nil, true, 1},
		{"from", types.SearchCriteriaPart{From: []string{"alice"}}, nil, true, 1},
		{"from mismatch", types.SearchCriteriaPart{From: []string{"carol"}}, nil, false, 1},
		{"header", types.SearchCriteriaPart{Headers: textproto.MIMEHeader{"To": {"bob"}}}, nil, true, 1},
		{"date inside", types.SearchCriteriaPart{StartDate: jan(1), EndDate: jan(3)}, nil, true, 1},
		{"date before range", types.SearchCriteriaPart{StartDate: jan(3)}, nil, false, 1},
		{"date after range", types.SearchCriteriaPart{EndDate: jan(1)}, nil, false, 1},
		{
			"excluded by flag",
			types.SearchCriteriaPart{Terms: []string{"report"}},
			&types.SearchCriteriaPart{WithFlags: models.SeenFlag}, false, 1,
		},
		{
			"exclusion does not apply",
			types.SearchCriteriaPart{Terms: []string{"report"}},
			&types.SearchCriteriaPart{From: []string{"carol"}}, true, 1,
		},
		{
			"body search with header and date", types.SearchCriteriaPart{
				Terms: []string{"fine"}, SearchBody: true, From: []string{"alice"},
				StartDate: jan(1),
			}, nil, true, 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reads := 0
			msg := testRaw{flags: models.SeenFlag, reads: &reads}
			c := &types.SearchCriteria{Match: &tt.match, Exclude: tt.excl}
			c.PrepareHeader()
			got, err := SearchMessage(msg, c, GetRequiredParts(c))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
			if reads != tt.reads {
				t.Errorf("%d file reads, want %d", reads, tt.reads)
			}
		})
	}
}
