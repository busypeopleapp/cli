package e2ee

import (
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/charmbracelet/colorprofile"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagNoBackup    = "no-backup"
	flagRecoveryKey = "recovery-key"
)

// made is what makes this machine a device tells.
type made struct {
	Device device `json:"device"`
	// RecoveryKey opens the backup just made; shown this once.
	RecoveryKey string `json:"recovery_key,omitempty"`
	// Withheld are the workspaces whose private chats can't be restored.
	Withheld []uuid.UUID `json:"withheld,omitempty"`
}

// listed is a device, as bp e2ee devices ls lists it.
type listed struct {
	device

	CreatedAt time.Time `json:"created_at"`
	// This is this machine, and Trusted a device signed by the identity.
	This    bool `json:"this"`
	Trusted bool `json:"trusted"`
}

func setupCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "setup",
		Usage: loc.Get("Set encryption up, this machine being my first device"),
		Description: loc.Get(
			"Makes my encryption identity, then the backup of its keys, opened by a master password I choose, or by the recovery key shown once.",
		),
		Flags: []cli.Flag{
			nameFlag(st),
			stdinFlag(loc.Get("reads the master password from the standard input")),
			&cli.BoolFlag{Name: flagNoBackup, Usage: loc.Get("makes no key backup")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.setUp(ctx, cmd)
		},
	}
}

func linkCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "link",
		Usage: loc.Get("Add this machine to my devices, approved from another one"),
		Description: loc.Get(
			"Shows a code to scan or paste on a device that is set up: in the apps, Settings, Encryption, Add a device; in bp, bp e2ee approve. Waits until it approves, 10 minutes at most.",
		),
		Flags: []cli.Flag{nameFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			link, err := o.d.StartLink(ctx)
			if err != nil {
				return o.explain(err)
			}
			if err = o.store(ctx); err != nil {
				return err
			}
			if err = showLink(st, link); err != nil {
				return err
			}
			err = link.Wait(ctx, nameOf(cmd), e2ee.LinkPoll)
			if errors.Is(err, e2ee.ErrPastKeys) {
				err = st.Printer.Notice(loc.Get(
					"The keys of the past messages could not be read from the backup: bp e2ee sync tries again."))
			}
			if err != nil {
				return o.explain(err)
			}
			return o.added(ctx, made{})
		},
	}
}

func approveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "approve",
		Usage:     loc.Get("Add another device to mine, from the code it shows"),
		ArgsUsage: loc.Get("<code>"),
		Description: loc.Get(
			"It will read my private chats: only approve a device I hold, that shows the same digits. --yes doesn't ask.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Code the new device shows"), Required: true})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := openReady(ctx, st)
			if err != nil {
				return err
			}
			request, err := o.d.ReadLink(ctx, args[0])
			if err != nil {
				return o.explain(err)
			}
			if err = st.Confirm(ctx, loc.Get(
				"Do I hold the new device, and does it show %s?", request.Fingerprint,
			)); err != nil {
				return err
			}
			if err = request.Approve(ctx); err != nil {
				return o.explain(err)
			}
			return st.Printer.Message(
				map[string]string{"fingerprint": request.Fingerprint},
				loc.Get("approved: the new device finishes by itself"),
			)
		},
	}
}

func restoreCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "restore",
		Usage: loc.Get("Add this machine to my devices from the key backup, without another one"),
		Description: loc.Get(
			"Asks for the master password, or for the recovery key with --recovery-key, and gets back the keys of the past messages. On a machine that is one of my devices already, only gets the keys back.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagRecoveryKey, Usage: loc.Get("opens the backup with the recovery key")},
			stdinFlag(loc.Get("reads the master password, or the recovery key, from the standard input")),
			nameFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.restore(ctx, cmd)
		},
	}
}

func devicesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "devices",
		Aliases: []string{"dev"},
		Usage:   loc.Get("My devices, which read my private chats"),
		Commands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   loc.Get("List my devices"),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if err := noArgs(st, cmd); err != nil {
						return err
					}
					return listDevices(ctx, st)
				},
			},
			complete.Set(&cli.Command{
				Name:      "remove",
				Aliases:   []string{"rm"},
				Usage:     loc.Get("Remove one of my devices: it no longer reads the new messages"),
				ArgsUsage: loc.Get("<device>"),
				Description: loc.Get(
					"A device is named by its name or its id. For one that was stolen, sign it out too: it keeps what it read already.",
				),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					args, err := st.Args(ctx, cmd,
						app.Field{Title: loc.Get("Device"), Required: true, Complete: completeDevices(st)})
					if err != nil {
						return err
					}
					if len(args) != 1 {
						return usage(st, cmd)
					}
					return removeDevice(ctx, st, args[0])
				},
			}, complete.Spec{Args: []complete.Func{completeDevices(st)}}),
		},
	}
}

func resetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "reset",
		Usage: loc.Get("Start again with a new identity, this machine being its only device"),
		Description: loc.Get(
			"The last resort, without a device nor the backup: my other devices are removed, and the people who verified me are told that my identity changed. Asks first (--yes in scripts).",
		),
		Flags: []cli.Flag{nameFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.reset(ctx, cmd)
		},
	}
}

// setUp makes this machine the first device of the user, and the backup.
// The master password is asked first: nothing is done without it.
func (o *opened) setUp(ctx context.Context, cmd *cli.Command) error {
	state, err := o.d.State(ctx)
	switch {
	case err != nil:
		return o.explain(err)
	case state.Standing == e2ee.Elsewhere:
		return o.explain(e2ee.ErrSetUpElsewhere)
	case state.Standing == e2ee.Ready:
		return o.explain(e2ee.ErrAlreadyDevice)
	}
	password := ""
	if !cmd.Bool(flagNoBackup) {
		switch _, _, errBackup := o.d.Backup(ctx); {
		case errors.Is(errBackup, e2ee.ErrNoBackup):
			if password, err = o.newPassword(ctx, cmd); err != nil {
				return err
			}
		case errBackup != nil:
			return o.explain(errBackup)
		default: // It stays: bp e2ee restore opens it.
		}
	}
	if err = o.store(ctx); err != nil {
		return err
	}
	if err = o.d.SetUp(ctx, nameOf(cmd)); err != nil {
		return o.explain(err)
	}
	var m made
	if password != "" {
		if m.RecoveryKey, err = o.d.SetUpBackup(ctx, password); m.RecoveryKey == "" && err != nil {
			return o.explain(err)
		}
	}
	return o.added(ctx, m)
}

func (o *opened) restore(ctx context.Context, cmd *cli.Command) error {
	loc := o.st.Locale
	state, err := o.d.State(ctx)
	if err != nil {
		return o.explain(err)
	}
	if state.Standing == e2ee.NoIdentity {
		return o.explain(e2ee.ErrNoIdentity)
	}
	if _, _, err = o.d.Backup(ctx); err != nil {
		return o.explain(err)
	}
	var secret e2ee.Secret
	if cmd.Bool(flagRecoveryKey) {
		secret.Recovery, err = o.secret(ctx, cmd, loc.Get("Recovery key"))
		if secret.Recovery == "" && err == nil {
			err = o.explain(e2ee.ErrRecoveryKey)
		}
	} else {
		secret.Password, err = o.secret(ctx, cmd, loc.Get("Master password"))
	}
	if err != nil {
		return err
	}
	if err = o.store(ctx); err != nil {
		return err
	}
	var m made
	if state.Standing == e2ee.Ready {
		m.Withheld, err = o.d.OpenBackup(ctx, secret)
	} else {
		m.Withheld, err = o.d.Restore(ctx, secret, nameOf(cmd))
	}
	if err != nil {
		return o.explain(err)
	}
	return o.added(ctx, m)
}

func (o *opened) reset(ctx context.Context, cmd *cli.Command) error {
	loc := o.st.Locale
	state, err := o.d.State(ctx)
	if err != nil {
		return o.explain(err)
	}
	if state.Standing == e2ee.NoIdentity {
		return o.explain(e2ee.ErrNoIdentity)
	}
	n := len(state.Identity.Devices)
	if err = o.st.Confirm(ctx, loc.GetN(
		"Make a new identity? My %d device is removed, and everyone who verified me has to do it again.",
		"Make a new identity? My %d devices are removed, and everyone who verified me has to do it again.", n, n,
	)); err != nil {
		return err
	}
	if err = o.store(ctx); err != nil {
		return err
	}
	if err = o.d.Reset(ctx, nameOf(cmd)); err != nil {
		return o.explain(err)
	}
	// The backup holds the former identity: this machine adds the new one
	// when it has its key.
	switch _, err = o.d.BackUp(ctx); {
	case errors.Is(err, e2ee.ErrNoBackup):
		err = o.st.Printer.Notice(loc.Get("There is no key backup: bp e2ee backup setup makes it."))
	case errors.Is(err, e2ee.ErrBackupLocked):
		err = o.st.Printer.Notice(loc.Get(
			"The key backup still holds my former identity: open it with bp e2ee restore, then run bp e2ee sync; or, without its master password, replace it with bp e2ee backup rm and bp e2ee backup setup.",
		))
	}
	if err != nil {
		return o.explain(err)
	}
	return o.added(ctx, made{})
}

// added tells that this machine is a device.
func (o *opened) added(ctx context.Context, m made) error {
	loc := o.st.Locale
	state, err := o.d.State(ctx)
	if err != nil {
		return o.explain(err)
	}
	m.Device = device{ID: state.ID, Name: state.Name}
	if n := len(m.Withheld); n > 0 {
		if err = o.st.Printer.Notice(loc.GetN(
			"%d workspace doesn't let its private chats be restored: their past messages stay unreadable here.",
			"%d workspaces don't let their private chats be restored: their past messages stay unreadable here.", n, n,
		)); err != nil {
			return err
		}
	}
	text := loc.Get("this machine is one of my devices: %s", state.Name)
	if m.RecoveryKey == "" {
		return o.st.Printer.Message(m, text)
	}
	return o.showRecoveryKey(m, text, m.RecoveryKey)
}

// showRecoveryKey tells what was done, then the recovery key, alone on
// stdout.
func (o *opened) showRecoveryKey(raw any, text, key string) error {
	if o.st.Printer.Mode() == output.Interactive || o.st.Printer.Mode() == output.Plain {
		if err := o.st.Printer.Message(nil, text); err != nil {
			return err
		}
		if err := o.st.Printer.Notice(o.st.Locale.Get(
			"My recovery key opens the key backup without the master password. Keep it somewhere safe: it is shown only now.",
		)); err != nil {
			return err
		}
	}
	return o.st.Printer.Value(raw, key)
}

// showLink shows what the other device needs, on stderr.
func showLink(st *app.State, link *e2ee.Link) error {
	loc := st.Locale
	lines := []string{
		loc.Get(
			"On a device that is set up: in the apps, Settings, Encryption, Add a device; in bp, bp e2ee approve <code>.",
		),
		"",
	}
	if env, ok := st.Printer.Views(); ok && env.Profile >= colorprofile.ANSI {
		if drawn := tui.QR(link.Code, env.Width); drawn != "" {
			lines = append(lines, drawn)
		}
	}
	lines = append(lines,
		loc.Get("Code: %s", link.Code),
		loc.Get("Approve only if it shows these digits: %s", link.Fingerprint),
		loc.Get("Waiting for the approval, until %s.", conversation.Moment(loc, link.ExpiresAt)),
	)
	return st.Printer.Notice(strings.Join(lines, "\n"))
}

func listDevices(ctx context.Context, st *app.State) error {
	loc := st.Locale
	o, err := openForReading(ctx, st)
	if err != nil {
		return err
	}
	state, err := o.d.State(ctx)
	if err != nil {
		return o.explain(err)
	}
	w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("ADDED"), loc.Get("NOTE")).
		Empty(loc.Get("Encryption is not set up: bp e2ee setup."))
	for _, d := range o.devices(state) {
		note := ""
		switch {
		case !d.Trusted:
			note = loc.Get("not signed by my identity: ignored")
		case d.This:
			note = loc.Get("this machine")
		}
		if err = w.Add(d, d.ID.String(), d.Name, conversation.Moment(loc, d.CreatedAt), note); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

func removeDevice(ctx context.Context, st *app.State, ref string) error {
	loc := st.Locale
	o, err := openForReading(ctx, st)
	if err != nil {
		return err
	}
	state, err := o.d.State(ctx)
	if err != nil {
		return o.explain(err)
	}
	var found []listed
	for _, d := range o.devices(state) {
		if d.ID.String() == strings.ToLower(ref) || strings.EqualFold(d.Name, ref) {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 0:
		return exitcode.New(exitcode.NotFound, loc.Errorf("no device %s: see bp e2ee devices ls", ref))
	case 1:
	default:
		return app.UsageError{
			Err: loc.Errorf("several devices are named %s: give the id of one, from bp e2ee devices ls", ref),
		}
	}
	d := found[0]
	question := loc.Get("Remove %s? It no longer reads the new messages of my private chats.", d.Name)
	if d.This {
		question = loc.Get("Remove this machine, %s? It no longer reads the new messages of my private chats.", d.Name)
	}
	if err = st.Confirm(ctx, question); err != nil {
		return err
	}
	if err = o.d.Revoke(ctx, d.ID); err != nil {
		return o.explain(err)
	}
	return st.Printer.Message(d.device, loc.Get("%s is no longer one of my devices", d.Name))
}

// openForReading is open, without asking for a passphrase: a store that is
// locked is left so, and this machine doesn't show as a device.
func openForReading(ctx context.Context, st *app.State) (*opened, error) {
	o, protection, err := locate(ctx, st)
	if err != nil {
		return nil, err
	}
	if protection == e2ee.NoStore || o.locked(protection) {
		return o, nil
	}
	return o, o.store(ctx)
}

// locked tells whether opening the store would ask for its passphrase.
func (o *opened) locked(protection e2ee.Protection) bool {
	return protection == e2ee.Passphrase && !o.at.Unlocked() && o.st.Getenv(app.EnvPassphrase) == ""
}

// devices are the devices of the user, as the server lists them.
func (o *opened) devices(state e2ee.State) []listed {
	if state.Identity == nil {
		return nil
	}
	list := make([]listed, 0, len(state.Identity.Devices))
	for i := range state.Identity.Devices {
		d := &state.Identity.Devices[i]
		list = append(list, listed{
			ID: d.Id, Name: d.Name, CreatedAt: d.CreatedAt,
			This: state.ID == d.Id, Trusted: trusted(o.d.User, state.Identity, d),
		})
	}
	return list
}

// completeDevices completes the devices of the user.
func completeDevices(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "e2ee-devices" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			res, err := r.Client().E2eeIdentityGetWithResponse(ctx)
			if errors.Is(err, api.ErrNotFound) {
				return nil, nil
			}
			if err != nil {
				return nil, err //nolint:wrapcheck // Completion says nothing of errors.
			}
			var values []complete.Value
			for _, d := range res.JSON200.Devices {
				values = append(values, refs.Named(d.Id, d.Name,
					st.Locale.Get("added on %s", conversation.Moment(st.Locale, d.CreatedAt))))
			}
			return values, nil
		})
}
