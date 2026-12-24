// Package browser opens links in the user's browser: $BROWSER when set,
// else the OS's opener (open on macOS, xdg-open elsewhere on Unix,
// rundll32 on Windows).
package browser

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNoBrowser is a system without a way to open a link.
var ErrNoBrowser = errors.New("no browser to open the link")

// Opener returns the function that opens a link, reading BROWSER through
// getenv. It returns once the browser is started, without waiting for it.
func Opener(getenv func(string) string) func(link string) error {
	return func(link string) error { return start(getenv("BROWSER"), link) }
}

// OpenFile opens the file at path in the OS's viewer of its kind, whatever
// BROWSER says. The OS runs a program or a script it is given: the caller
// opens documents only.
func OpenFile(path string) error {
	return start("", path)
}

// start starts the opener, browser when set, on target.
func start(browser, target string) error {
	name, args := command(runtime.GOOS, browser)
	if name == "" {
		return ErrNoBrowser
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoBrowser, err)
	}
	cmd := exec.CommandContext(context.Background(), path, append(args, target)...)
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("failed to open %s: %w", target, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// command returns the program that opens a link on goos, and its first
// arguments: BROWSER's first entry (a list separated by colons, each a
// command line) when set.
func command(goos, browser string) (string, []string) {
	if browser != "" {
		first, _, _ := strings.Cut(browser, ":")
		if fields := strings.Fields(first); len(fields) > 0 {
			return fields[0], fields[1:]
		}
	}
	switch goos {
	case "darwin":
		return "open", nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler"}
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos":
		return "xdg-open", nil
	default:
		return "", nil
	}
}
