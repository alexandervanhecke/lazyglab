package app

import (
	"bytes"
	"os"
)

// indexOutput is the terminal output with every bare line feed sent as IND (ESC D)
// instead.
//
// In raw mode the renderer moves the cursor down with a bare "\n", relying on the line
// feed to keep the column. Somewhere between lazyglab and the screen another layer may
// still translate "\n" into "\r\n" (a devcontainer's terminal connection does), and then
// each such move lands in column 0 and draws the right-hand pane over the left. IND moves
// down and scrolls at the margin exactly as a line feed does, and no tty translates it.
//
// It keeps the *os.File's descriptor, so the program still sees a terminal: raw mode,
// the window size and resizes work as before.
type indexOutput struct {
	*os.File
	prev byte // the last byte written, so a "\r\n" split across writes stays as it is
}

var ind = []byte("\x1bD")

func (o *indexOutput) Write(p []byte) (int, error) {
	if bytes.IndexByte(p, '\n') < 0 {
		if len(p) > 0 {
			o.prev = p[len(p)-1]
		}
		return o.File.Write(p)
	}
	out := make([]byte, 0, len(p)+16)
	prev := o.prev
	for _, c := range p {
		if c == '\n' && prev != '\r' {
			out = append(out, ind...)
		} else {
			out = append(out, c)
		}
		prev = c
	}
	o.prev = prev
	if _, err := o.File.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}
