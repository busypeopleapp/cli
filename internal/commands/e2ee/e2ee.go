// Package e2ee is bp e2ee: this machine as a device of the user's
// end-to-end encryption identity, which reads the private chats, the
// backup of its keys, and the people whose identity was verified.
package e2ee

import (
	"context"
	"errors"
	"os"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
)

// Command is bp e2ee.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "e2ee",
		Aliases: []string{"enc"},
		Usage:   loc.Get("End-to-end encryption: this machine, my other devices, the key backup, verified people"),
		Description: loc.Get(
			"Private chats are encrypted from device to device: this machine reads them once it is one of my devices. bp e2ee setup makes it my first one; when I have others, bp e2ee link adds it to them, and bp e2ee restore does without them, from the key backup.",
		),
		Commands: []*cli.Command{
			statusCommand(st),
			setupCommand(st),
			linkCommand(st),
			approveCommand(st),
			restoreCommand(st),
			devicesCommand(st),
			backupCommand(st),
			verifyCommand(st),
			unverifyCommand(st),
			verificationsCommand(st),
			syncCommand(st),
			lockCommand(st),
			unlockCommand(st),
			resetCommand(st),
		},
	}
}

const (
	flagName  = "name"
	flagStdin = "stdin"

	// maxName is how long the name bp gives a device may be.
	maxName = 60
)

// device is a device of the user, as bp shows it.
type device struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// opened is a session on the workspace, and this machine as a device.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
	d  *e2ee.Device
	at e2ee.Location
}

// open opens the session, and the secrets of this machine if it has some:
// it makes no store, which only what makes it a device does (store).
func open(ctx context.Context, st *app.State) (*opened, error) {
	o, protection, err := locate(ctx, st)
	if err != nil || protection == e2ee.NoStore {
		return o, err
	}
	return o, o.store(ctx)
}

// openReady is open for what only a device does.
func openReady(ctx context.Context, st *app.State) (*opened, error) {
	o, err := open(ctx, st)
	if err != nil {
		return nil, err
	}
	state, err := o.d.State(ctx)
	if err != nil {
		return nil, o.explain(err)
	}
	switch state.Standing {
	case e2ee.Ready:
		return o, nil
	case e2ee.NoIdentity:
		return nil, o.explain(e2ee.ErrNoIdentity)
	case e2ee.Elsewhere, e2ee.Revoked:
	}
	return nil, o.explain(e2ee.ErrNotDevice)
}

// locate opens the session, and tells what protects the secrets of this
// machine, without opening them.
func locate(ctx context.Context, st *app.State) (*opened, e2ee.Protection, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, e2ee.NoStore, err
	}
	o := &opened{st: st, ws: ws, r: refs.New(st, ws, c)}
	me, err := o.r.Member(ctx, refs.Me)
	if err != nil {
		return nil, e2ee.NoStore, err
	}
	if o.at, err = st.E2EELocation(ws, me.ID); err != nil {
		return nil, e2ee.NoStore, err
	}
	o.d = &e2ee.Device{Client: c, User: me.ID}
	protection, err := o.at.Protection()
	return o, protection, err
}

// store opens the secrets of this machine, made if there are none.
func (o *opened) store(ctx context.Context) error {
	if o.d.Store != nil {
		return nil
	}
	s, err := o.st.E2EEStore(ctx, o.at)
	o.d.Store = s
	return err
}

// explain says what to do about an error of the encryption, and gives the
// API's their exit codes.
func (o *opened) explain(err error) error {
	return private.Explain(o.st, o.ws, err)
}

// newPassword gets a new master password that meets the policy: from
// stdin with --stdin, else asked for, twice.
func (o *opened) newPassword(ctx context.Context, cmd *cli.Command) (string, error) {
	loc := o.st.Locale
	if cmd.Bool(flagStdin) {
		password, err := o.secret(ctx, cmd, "")
		if err != nil {
			return "", err
		}
		return password, o.explain(o.d.CheckPassword(ctx, password))
	}
	env, ok := o.st.Printer.Views()
	if !ok {
		return "", o.st.NeedStdin()
	}
	if err := o.st.Printer.Notice(loc.Get(
		"The master password opens the key backup when no device of mine is at hand. It never leaves this machine: nobody can recover it.",
	)); err != nil {
		return "", err
	}
	for {
		password, err := tui.Password(ctx, env, loc.Get("New master password"))
		if err != nil {
			return "", err
		}
		problem := o.d.CheckPassword(ctx, password)
		if problem != nil && !errors.Is(problem, e2ee.ErrWeakPassword) && !errors.Is(problem, e2ee.ErrCommonPassword) {
			return "", o.explain(problem)
		}
		if problem == nil {
			again, errAgain := tui.Password(ctx, env, loc.Get("The same master password again"))
			if errAgain != nil || again == password {
				return password, errAgain
			}
			problem = loc.Errorf("they are not the same")
		} else {
			problem = o.explain(problem)
		}
		if err = o.st.Printer.Notice(problem.Error()); err != nil {
			return "", err
		}
	}
}

// secret gets a secret there is already: from stdin with --stdin, else
// asked for as title.
func (o *opened) secret(ctx context.Context, cmd *cli.Command, title string) (string, error) {
	return o.st.Secret(ctx, cmd.Bool(flagStdin), title)
}

// people names the members of ids; those unknown keep their id.
func (o *opened) people(ctx context.Context, ids ...uuid.UUID) map[uuid.UUID]string {
	known, _ := o.r.MemberNames(ctx, nil, ids...) // Without names, ids show.
	names := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		if names[id] = known[id]; names[id] == "" {
			names[id] = id.String()
		}
	}
	return names
}

// stdinFlag reads the secret of a command from stdin.
func stdinFlag(usage string) cli.Flag {
	return &cli.BoolFlag{Name: flagStdin, Usage: usage}
}

// nameFlag names this machine among the user's devices.
func nameFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name:  flagName,
		Usage: st.Locale.Get("the `name` of this machine among my devices (default: bp on its host name)"),
	}
}

// nameOf is the name of --name, or one made from the machine's.
func nameOf(cmd *cli.Command) string {
	if name := strings.TrimSpace(cmd.String(flagName)); name != "" {
		return name
	}
	host, err := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	if err != nil || host == "" {
		return "bp"
	}
	name := []rune("bp on " + host)
	return string(name[:min(len(name), maxName)])
}

// noArgs refuses arguments a command doesn't take.
func noArgs(st *app.State, cmd *cli.Command) error {
	if cmd.Args().Len() > 0 {
		return app.UsageError{Err: st.Locale.Errorf("unexpected argument: %s", cmd.Args().First())}
	}
	return nil
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// trusted are the devices of an identity signed with its key.
func trusted(user uuid.UUID, id *api.E2eeIdentityOutput, d *api.E2eeDeviceOutput) bool {
	return e2ee.Trusted(id.SigningKey, user, d)
}
