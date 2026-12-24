package app

import (
	"context"
	"errors"
	"net/url"

	"github.com/google/uuid"

	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
)

// EnvPassphrase is the variable that gives the passphrase of the encrypted
// store.
const EnvPassphrase = "BP_E2EE_PASSPHRASE" //nolint:gosec // The name of a variable, not a secret.

// passphraseTries is how often a wrong passphrase is asked again.
const passphraseTries = 3

// E2EELocation is where the encryption secrets of user are, on the instance
// of ws.
func (st *State) E2EELocation(ws *session.Workspace, user uuid.UUID) (e2ee.Location, error) {
	u, err := url.Parse(ws.APIURL)
	if err != nil {
		return e2ee.Location{}, st.Locale.Errorf("%s is not an address: %w", ws.APIURL, err)
	}
	return e2ee.Location{
		ConfigDir: st.ConfigDir, RuntimeDir: st.Getenv("XDG_RUNTIME_DIR"), Keyring: st.Keyring,
		Instance: u.Host, User: user,
	}, nil
}

// E2EEStore opens the store at l, made if there is none. Without a keychain,
// its passphrase comes from BP_E2EE_PASSPHRASE, else is asked for in the
// interactive mode.
func (st *State) E2EEStore(ctx context.Context, l e2ee.Location) (*e2ee.Store, error) {
	ask, asked := st.askPassphrase()
	s, err := l.Open(ctx, ask)
	for try := 1; asked && try < passphraseTries && errors.Is(err, e2ee.ErrWrongPassphrase); try++ {
		if err = st.Printer.Notice(st.Locale.Get("Wrong passphrase.")); err != nil {
			return nil, err
		}
		s, err = l.Open(ctx, ask)
	}
	return s, st.storeError(err)
}

// askPassphrase is how to get the passphrase of the store, nil when there
// is no way, and whether the user is asked, so may be asked again.
func (st *State) askPassphrase() (e2ee.AskFunc, bool) {
	if given := st.Getenv(EnvPassphrase); given != "" {
		return func(context.Context, bool) (string, error) { return given, nil }, false
	}
	env, ok := st.Printer.Views()
	if !ok || st.Completing {
		return nil, false
	}
	return func(ctx context.Context, creating bool) (string, error) {
		if creating {
			return st.newPassphrase(ctx, env)
		}
		return tui.Password(ctx, env, st.Locale.Get("Passphrase of the encryption keys of this machine"))
	}, true
}

// newPassphrase asks to choose a passphrase, typed twice.
func (st *State) newPassphrase(ctx context.Context, env tui.Env) (string, error) {
	loc := st.Locale
	if err := st.Printer.Notice(loc.Get(
		"This system has no keychain to keep the encryption keys of this machine: choose a passphrase to protect them. Nobody can recover it.",
	)); err != nil {
		return "", err
	}
	for {
		first, err := tui.Password(ctx, env, loc.GetN(
			"New passphrase, %d character at least", "New passphrase, %d characters at least",
			e2ee.MinPassphrase, e2ee.MinPassphrase,
		))
		if err != nil {
			return "", err
		}
		problem := loc.Get("Too short.")
		if len([]rune(first)) >= e2ee.MinPassphrase {
			again, errAgain := tui.Password(ctx, env, loc.Get("The same passphrase again"))
			if errAgain != nil || again == first {
				return first, errAgain
			}
			problem = loc.Get("They are not the same.")
		}
		if err = st.Printer.Notice(problem); err != nil {
			return "", err
		}
	}
}

// storeError says what to do about an error of the encrypted store.
func (st *State) storeError(err error) error {
	loc := st.Locale
	switch {
	case errors.Is(err, e2ee.ErrPassphraseNeeded):
		return UsageError{Err: loc.Errorf(
			"the encryption keys of this machine need their passphrase: give it with %s", EnvPassphrase)}
	case errors.Is(err, e2ee.ErrWrongPassphrase):
		return exitcode.New(exitcode.Unauthenticated,
			loc.Errorf("wrong passphrase for the encryption keys of this machine"))
	case errors.Is(err, e2ee.ErrShortPassphrase):
		return UsageError{Err: loc.Errorf("%s needs %d characters at least", EnvPassphrase, e2ee.MinPassphrase)}
	case errors.Is(err, e2ee.ErrKeyLost):
		return loc.Errorf("the keychain no longer has the key of this machine's encryption keys: they can't be read")
	case errors.Is(err, e2ee.ErrKeychain):
		return loc.Errorf(
			"the keychain holds the key of this machine's encryption keys, and doesn't answer: unlock it, then try again",
		)
	default:
		return err
	}
}
