package testhelpers

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/session"
)

// System is what Run gives bp beside its environment: the network, the
// browser, the viewer of files and the keychain. The zero System reaches none of them: no
// transport is the real network, so a test that makes requests gives one
// (Instance.Transport).
type System struct {
	Transport http.RoundTripper
	OpenURL   func(link string) error
	OpenFile  func(path string) error
	Keyring   session.Keyring
	Stdin     string
	// Root is the folder the system's folders (/usr, /opt...) are looked for
	// in; an empty temporary folder by default.
	Root string
	// Stderr, when set, gets what bp writes there as it is written: for a
	// command that shows something, then waits.
	Stderr io.Writer
}

// Run runs bp with args and the given top-level commands, and returns its
// exit code, stdout and stderr. env is the whole environment: nothing of
// the process's is read. BP_CONFIG_DIR and BP_CACHE_DIR default to empty
// temporary folders, so the test never touches the user's.
func Run(t *testing.T, env map[string]string, commands []app.CommandFunc, args ...string) (int, string, string) {
	t.Helper()
	return RunSystem(t, System{}, env, commands, args...)
}

// RunSystem is Run with a network, a browser, a keychain or stdin.
func RunSystem(
	t *testing.T,
	sys System,
	env map[string]string,
	commands []app.CommandFunc,
	args ...string,
) (int, string, string) {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	for _, key := range []string{"BP_CONFIG_DIR", "BP_CACHE_DIR"} {
		if _, ok := env[key]; !ok {
			env[key] = t.TempDir()
		}
	}
	transport := sys.Transport
	if transport == nil {
		transport = noNetwork{}
	}
	root := sys.Root
	if root == "" {
		root = t.TempDir()
	}
	var stdout, stderr bytes.Buffer
	errOut := io.Writer(&stderr)
	if sys.Stderr != nil {
		errOut = io.MultiWriter(&stderr, sys.Stderr)
	}
	code := app.Run(t.Context(), app.System{
		Getenv:    func(name string) string { return env[name] },
		Stdin:     strings.NewReader(sys.Stdin),
		Stdout:    &stdout,
		Stderr:    errOut,
		Transport: transport,
		OpenURL:   sys.OpenURL,
		OpenFile:  sys.OpenFile,
		Keyring:   sys.Keyring,
		Zone:      func() string { return env["TZ"] },
		Hostname:  func() (string, error) { return env["HOSTNAME"], nil },

		SystemRoot: root,
	}, append([]string{app.Name}, args...), commands...)
	return code, stdout.String(), stderr.String()
}

// noNetwork refuses every request, so that no test reaches the network by
// mistake.
type noNetwork struct{}

func (noNetwork) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, &noNetworkError{host: req.URL.Host}
}

type noNetworkError struct{ host string }

func (e *noNetworkError) Error() string { return "testhelpers: no network in tests (" + e.host + ")" }
