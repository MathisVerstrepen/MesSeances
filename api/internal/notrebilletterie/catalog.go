package notrebilletterie

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"

	"messeances/api/internal/schedule"
)

var (
	// ErrShape reports a response that does not match the ticketing catalog.
	ErrShape = errors.New("invalid Notre-Billetterie response structure")
	// errClosed reports a calendar that is not on sale: unknown, not open yet
	// or paused between two seasons.
	errClosed = errors.New("closed Notre-Billetterie calendar")
)

// closedCalendar is the whole answer for an unknown or disabled calendar.
const closedCalendar = "why..."

// The catalog also holds prices and seat plans; only the fields below are
// decoded.

type show struct {
	ID       json.Number `json:"id"`
	Title    string      `json:"title"`
	Infos    string      `json:"infos"`
	Sessions []session   `json:"seances"`
}

type session struct {
	ID    json.Number `json:"id"`
	Start int64       `json:"timestamp"`
	Hall  struct {
		Code string `json:"code"`
	} `json:"hall"`
	Shown bool `json:"aff"`
	// Availability is "V" (available), "O" (few seats left) or "R" (not sold
	// online). Reason then numbers the public explanation, 0 being none.
	Availability string `json:"availability"`
	Reason       int    `json:"unavailable_message_code"`
}

const notSoldOnline = "R"

// public reports whether the session is open to everyone. Sessions withdrawn
// from sale without any explanation are private: Le Méliès leaves them out of
// its own programme (school groups).
func (s session) public() bool {
	return s.Shown && (s.Availability != notSoldOnline || s.Reason != 0)
}

func parseCatalog(body []byte) ([]show, error) {
	if string(bytes.TrimSpace(body)) == closedCalendar {
		return nil, errClosed
	}
	var catalog struct {
		Error bool   `json:"error"`
		Shows []show `json:"shows"`
	}
	if err := json.Unmarshal(body, &catalog); err != nil {
		return nil, fmt.Errorf("%w: catalog", ErrShape)
	}
	if catalog.Error {
		return nil, errClosed
	}
	if catalog.Shows == nil {
		return nil, fmt.Errorf("%w: catalog", ErrShape)
	}
	seen := map[string]bool{}
	for _, s := range catalog.Shows {
		if !validID(s.ID) || clean(s.Title) == "" {
			return nil, fmt.Errorf("%w: show", ErrShape)
		}
		for _, x := range s.Sessions {
			if !validID(x.ID) || seen[x.ID.String()] || x.Start <= 0 || x.Availability == "" {
				return nil, fmt.Errorf("%w: session", ErrShape)
			}
			seen[x.ID.String()] = true
		}
	}
	return catalog.Shows, nil
}

func validID(id json.Number) bool {
	n, err := strconv.ParseInt(id.String(), 10, 64)
	return err == nil && n > 0 && strconv.FormatInt(n, 10) == id.String()
}

// clean unescapes a text and repairs the Windows-1252 characters the ticketing
// software leaves in the C1 range.
func clean(value string) string {
	value = strings.Map(func(r rune) rune {
		if r >= 0x80 && r <= 0x9f {
			r = charmap.Windows1252.DecodeByte(byte(r))
		}
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, stdhtml.UnescapeString(value))
	return strings.Join(strings.Fields(value), " ")
}

// overview is the synopsis of a show, without the notices in bold around it.
func overview(infos string) string {
	var text strings.Builder
	bold := 0
	for tokens := html.NewTokenizer(strings.NewReader(infos)); ; {
		switch tokens.Next() {
		case html.ErrorToken:
			if result := clean(text.String()); len(result) <= maxOverview {
				return result
			}
			return ""
		case html.TextToken:
			if bold == 0 {
				text.Write(tokens.Text())
			}
		case html.StartTagToken:
			if name, _ := tokens.TagName(); isBold(string(name)) {
				bold++
			}
			text.WriteByte(' ')
		case html.EndTagToken:
			if name, _ := tokens.TagName(); isBold(string(name)) && bold > 0 {
				bold--
			}
			text.WriteByte(' ')
		case html.SelfClosingTagToken:
			text.WriteByte(' ')
		}
	}
}

const maxOverview = 10000

func isBold(tag string) bool { return tag == "b" || tag == "strong" }

// seasonPlaceholder stands for the season in the code of a calendar renewed
// every year: CINE{season} is CINE2627 from July 2026 to June 2027.
const seasonPlaceholder = "{season}"

// calendars lists the calendars to read on a day. From July to September the
// calendar of the previous season may still be the one on sale.
func calendars(code string, day time.Time) []string {
	if !strings.Contains(code, seasonPlaceholder) {
		return []string{code}
	}
	year := day.Year()
	if day.Month() < time.July {
		year--
	}
	season := func(first int) string {
		return strings.ReplaceAll(code, seasonPlaceholder, fmt.Sprintf("%02d%02d", first%100, (first+1)%100))
	}
	codes := []string{season(year)}
	if day.Month() >= time.July && day.Month() <= time.September {
		codes = append(codes, season(year-1))
	}
	return codes
}

func validCalendar(code string) bool {
	return schedule.ValidNotreBilletterieCalendar(strings.ReplaceAll(code, seasonPlaceholder, "0000"))
}
