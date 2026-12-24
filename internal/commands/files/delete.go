package files

import (
	"context"
	"errors"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Delete files for good"),
		ArgsUsage: loc.Get("<file...>"),
		Description: loc.Get(
			"There is no trash for files, and the pages showing one keep a broken picture or attachment. Asks first (--yes in scripts).",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runDelete(ctx, st, cmd) },
	}, complete.Spec{Rest: refs.CompleteFiles(st)})
}

func runDelete(ctx context.Context, st *app.State, cmd *cli.Command) error {
	args, err := st.Args(ctx, cmd, fileArg(st))
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	// Every file is found before the first is deleted.
	found := make([]*api.FilesFileOutput, len(args))
	for i, ref := range args {
		if found[i], err = o.r.File(ctx, ref); err != nil {
			return err
		}
	}
	for _, f := range found {
		if err = st.Confirm(ctx, deleteQuestion(st, f)); err != nil {
			return err
		}
		if err = o.delete(ctx, st, f); err != nil {
			return err
		}
		if err = st.Printer.Message(f, st.Locale.Get("file %s deleted", f.Name)); err != nil {
			return err
		}
	}
	return nil
}

func deleteQuestion(st *app.State, f *api.FilesFileOutput) string {
	return st.Locale.Get("Delete file %s for good? The pages showing it lose it.", f.Name)
}

// delete deletes f.
func (o *opened) delete(ctx context.Context, st *app.State, f *api.FilesFileOutput) error {
	_, err := o.r.Client().FilesIdDeleteWithResponse(ctx, f.Id,
		&api.FilesIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return nil
}

// hasStatus tells whether err is an answer of the API with this status.
func hasStatus(err error, status int) bool {
	e, ok := errors.AsType[*api.APIError](err)
	return ok && e.Status == status
}
