package views

import (
	"reflect"
	"testing"
)

func TestCleanTrace_TimestampedLog(t *testing.T) {
	// The shape a runner with timestamps on writes: the markers carry on from the line
	// before with "+", and the section's heading follows them.
	raw := "2026-12-18T13:11:04.633694Z 00O Using helper image: registry.example/helper:x86_64\n" +
		"2026-12-18T13:11:04.644392Z 00O section_end:1797599464:prepare_executor\r\x1b[0K\n" +
		"2026-12-18T13:11:04.644524Z 00O+section_start:1797599464:prepare_script\r\x1b[0K\n" +
		"2026-12-18T13:11:04.644528Z 00O+\x1b[0K\x1b[36;1mPreparing environment\x1b[0;m\n" +
		"2026-12-18T13:11:04.747534Z 00E \x1b[0;33mWaiting for pod\x1b[0;m\n" +
		"2026-12-18T13:11:11.417406Z 01O \n"
	want := []string{
		"13:11:04 Using helper image: registry.example/helper:x86_64",
		"13:11:04 Preparing environment",
		"13:11:04 Waiting for pod",
		"13:11:11 ",
		"",
	}
	if got := cleanTrace(raw); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCleanTrace_PlainLog(t *testing.T) {
	raw := "section_start:1234:get_sources[collapsed=true]\r\x1b[0K\x1b[36;1mGetting source\x1b[0;m\n" +
		"plain\r\n" +
		"Downloading 10%\rDownloading 100%\n" +
		"section_end:1234:get_sources\r\x1b[0K\n"
	want := []string{"Getting source", "plain", "Downloading 100%", ""}
	if got := cleanTrace(raw); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
