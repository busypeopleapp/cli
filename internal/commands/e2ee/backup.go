package e2ee

import (
	"context"
	"errors"
	"time"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/output"
)

// backup is the key backup, as bp shows it.
type backup struct {
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	SizeBytes int64     `json:"size_bytes"`
	// Here is whether this machine has its key, so keeps it up to date.
	Here bool `json:"here"`
}

// recovery is a new recovery key.
type recovery struct {
	RecoveryKey string `json:"recovery_key"`
}

func backupCommand(st *app.State) *cli.Command {
	loc := st.Locale
	stdin := stdinFlag(loc.Get("reads the master password from the standard input"))
	return &cli.Command{
		Name:  "backup",
		Usage: loc.Get("The backup of my keys, to read my private chats again without any of my devices"),
		Description: loc.Get(
			"The server keeps it encrypted: only the master password or the recovery key open it, and it never gets them.",
		),
		Commands: []*cli.Command{
			backupAction(st, &cli.Command{
				Name:    "status",
				Aliases: []string{"st"},
				Usage:   loc.Get("Show the key backup"),
			}, openForReading, showBackup),
			backupAction(st, &cli.Command{
				Name:  "setup",
				Usage: loc.Get("Make the key backup: choose a master password, get a recovery key"),
				Flags: []cli.Flag{stdin},
			}, openReady, makeBackup),
			backupAction(st, &cli.Command{
				Name:  "password",
				Usage: loc.Get("Change the master password"),
				Flags: []cli.Flag{stdinFlag(loc.Get("reads the new master password from the standard input"))},
			}, openReady, changePassword),
			backupAction(st, &cli.Command{
				Name:  "recovery-key",
				Usage: loc.Get("Replace the recovery key: the former one no longer opens the backup"),
				Description: loc.Get(
					"Asks for the master password, which stays the same, reads the whole backup, then sends it again.",
				),
				Flags: []cli.Flag{stdin},
			}, openReady, replaceRecoveryKey),
			backupAction(st, &cli.Command{
				Name:    "remove",
				Aliases: []string{"rm"},
				Usage:   loc.Get("Delete the key backup"),
			}, openForReading, removeBackup),
		},
	}
}

// backupAction gives cmd, which takes no argument, what to run once open
// opened this machine.
func backupAction(
	st *app.State, cmd *cli.Command,
	open func(context.Context, *app.State) (*opened, error),
	run func(ctx context.Context, cmd *cli.Command, o *opened) error,
) *cli.Command {
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		if err := noArgs(st, cmd); err != nil {
			return err
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		return run(ctx, cmd, o)
	}
	return cmd
}

func showBackup(ctx context.Context, _ *cli.Command, o *opened) error {
	loc := o.st.Locale
	b, err := o.backup(ctx)
	if err != nil {
		return o.explain(err)
	}
	here := loc.Get("no: open it with bp e2ee restore")
	if b.Here {
		here = loc.Get("yes")
	}
	return o.st.Printer.Object(b, []output.Field{
		{Label: loc.Get("Made"), Value: conversation.Moment(loc, b.CreatedAt)},
		{Label: loc.Get("Changed"), Value: conversation.Moment(loc, b.UpdatedAt)},
		{Label: loc.Get("Kept up to date by this machine"), Value: here},
	})
}

func makeBackup(ctx context.Context, cmd *cli.Command, o *opened) error {
	switch _, _, err := o.d.Backup(ctx); {
	case err == nil:
		return o.explain(e2ee.ErrBackupExists)
	case !errors.Is(err, e2ee.ErrNoBackup):
		return o.explain(err)
	}
	password, err := o.newPassword(ctx, cmd)
	if err != nil {
		return err
	}
	key, err := o.d.SetUpBackup(ctx, password)
	return o.newKey(key, err, o.st.Locale.Get("the key backup is made"))
}

func changePassword(ctx context.Context, cmd *cli.Command, o *opened) error {
	if err := o.needBackup(ctx); err != nil {
		return err
	}
	password, err := o.newPassword(ctx, cmd)
	if err != nil {
		return err
	}
	if err = o.d.ChangePassword(ctx, password); err != nil {
		return o.explain(err)
	}
	return o.st.Printer.Message(nil, o.st.Locale.Get("the master password is changed"))
}

func replaceRecoveryKey(ctx context.Context, cmd *cli.Command, o *opened) error {
	if err := o.needBackup(ctx); err != nil {
		return err
	}
	password, err := o.secret(ctx, cmd, o.st.Locale.Get("Master password"))
	if err != nil {
		return err
	}
	key, err := o.d.NewRecoveryKey(ctx, password)
	return o.newKey(key, err, o.st.Locale.Get("the recovery key is replaced"))
}

func removeBackup(ctx context.Context, _ *cli.Command, o *opened) error {
	loc := o.st.Locale
	if _, _, err := o.d.Backup(ctx); err != nil {
		return o.explain(err)
	}
	if err := o.st.Confirm(ctx, loc.Get(
		"Delete the key backup? Without any of my devices, my private chats could no longer be read.",
	)); err != nil {
		return err
	}
	if err := o.d.RemoveBackup(ctx); err != nil {
		return o.explain(err)
	}
	return o.st.Printer.Message(nil, loc.Get("the key backup is deleted"))
}

// backup reads the key backup: ErrNoBackup.
func (o *opened) backup(ctx context.Context) (*backup, error) {
	b, here, err := o.d.Backup(ctx)
	if err != nil {
		return nil, err
	}
	return &backup{
		Version: b.Version, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt, SizeBytes: b.SizeBytes, Here: here,
	}, nil
}

// needBackup fails before anything is asked when this machine can't change
// the backup.
func (o *opened) needBackup(ctx context.Context) error {
	_, here, err := o.d.Backup(ctx)
	if err == nil && !here {
		err = e2ee.ErrBackupLocked
	}
	return o.explain(err)
}

// newKey shows a new recovery key: even when err came after the server
// took it, since it is the only time.
func (o *opened) newKey(key string, err error, text string) error {
	if key == "" {
		return o.explain(err)
	}
	if errShow := o.showRecoveryKey(recovery{RecoveryKey: key}, text, key); errShow != nil {
		return errShow
	}
	return o.explain(err)
}
