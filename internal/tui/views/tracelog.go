package views

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// A runner with timestamps on writes every line of a job log as
//
//	2026-12-18T13:11:04.633673Z 00O Using helper image ...
//
// the time, a stream number, O or E for stdout or stderr, and then a space for a new line
// or a "+" for one that carries on the line before it.
var timestampedLine = regexp.MustCompile(`^\d{4}-\d\d-\d\dT(\d\d:\d\d:\d\d)(?:\.\d+)?Z [0-9a-f]{2}[OE]([ +])`)

// sectionMarker is how GitLab marks where a collapsible section of a log starts and ends:
// "section_start:1797599464:prepare_script[collapsed=true]" followed by a carriage
// return. It is bookkeeping for GitLab's own page, not something the job wrote.
var sectionMarker = regexp.MustCompile(`section_(?:start|end):\d+:[^\r\n]*?(?:\r|$)`)

// cleanTrace turns a raw job log into the lines to read: GitLab's section markers gone,
// ANSI codes stripped, a line overwritten with carriage returns shown as it ended up, and
// a timestamped log's prefix cut down to the time of day.
func cleanTrace(trace string) []string {
	type logical struct{ time, raw string }
	var lines []logical
	for _, line := range strings.Split(trace, "\n") {
		line = strings.TrimRight(line, "\r")
		m := timestampedLine.FindStringSubmatch(line)
		if m == nil {
			lines = append(lines, logical{raw: line})
			continue
		}
		rest := line[len(m[0]):]
		if m[2] == "+" && len(lines) > 0 {
			lines[len(lines)-1].raw += rest
			continue
		}
		lines = append(lines, logical{time: m[1], raw: rest})
	}

	out := make([]string, 0, len(lines))
	for _, l := range lines {
		marked := sectionMarker.MatchString(l.raw)
		text := ansi.Strip(sectionMarker.ReplaceAllString(l.raw, ""))
		// What a terminal would show: a progress line rewritten in place ends as its last
		// version.
		if i := strings.LastIndex(text, "\r"); i >= 0 {
			text = text[i+1:]
		}
		// A line that was only a marker was never output; a section heading that shares
		// its line with the marker is kept.
		if marked && strings.TrimSpace(text) == "" {
			continue
		}
		if l.time != "" {
			text = l.time + " " + text
		}
		out = append(out, text)
	}
	return out
}
