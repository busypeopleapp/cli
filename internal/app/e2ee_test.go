package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/testhelpers"
)

// storeCommand opens the encrypted store.
func storeCommand(st *app.State) *cli.Command {
	return &cli.Command{Name: "store", Action: func(ctx context.Context, _ *cli.Command) error {
		l, err := st.E2EELocation(
			&session.Workspace{APIURL: "https://api.example.com"},
			uuid.MustParse(testhelpers.UserID),
		)
		if err != nil {
			return err
		}
		_, err = st.E2EEStore(ctx, l)
		return err
	}}
}

// Without a keychain, a script gives the passphrase in its environment.
func TestE2EEStore(t *testing.T) {
	t.Parallel()
	keyring := &testhelpers.Keyring{Broken: true}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	run := func(passphrase string) (int, string) {
		env[app.EnvPassphrase] = passphrase
		code, _, stderr := testhelpers.RunSystem(t, testhelpers.System{Keyring: keyring}, env,
			[]app.CommandFunc{storeCommand}, "-n", "store")
		return code, stderr
	}
	code, stderr := run("")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "give it with BP_E2EE_PASSPHRASE")
	code, stderr = run("short")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "needs 12 characters at least")
	code, stderr = run("correct horse battery")
	assert.Equal(t, exitcode.OK, code, stderr)
	code, stderr = run("another horse battery")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "wrong passphrase")

	// With one, nothing is asked.
	env["BP_CONFIG_DIR"], keyring = t.TempDir(), &testhelpers.Keyring{}
	code, stderr = run("")
	assert.Equal(t, exitcode.OK, code, stderr)
	keyring = &testhelpers.Keyring{}
	code, stderr = run("")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "no longer has the key")
	keyring.Broken = true
	_, stderr = run("")
	assert.Contains(t, stderr, "doesn't answer")
}
