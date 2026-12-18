package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndexOutput_SendsBareLineFeedsAsIndex(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	o := &indexOutput{File: f}
	// A "\r\n" is a real new line and stays; a bare "\n" is a cursor move. The last write
	// splits a "\r\n" across two calls.
	for _, s := range []string{"a\r\nb\n\x1b[5Cc\n", "d\r", "\ne"} {
		if n, err := o.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	got, _ := os.ReadFile(f.Name())
	want := "a\r\nb\x1bD\x1b[5Cc\x1bDd\r\ne"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
