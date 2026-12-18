package views

import (
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// openBrowserCmd returns an exec.Cmd to open a URL: with $BROWSER when it is set, as git
// and gh do, else with the platform's opener.
func openBrowserCmd(rawURL string) *exec.Cmd {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil
	}
	u := parsed.String()

	if cmd := browserEnvCmd(os.Getenv("BROWSER"), u); cmd != nil {
		return cmd
	}

	switch runtime.GOOS {
	case "linux":
		return exec.Command("xdg-open", u)
	default:
		return exec.Command("open", u)
	}
}

// browserEnvCmd builds the command that $BROWSER names: a program, possibly with
// arguments, given the URL in place of %s or else after the last argument. It returns
// nil when $BROWSER is empty.
func browserEnvCmd(browser, u string) *exec.Cmd {
	fields := strings.Fields(browser)
	if len(fields) == 0 {
		return nil
	}
	placed := false
	for i := 1; i < len(fields); i++ {
		if strings.Contains(fields[i], "%s") {
			fields[i] = strings.ReplaceAll(fields[i], "%s", u)
			placed = true
		}
	}
	if !placed {
		fields = append(fields, u)
	}
	return exec.Command(fields[0], fields[1:]...)
}
