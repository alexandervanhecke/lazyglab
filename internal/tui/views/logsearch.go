package views

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/alexandervanhecke/lazyglab/internal/tui/components"
)

// Keys that step through the matches of a log search, as in less and vim.
const (
	keySearchNext = "n"
	keySearchPrev = "N"
)

// logSearch is the "/" search in an open job log. Unlike a list's search it narrows
// nothing: it finds, and n / N step through the lines that match.
type logSearch struct {
	filter components.Filter

	matches []int // the log lines (unwrapped) that contain the query, in order
	current int   // index into matches of the one the log is on; -1 before the first jump

	origin int // the scroll the search was opened at, restored when it is abandoned
}

// reset forgets the query and its matches.
func (s *logSearch) reset() {
	s.filter.Reset()
	s.matches = nil
	s.current = -1
}

// typing reports whether keys are going into the query.
func (s logSearch) typing() bool { return s.filter.Active }

// applied reports whether a query is in force, so n / N have something to step through.
func (s logSearch) applied() bool { return s.filter.Applied() }

// find recomputes the matches over the log's lines, lower-cased once by the caller.
func (s *logSearch) find(lowerLines []string) {
	s.matches = s.matches[:0]
	s.current = -1
	if s.filter.Query == "" {
		return
	}
	q := strings.ToLower(s.filter.Query)
	for i, line := range lowerLines {
		if strings.Contains(line, q) {
			s.matches = append(s.matches, i)
		}
	}
}

// status renders the query with how far through its matches the log is, for the
// pane's title.
func (s logSearch) status() string {
	hint := s.filter.Hint()
	if hint == "" {
		return ""
	}
	switch {
	case s.filter.Query == "":
		return hint
	case len(s.matches) == 0:
		return hint + "  no match"
	case s.current < 0:
		return fmt.Sprintf("%s  %s", hint, plural(len(s.matches), "line"))
	}
	return fmt.Sprintf("%s  %d/%d", hint, s.current+1, len(s.matches))
}

// typedText is the text a key press types, for the hosts that only pass the key's
// string on: a printable key's string is its text, except a space, which reads "space".
func typedText(key string) (string, bool) {
	if key == "space" {
		return " ", true
	}
	if utf8.RuneCountInString(key) == 1 {
		return key, true
	}
	return "", false
}

// highlightMatches marks every occurrence of the query in a row of plain log text.
func highlightMatches(row, query string, style func(string) string) string {
	if query == "" {
		return row
	}
	lower, q := strings.ToLower(row), strings.ToLower(query)
	if len(lower) != len(row) {
		// Lower-casing changed the byte length, so offsets in one would not fit the other;
		// the line is still found, it is only not marked.
		return row
	}
	var b strings.Builder
	at := 0
	for {
		i := strings.Index(lower[at:], q)
		if i < 0 {
			break
		}
		start := at + i
		b.WriteString(row[at:start])
		b.WriteString(style(row[start : start+len(q)]))
		at = start + len(q)
	}
	if at == 0 {
		return row
	}
	b.WriteString(row[at:])
	return b.String()
}

// withSearch adds a search's status to a pane title.
func withSearch(title, status string) string {
	if status == "" {
		return title
	}
	return title + "  " + status
}

// searchKey applies a key to the search in an open log and reports whether it took it.
// Hosts call it before their own Esc, so Esc cancels or clears a search before it
// closes the log.
func (p *jobsPanel) searchKey(key string) bool {
	if p.trace == "" {
		return false
	}
	s := &p.search

	if s.typing() {
		switch key {
		case keyEnter:
			s.filter.Active = false
			if s.filter.Query == "" {
				s.reset()
			}
			return true
		case keyEscape:
			// Abandoning the search goes back to where it started, as in less and vim.
			s.reset()
			p.traceScroll = s.origin
			return true
		case "backspace":
			s.filter.Query = components.TrimLastRune(s.filter.Query)
			p.searchFromOrigin()
			return true
		case "up", "down", "ctrl+d", "ctrl+u", "pgup", "pgdown":
			// Scrolling still works while typing; letters, j and k included, are the query.
			return false
		}
		if text, ok := typedText(key); ok {
			s.filter.Query += text
			p.searchFromOrigin()
		}
		// Anything else is swallowed: no job action fires from inside a query.
		return true
	}

	switch key {
	case keySearch:
		// Resume editing the query in force rather than starting over, as the lists do.
		s.filter.Active = true
		s.origin = p.traceScroll
		return true
	case keySearchNext, keySearchPrev:
		if !s.applied() {
			return false
		}
		if key == keySearchNext {
			p.stepMatch(1)
		} else {
			p.stepMatch(-1)
		}
		return true
	case keyEscape:
		if s.applied() {
			s.reset()
			return true
		}
	}
	return false
}

// paste takes pasted text into a search being typed.
func (p *jobsPanel) paste(content string) {
	if p.trace != "" && p.search.filter.Paste(content) {
		p.searchFromOrigin()
	}
}

// typingSearch reports whether keys are going into a log search, so the shell does not
// read them as its own commands.
func (p *jobsPanel) typingSearch() bool { return p.trace != "" && p.search.typing() }

// searchFromOrigin re-runs the search as the query changes, landing on the first match
// at or below where the search was opened, and back there when nothing matches.
func (p *jobsPanel) searchFromOrigin() {
	s := &p.search
	s.find(p.traceLower)
	if len(s.matches) == 0 {
		p.traceScroll = s.origin
		return
	}
	at := 0
	for i, line := range s.matches {
		if start, _ := p.lineRows(line); start >= s.origin {
			at = i
			break
		}
	}
	p.showMatch(at)
}

// stepMatch moves to the next (+1) or previous (-1) match, wrapping at the ends. When the
// match it was on has been scrolled away, it steps from what is on screen instead.
func (p *jobsPanel) stepMatch(dir int) {
	s := &p.search
	n := len(s.matches)
	if n == 0 {
		return
	}
	top, rows := p.traceScroll, p.visibleRows()

	if s.current >= 0 && s.current < n {
		if start, _ := p.lineRows(s.matches[s.current]); start >= top && start < top+rows {
			p.showMatch((s.current + dir + n) % n)
			return
		}
	}

	if dir > 0 {
		for i, line := range s.matches {
			if start, _ := p.lineRows(line); start >= top {
				p.showMatch(i)
				return
			}
		}
		p.showMatch(0)
		return
	}
	for i := n - 1; i >= 0; i-- {
		if start, _ := p.lineRows(s.matches[i]); start < top {
			p.showMatch(i)
			return
		}
	}
	p.showMatch(n - 1)
}

// showMatch makes a match the current one and scrolls it into view: left where it is
// when already on screen, otherwise a third of the way down, so the lines leading up to
// it show too.
func (p *jobsPanel) showMatch(i int) {
	s := &p.search
	s.current = i
	start, _ := p.lineRows(s.matches[i])
	if start < 0 {
		return
	}
	rows := p.visibleRows()
	if start < p.traceScroll || start >= p.traceScroll+rows {
		p.traceScroll = max(0, start-rows/3)
	}
}

// visibleRows is how many log rows the pane shows, as of the last frame.
func (p *jobsPanel) visibleRows() int {
	if p.traceRows > 0 {
		return p.traceRows
	}
	return 10
}
