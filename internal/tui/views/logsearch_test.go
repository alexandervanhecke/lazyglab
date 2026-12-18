package views

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexandervanhecke/lazyglab/internal/gitlab"
)

// searchLog is a 100-line log with ERROR on lines 20, 50 and 80, opened in a panel and
// rendered once so the panel knows its rows.
func searchLog(t *testing.T) *jobsPanel {
	t.Helper()
	var b strings.Builder
	for i := 0; i < 100; i++ {
		if i == 20 || i == 50 || i == 80 {
			fmt.Fprintf(&b, "line %d: ERROR something broke\n", i)
		} else {
			fmt.Fprintf(&b, "line %d: fine\n", i)
		}
	}
	p := samplePanel()
	p.setTrace(b.String())
	p.traceView(80, 12) // 10 rows on screen
	return p
}

func typeQuery(p *jobsPanel, q string) {
	p.searchKey("/")
	for _, r := range q {
		p.searchKey(string(r))
	}
}

func currentLine(p *jobsPanel) int { return p.search.matches[p.search.current] }

func TestLogSearch_TypingJumpsToTheFirstMatch(t *testing.T) {
	p := searchLog(t)
	typeQuery(p, "error") // case-insensitive

	if !p.typingSearch() {
		t.Fatal("the search should still be taking keys")
	}
	if len(p.search.matches) != 3 {
		t.Fatalf("matches = %v, want lines 20, 50 and 80", p.search.matches)
	}
	if currentLine(p) != 20 {
		t.Errorf("on line %d, want 20", currentLine(p))
	}
	if p.traceScroll > 20 || p.traceScroll+10 <= 20 {
		t.Errorf("scroll %d does not show line 20", p.traceScroll)
	}
	if !strings.Contains(p.detailTitle(), "/error█  1/3") {
		t.Errorf("title = %q, want the query and 1/3", p.detailTitle())
	}
}

func TestLogSearch_NextAndPreviousWrap(t *testing.T) {
	p := searchLog(t)
	typeQuery(p, "ERROR")
	p.searchKey("enter")
	if p.typingSearch() {
		t.Fatal("Enter should stop the typing")
	}

	for _, want := range []int{50, 80, 20} {
		p.searchKey("n")
		p.traceView(80, 12)
		if currentLine(p) != want {
			t.Errorf("n: on line %d, want %d", currentLine(p), want)
		}
	}
	for _, want := range []int{80, 50} {
		p.searchKey("N")
		p.traceView(80, 12)
		if currentLine(p) != want {
			t.Errorf("N: on line %d, want %d", currentLine(p), want)
		}
	}
}

func TestLogSearch_NextStartsFromWhatIsOnScreen(t *testing.T) {
	// Scrolled away from the match it was on, n finds the next one below the view rather
	// than jumping back.
	p := searchLog(t)
	typeQuery(p, "ERROR")
	p.searchKey("enter")
	p.traceScroll = 60
	p.searchKey("n")
	if currentLine(p) != 80 {
		t.Errorf("on line %d, want 80", currentLine(p))
	}
}

func TestLogSearch_LettersAreTheQueryNotCommands(t *testing.T) {
	p := searchLog(t)
	typeQuery(p, "jRCpn")
	if p.search.filter.Query != "jRCpn" {
		t.Errorf("query = %q", p.search.filter.Query)
	}
	if p.traceScroll != 0 {
		t.Error("j scrolled the log while typing a query")
	}
}

func TestLogSearch_EscCancelsThenClearsThenCloses(t *testing.T) {
	p := searchLog(t)
	typeQuery(p, "ERROR")
	p.searchKey("esc")
	if p.search.filter.Query != "" || p.traceScroll != 0 {
		t.Errorf("Esc while typing should drop the query and go back, scroll %d", p.traceScroll)
	}

	typeQuery(p, "ERROR")
	p.searchKey("enter")
	if !p.searchKey("esc") || p.search.applied() {
		t.Error("Esc should clear an applied search")
	}
	if p.searchKey("esc") {
		t.Error("with no search, Esc is the host's: it closes the log")
	}
}

func TestLogSearch_NWithoutSearchIsNotTaken(t *testing.T) {
	p := searchLog(t)
	if p.searchKey("n") || p.searchKey("N") {
		t.Error("n / N have nothing to do without a search")
	}
}

func TestLogSearch_FindsAMatchAcrossAWrap(t *testing.T) {
	p := samplePanel()
	p.setTrace(strings.Repeat("x", 30) + "needle\nother\n")
	p.traceView(20+4, 12) // 20 columns: "needle" straddles the wrap
	typeQuery(p, "needle")
	if len(p.search.matches) != 1 || p.search.matches[0] != 0 {
		t.Errorf("matches = %v, want line 0", p.search.matches)
	}
}

func TestLogSearch_HighlightsMatches(t *testing.T) {
	got := highlightMatches("an Error and an error", "error", func(s string) string { return "[" + s + "]" })
	if got != "an [Error] and an [error]" {
		t.Errorf("got %q", got)
	}
}

func TestLogSearch_FooterSaysWhatTheKeysDo(t *testing.T) {
	p := searchLog(t)
	if !hasHint(p.keyHints(), "/", "Search") {
		t.Error("an open log should offer / to search")
	}
	typeQuery(p, "ERROR")
	p.searchKey("enter")
	if !hasHint(p.keyHints(), "n/N", "Next/prev match") {
		t.Error("with a search in force the footer should offer n/N")
	}
}

func TestPipelinesView_SearchesTheLog(t *testing.T) {
	// End to end through the view: / and the query reach the log, the view tells the
	// shell it is capturing text, and Esc clears the search before closing the log.
	v := NewPipelinesView(&Context{})
	v.width, v.height = 120, 30
	v.items = []gitlab.Pipeline{{ID: 722175, Status: "failed"}}
	v.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	v.Update(JobsLoadedMsg{Jobs: []gitlab.Job{{ID: 1, Name: "build", Stage: "build"}}})
	v.Update(JobTraceLoadedMsg{Trace: "one\ntwo ERROR\nthree\n"})
	v.Body(120, 30)

	v.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !v.CapturingText() {
		t.Fatal("typing a log search should capture text")
	}
	v.Update(tea.PasteMsg{Content: "error"})
	v.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(v.jobs.search.matches) != 1 {
		t.Fatalf("matches = %v, want one", v.jobs.search.matches)
	}

	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	v.Update(esc)
	if !v.jobs.showingTrace() || v.jobs.search.applied() {
		t.Error("the first Esc should clear the search and keep the log open")
	}
	v.Update(esc)
	if v.jobs.showingTrace() {
		t.Error("the second Esc should close the log")
	}
}
