package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// written runs chunks through a lineOutput of the given size and returns what reached
// the terminal.
func written(t *testing.T, w, h int, chunks ...string) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	o := newLineOutputSized(f, w, h)
	for _, c := range chunks {
		if n, err := o.Write([]byte(c)); err != nil || n != len(c) {
			t.Fatalf("Write(%q) = %d, %v", c, n, err)
		}
	}
	got, _ := os.ReadFile(f.Name())
	return string(got)
}

func TestLineOutput_WritesChangedRowsWhole(t *testing.T) {
	// The renderer scrolls a region and patches a cell with a relative move; the terminal
	// gets neither, only the rows that changed, from their first column.
	got := written(t, 10, 3,
		"\x1b[?1049h\x1b[1;1Hab\x1b[2;1Hcd\x1b[3;1Hef",
		"\x1b[2;3r\x1b[3;1H\x1bD\x1b[1;3r\x1b[2;1H\x1b[3Cx",
	)
	for _, banned := range []string{"\x1b[2;3r", "\x1bD", "\x1b[3C"} {
		if strings.Contains(got, banned) {
			t.Errorf("%q reached the terminal: %q", banned, got)
		}
	}
	// Row 2 now reads "ef x" (scrolled up, then patched); row 3 was scrolled in blank.
	if !strings.Contains(got, "\x1b[2;1Hef x\x1b[m\x1b[K") {
		t.Errorf("row 2 not written whole: %q", got)
	}
	if !strings.Contains(got, "\x1b[3;1H\x1b[m\x1b[K") {
		t.Errorf("row 3 not cleared whole: %q", got)
	}
}

func TestLineOutput_UnchangedRowsAreNotRewritten(t *testing.T) {
	got := written(t, 10, 3, "\x1b[?1049h\x1b[1;1Hab", "\x1b[1;1Hab")
	if strings.Count(got, "\x1b[1;1Hab") != 1 {
		t.Errorf("row 1 written again although it did not change: %q", got)
	}
}

func TestLineOutput_ModesPassThroughInOrder(t *testing.T) {
	got := written(t, 10, 3, "\x1b[?1049h\x1b[?25l\x1b[1;1Hhi\x1b[?2004h\x1b[?1049l")
	i25, iRow, i2004, iExit := strings.Index(got, "\x1b[?25l"), strings.Index(got, "hi"),
		strings.Index(got, "\x1b[?2004h"), strings.Index(got, "\x1b[?1049l")
	if i25 < 0 || iRow < 0 || i2004 < 0 || iExit < 0 || !(i25 < iRow && iRow < i2004 && i2004 < iExit) {
		t.Errorf("modes and rows out of order: %q", got)
	}
}

func TestLineOutput_MainScreenGoesStraightThrough(t *testing.T) {
	if got := written(t, 10, 3, "Loading...\r\n"); got != "Loading...\r\n" {
		t.Errorf("got %q", got)
	}
}

func TestLineOutput_SequenceSplitAcrossWrites(t *testing.T) {
	got := written(t, 10, 3, "\x1b[?1049h\x1b[2;", "1Hok")
	if !strings.Contains(got, "\x1b[2;1Hok") {
		t.Errorf("split sequence lost: %q", got)
	}
}

func TestLineOutput_FullRowIsNotClearedAfter(t *testing.T) {
	// A row reaching the last column leaves the cursor waiting to wrap; a clear there would
	// erase the last character.
	got := written(t, 4, 2, "\x1b[?1049h\x1b[1;1Habcd")
	if !strings.Contains(got, "\x1b[1;1Habcd\x1b[m") || strings.Contains(got, "abcd\x1b[m\x1b[K") {
		t.Errorf("full row not written as is: %q", got)
	}
}
