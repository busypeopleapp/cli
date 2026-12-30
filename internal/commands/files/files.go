// Package files is bp files (f): the files of the workspace, listed, shown
// with a preview, uploaded and downloaded with their progress, and
// deleted.
package files

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp files.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "files",
		Aliases:     []string{"f"},
		Usage:       loc.Get("List, upload and download the files of the workspace"),
		Description: listDescription(st),
		Flags:       listFlags(st),
		Action:      func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			uploadCommand(st),
			downloadCommand(st),
			deleteCommand(st),
		},
	}, listCompletion(st))
}

// The flags of bp files.
const (
	flagName    = "name"
	flagType    = "type"
	flagPage    = "page"
	flagChat    = "chat"
	flagPending = "pending"
	flagOpen    = "open"
	flagOutput  = "output"
	flagVariant = "variant"
	flagWidth   = "width"
)

// opened is a session on the workspace, for transfers of any length.
type opened struct {
	ws *session.Workspace
	r  *refs.Resolver
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.TransferSession(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{ws: ws, r: refs.New(st, ws, c)}, nil
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// fileArg asks for the file of a command run without arguments.
func fileArg(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("File"), Required: true, Complete: refs.CompleteFiles(st)}
}

// columns are the labels of a list of files.
func columns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("ID"), loc.Get("NAME"), loc.Get("TYPE"), loc.Get("SIZE"), loc.Get("ADDED")}
}

// row is a file in a list, its id first.
func row(st *app.State, f *api.FilesFileOutput) []string {
	return []string{f.Id.String(), f.Name, f.MimeType, blocks.Size(st.Locale, f.Size), added(st.Locale, f)}
}

// added is when f was added, in local time.
func added(loc i18n.Locale, f *api.FilesFileOutput) string {
	return i18n.Moment(loc, f.CreatedAt.Local()) //nolint:gosmopolitan // Shown to the user, in their time.
}

// pageTries is how many times a file is added to a page others are saving.
const pageTries = 3
