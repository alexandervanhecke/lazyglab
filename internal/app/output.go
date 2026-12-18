package app

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

// lineOutput is the terminal output, redrawn as whole lines.
//
// Bubble Tea's renderer keeps its output small with cursor tricks: it scrolls regions
// of the screen, then patches cells with relative moves, tabs and backspaces. Every
// layer between lazyglab and the screen has to follow those exactly. A tmux nested
// over an SSH relay was seen not to: the job list was wiped and log text landed in
// column 1.
//
// So everything the renderer writes goes into a terminal emulator that keeps an exact
// copy of the screen, and the real terminal gets only the result: each row that
// changed, written whole from its first column. Sequences that do not draw — modes,
// queries, the clipboard, the title — go through unchanged and in order.
//
// This applies only on the alternate screen, where the program draws. Before it
// starts, after it quits, and while an editor has the terminal, output goes straight
// through.
//
// It keeps the *os.File's descriptor, so the program still sees a terminal: raw mode,
// the window size and resizes work as before.
type lineOutput struct {
	*os.File

	emu    *cvt.Emulator
	parser *ansi.Parser
	state  byte
	carry  []byte // the start of a sequence split across writes

	sent  []string // each row as last written to the terminal
	known []bool   // whether sent is what the terminal shows for that row
	dirty bool     // the copy changed since the rows were last compared

	out bytes.Buffer
}

func newLineOutput(f *os.File) *lineOutput {
	w, h := 80, 24
	if cw, ch, err := term.GetSize(int(f.Fd())); err == nil && cw > 0 && ch > 0 {
		w, h = cw, ch
	}
	return newLineOutputSized(f, w, h)
}

// newLineOutputSized starts the copy at a given size; the size follows the terminal
// from then on when f is one.
func newLineOutputSized(f *os.File, w, h int) *lineOutput {
	o := &lineOutput{File: f, emu: cvt.NewEmulator(w, h), parser: ansi.NewParser()}
	// The copy answers the program's queries as a terminal would; the answers that count
	// come from the real terminal, so these are drained and dropped.
	go func() { _, _ = io.Copy(io.Discard, o.emu) }()
	o.forget(h)
	return o
}

// forget marks every row unknown, so the next comparison writes them all.
func (o *lineOutput) forget(h int) {
	o.sent = make([]string, h)
	o.known = make([]bool, h)
	o.dirty = true
}

func (o *lineOutput) Write(p []byte) (int, error) {
	o.out.Reset()
	o.followSize()

	data := p
	if len(o.carry) > 0 {
		data = append(o.carry, p...)
		o.carry = nil
	}
	for len(data) > 0 {
		seq, _, n, state := ansi.DecodeSequence(data, o.state, o.parser)
		if n == 0 {
			break
		}
		if state != ansi.NormalState && n == len(data) {
			// The rest is a sequence still being written; finish it next time.
			o.carry = append([]byte(nil), data...)
			o.state = ansi.NormalState
			break
		}
		o.state = state
		data = data[n:]
		o.handle(seq)
	}
	o.flushRows()

	if _, err := o.File.Write(o.out.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// handle feeds one sequence to the copy and decides what the terminal gets.
func (o *lineOutput) handle(seq []byte) {
	wasAlt := o.emu.IsAltScreen()
	draws := drawsOnScreen(seq, ansi.Cmd(o.parser.Command()))

	if !wasAlt {
		// Not drawing on the program's screen: the terminal gets it as written.
		_, _ = o.emu.Write(seq)
		o.out.Write(seq)
		if o.emu.IsAltScreen() {
			o.forget(o.emu.Height()) // entering the alternate screen clears it
			o.blankRows()
		}
		return
	}

	if draws {
		_, _ = o.emu.Write(seq)
		o.dirty = true
		return
	}

	// A mode, a query, the clipboard: the rows drawn so far go first, so the terminal
	// sees everything in the order it was written.
	o.flushRows()
	_, _ = o.emu.Write(seq)
	o.out.Write(seq)
	if !o.emu.IsAltScreen() {
		o.forget(o.emu.Height()) // back on the main screen, which the terminal restores
	}
}

// blankRows records that every row of a freshly entered alternate screen is empty.
func (o *lineOutput) blankRows() {
	for y := range o.sent {
		o.sent[y], o.known[y] = "", true
	}
	o.dirty = true
}

// followSize resizes the copy when the window changed, and has every row written again:
// a terminal reflows or clears a resized screen in its own way.
func (o *lineOutput) followSize() {
	w, h, err := term.GetSize(int(o.Fd()))
	if err != nil || w <= 0 || h <= 0 || (w == o.emu.Width() && h == o.emu.Height()) {
		return
	}
	o.emu.Resize(w, h)
	o.forget(h)
}

// flushRows writes every row of the copy that differs from what the terminal shows,
// then puts the cursor where the copy has it.
func (o *lineOutput) flushRows() {
	if !o.dirty || !o.emu.IsAltScreen() {
		return
	}
	o.dirty = false
	w, h := o.emu.Width(), o.emu.Height()
	wrote := false
	for y := 0; y < h && y < len(o.sent); y++ {
		row, full := o.renderRow(y, w)
		if o.known[y] && row == o.sent[y] {
			continue
		}
		o.out.WriteString("\x1b[" + strconv.Itoa(y+1) + ";1H")
		o.out.WriteString(row)
		o.out.WriteString(ansi.ResetStyle)
		if !full {
			// Clear the rest of the row. Not after a row that reaches the last column: the
			// cursor waits there to wrap, and a clear would take the last character with it.
			o.out.WriteString(ansi.EraseLineRight)
		}
		o.sent[y], o.known[y] = row, true
		wrote = true
	}
	if wrote {
		pos := o.emu.CursorPosition()
		fmt.Fprintf(&o.out, "\x1b[%d;%dH", pos.Y+1, pos.X+1)
	}
}

// renderRow is one row of the copy with its colours, and whether it reaches the last
// column.
func (o *lineOutput) renderRow(y, w int) (string, bool) {
	line := make(uv.Line, w)
	last := -1
	for x := 0; x < w; x++ {
		if c := o.emu.CellAt(x, y); c != nil {
			line[x] = *c
			if !c.Equal(&uv.EmptyCell) && !c.IsZero() {
				last = x + max(c.Width, 1) - 1
			}
		} else {
			line[x] = uv.EmptyCell
		}
	}
	// Trailing blanks are always in the default style (the renderer resets before blank
	// cells), so the clear after the row covers them.
	return strings.TrimRight(line.Render(), " "), last >= w-1
}

// drawsOnScreen reports whether a sequence changes what is on screen or where the cursor
// is, as opposed to a mode, a query or data for the terminal itself.
func drawsOnScreen(seq []byte, cmd ansi.Cmd) bool {
	if len(seq) == 0 {
		return false
	}
	switch {
	case ansi.HasCsiPrefix(seq):
		return csiDraws(cmd)
	case ansi.HasOscPrefix(seq), ansi.HasDcsPrefix(seq), ansi.HasApcPrefix(seq),
		ansi.HasPmPrefix(seq), ansi.HasSosPrefix(seq):
		return false
	case ansi.HasEscPrefix(seq):
		// Keypad modes are input settings; the rest (save and restore the cursor, index,
		// reverse index, character sets) move or draw.
		return cmd.Final() != '=' && cmd.Final() != '>'
	case seq[0] == ansi.BEL:
		return false
	}
	return true // text and the controls that move the cursor
}

func csiDraws(cmd ansi.Cmd) bool {
	final, prefix, inter := cmd.Final(), cmd.Prefix(), cmd.Intermediate()
	switch {
	case prefix == '>' || prefix == '<' || prefix == '=':
		return false // keyboard protocols, version queries
	case inter == '$' || inter == ' ':
		return false // mode reports, cursor shape
	case final == 'c' || final == 'n' || final == 't':
		return false // device attributes, status reports, window operations
	case prefix == '?' && (final == 'h' || final == 'l'):
		// Private modes are the terminal's, except the few that change where text goes.
		return false
	case prefix == '?' && final == 'u':
		return false // keyboard protocol query
	}
	return true
}
