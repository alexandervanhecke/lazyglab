package views

import (
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// statuses runs a command and what it batches, returning the status texts it reports and
// what it put on the clipboard. The clipboard program is switched off for the test.
func statuses(t *testing.T, cmd tea.Cmd) (texts []string, clipboard string) {
	t.Helper()
	old := clipboardProgram
	clipboardProgram = func() (string, []string) { return "", nil }
	defer func() { clipboardProgram = old }()

	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, sub := range msg {
				walk(sub)
			}
		case StatusMsg:
			texts = append(texts, msg.Text)
		default:
			// Bubble Tea's clipboard message is unexported; it is a string underneath.
			if v := reflect.ValueOf(msg); v.IsValid() && v.Type().String() == "tea.setClipboardMsg" {
				clipboard = v.String()
			}
		}
	}
	walk(cmd)
	return texts, clipboard
}

// logPanel is a panel with the log of its first job open and a clock the test moves.
func logPanel(clock *time.Time) *jobsPanel {
	p := samplePanel()
	p.now = func() time.Time { return *clock }
	p.setTrace("2026-12-18T13:11:04.633694Z 00O Using helper image\n" +
		"section_start:1:step\r\x1b[0K\x1b[32mall good\x1b[0m\n")
	return p
}

func TestCopyLog_YYCopiesTheLog(t *testing.T) {
	clock := time.Unix(0, 0)
	p := logPanel(&clock)

	cmd, _ := p.handleKey("y", 20)
	if texts, clip := statuses(t, cmd); clip != "build" || !strings.Contains(strings.Join(texts, ""), "Copied build") {
		t.Fatalf("first y: clipboard %q, status %v; want the job's name", clip, texts)
	}

	clock = clock.Add(200 * time.Millisecond)
	cmd, _ = p.handleKey("y", 20)
	texts, clip := statuses(t, cmd)
	if clip != "13:11:04 Using helper image\nall good" {
		t.Errorf("yy put %q on the clipboard, want the log as it reads in the pane", clip)
	}
	if len(texts) != 1 || !strings.Contains(texts[0], "Copied the log of build (2 lines)") {
		t.Errorf("status = %v", texts)
	}
}

func TestCopyLog_SlowSecondYCopiesTheNameAgain(t *testing.T) {
	clock := time.Unix(0, 0)
	p := logPanel(&clock)
	p.handleKey("y", 20)
	clock = clock.Add(2 * time.Second)
	cmd, _ := p.handleKey("y", 20)
	if _, clip := statuses(t, cmd); clip != "build" {
		t.Errorf("a slow second y copied %q, want the name", clip)
	}
}

func TestCopyLog_ThirdYStartsOver(t *testing.T) {
	// yy copied the log; one more y is a fresh copy of the name, not the log again.
	clock := time.Unix(0, 0)
	p := logPanel(&clock)
	p.handleKey("y", 20)
	p.handleKey("y", 20)
	cmd, _ := p.handleKey("y", 20)
	if _, clip := statuses(t, cmd); clip != "build" {
		t.Errorf("third y copied %q, want the name", clip)
	}
}

func TestCopyLog_OnlyWithTheLogOpen(t *testing.T) {
	clock := time.Unix(0, 0)
	p := samplePanel()
	p.now = func() time.Time { return clock }
	p.handleKey("y", 20)
	cmd, _ := p.handleKey("y", 20)
	if _, clip := statuses(t, cmd); clip != "build" {
		t.Errorf("yy on the job list copied %q, want the name", clip)
	}
}

func TestCopyLog_SearchTakesTheYs(t *testing.T) {
	clock := time.Unix(0, 0)
	p := logPanel(&clock)
	p.traceView(80, 12)
	p.searchKey("/")
	p.searchKey("y")
	p.searchKey("y")
	if p.search.filter.Query != "yy" {
		t.Errorf("query = %q; typing a search must not copy", p.search.filter.Query)
	}
}
