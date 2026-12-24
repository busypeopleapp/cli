package private

import (
	"errors"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
)

// Explain says what to do about an error of the encryption, and gives the
// API's their exit codes.
func Explain(st *app.State, ws *session.Workspace, err error) error {
	loc := st.Locale
	switch {
	case err == nil:
		return nil
	case errors.Is(err, e2ee.ErrNoIdentity):
		return exitcode.New(exitcode.NotFound, loc.Errorf("encryption is not set up yet: run bp e2ee setup"))
	case errors.Is(err, e2ee.ErrSetUpElsewhere):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"encryption is set up on my other devices: add this machine with bp e2ee link, or bp e2ee restore without them",
		))
	case errors.Is(err, e2ee.ErrNotDevice):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"this machine is not one of my devices: add it with bp e2ee link, or bp e2ee restore"))
	case errors.Is(err, e2ee.ErrAlreadyDevice):
		return exitcode.New(exitcode.Conflict, loc.Errorf("this machine is one of my devices already"))
	case errors.Is(err, e2ee.ErrOtherIdentity), errors.Is(err, e2ee.ErrBackupNoIdentity):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"the identity received is not the one the server shows for me: this machine was not added"))
	case errors.Is(err, e2ee.ErrLinkCode):
		return app.UsageError{Err: loc.Errorf("this is not the code bp e2ee link, or the apps, show")}
	case errors.Is(err, e2ee.ErrLinkOver):
		return exitcode.New(
			exitcode.NotFound,
			loc.Errorf("this code expired, or was used: start again on the new device"),
		)
	case errors.Is(err, e2ee.ErrLinkKey):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"the server shows another key than the one in the code: nothing was sent"))
	case errors.Is(err, e2ee.ErrPeerNoIdentity):
		return exitcode.New(exitcode.NotFound, loc.Errorf("they have not set encryption up yet"))
	case errors.Is(err, e2ee.ErrWaiting):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"this machine is not in the encryption of this chat yet: the app of one of its members lets it in"))
	case errors.Is(err, e2ee.ErrUnreadable):
		return loc.Errorf("this doesn't open with its key: it was changed, or is not what it says")
	default:
		return explainBackup(st, ws, err)
	}
}

// explainBackup is Explain for the errors of the backup.
func explainBackup(st *app.State, ws *session.Workspace, err error) error {
	loc := st.Locale
	switch {
	case errors.Is(err, e2ee.ErrNoBackup):
		return exitcode.New(exitcode.NotFound, loc.Errorf("there is no key backup: bp e2ee backup setup makes it"))
	case errors.Is(err, e2ee.ErrBackupExists):
		return exitcode.New(exitcode.Conflict, loc.Errorf("there is a key backup already"))
	case errors.Is(err, e2ee.ErrBackupLocked):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"this machine doesn't have the key of the backup: open it with bp e2ee restore"))
	case errors.Is(err, e2ee.ErrWrongSecret):
		return exitcode.New(exitcode.Unauthenticated, loc.Errorf("this doesn't open the key backup"))
	case errors.Is(err, e2ee.ErrRecoveryKey):
		return app.UsageError{Err: loc.Errorf("this is not a recovery key")}
	case errors.Is(err, e2ee.ErrWithheld):
		return exitcode.New(exitcode.Forbidden, loc.Errorf(
			"a workspace doesn't let its private chats be restored: a new recovery key would lose their part of the backup",
		))
	case errors.Is(err, e2ee.ErrWeakPassword):
		return app.UsageError{
			Err: loc.Errorf("this master password is too easy to guess: make it longer, a few words for example"),
		}
	case errors.Is(err, e2ee.ErrCommonPassword):
		return app.UsageError{Err: loc.Errorf("this master password is one of the most common ones: choose another")}
	default:
		return st.APIError(ws, err)
	}
}
