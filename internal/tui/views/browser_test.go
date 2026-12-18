package views

import (
	"reflect"
	"runtime"
	"testing"
)

func TestOpenBrowserCmdUsesBrowserEnv(t *testing.T) {
	const u = "https://gitlab.example.com/group/project/-/pipelines/1"
	tests := []struct {
		name    string
		browser string
		want    []string
	}{
		{"program", "/home/me/.local/bin/open-url", []string{"/home/me/.local/bin/open-url", u}},
		{"program with arguments", "firefox --new-tab", []string{"firefox", "--new-tab", u}},
		{"URL in place of %s", "w3m %s -dump", []string{"w3m", u, "-dump"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("BROWSER", tt.browser)
			cmd := openBrowserCmd(u)
			if cmd == nil {
				t.Fatal("expected a command")
			}
			if !reflect.DeepEqual(cmd.Args, tt.want) {
				t.Errorf("args = %q, want %q", cmd.Args, tt.want)
			}
		})
	}
}

func TestOpenBrowserCmdWithoutBrowserEnv(t *testing.T) {
	const u = "https://gitlab.example.com/group/project"
	t.Setenv("BROWSER", " ")
	want := "open"
	if runtime.GOOS == "linux" {
		want = "xdg-open"
	}
	cmd := openBrowserCmd(u)
	if cmd == nil || !reflect.DeepEqual(cmd.Args, []string{want, u}) {
		t.Fatalf("got %v, want [%s %s]", cmd, want, u)
	}
}

func TestOpenBrowserCmdRefusesOtherSchemes(t *testing.T) {
	t.Setenv("BROWSER", "/home/me/.local/bin/open-url")
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "::not a url"} {
		if cmd := openBrowserCmd(u); cmd != nil {
			t.Errorf("%q: expected no command, got %v", u, cmd.Args)
		}
	}
}
