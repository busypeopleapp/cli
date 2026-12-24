package files

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/upload"
)

func uploadCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "upload",
		Aliases:   []string{"up"},
		Usage:     loc.Get("Upload files to the workspace"),
		ArgsUsage: loc.Get("[path...]"),
		Description: loc.Get(
			"Data piped to it is uploaded too (echo test | bp files upload), named by --name; among paths, - is stdin. Every member of the workspace can read the files. --page adds them at the end of a page, saved as a new version: pictures are shown, other files attached. Prints the files, their ids alone with --quiet.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagPage, Usage: loc.Get("adds them at the end of this `page`")},
			&cli.StringFlag{Name: flagName, Usage: loc.Get("uploads the file, or stdin, under this `name`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runUpload(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{flagPage: refs.CompletePages(st)}})
}

func runUpload(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() == 0 && richtext.Piped(st.Stdin) {
		return uploadAll(ctx, st, cmd, []string{richtext.Stdin})
	}
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Path of the file"), Required: true, Path: true},
		app.Field{Title: loc.Get("Page to add it to (optional)"), Flag: flagPage, Complete: refs.CompletePages(st)},
	)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage(st, cmd)
	}
	return uploadAll(ctx, st, cmd, args)
}

// uploadAll uploads the files at paths, - for stdin.
func uploadAll(ctx context.Context, st *app.State, cmd *cli.Command, paths []string) error {
	loc := st.Locale
	locals, clean, err := upload.Read(ctx, st, paths, cmd.String(flagName))
	defer clean()
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	var page *api.DocumentsDocumentDetailsOutput
	if ref := cmd.String(flagPage); ref != "" {
		if page, err = o.r.Page(ctx, ref); err != nil {
			return err
		}
	}
	w := st.Printer.List(columns(st)...)
	var sent []*api.FilesFileOutput
	var failed error
	for i, l := range locals {
		label := loc.Get("Uploading %s", l.Name)
		if len(locals) > 1 {
			label = loc.Get("Uploading %s (%d of %d)", l.Name, i+1, len(locals))
		}
		f, errUpload := upload.Send(ctx, st, o.ws, o.r, l, nil, label)
		if errUpload != nil {
			failed = errUpload
			break
		}
		sent = append(sent, f)
		if err = w.Add(f, row(st, f)...); err != nil {
			return err
		}
	}
	// Those uploaded before a failure are listed, and added to the page.
	if err = w.Close(ctx); err != nil {
		return errors.Join(failed, err)
	}
	if page == nil || len(sent) == 0 {
		return failed
	}
	version, err := o.addToPage(ctx, page.Id, sent)
	if err != nil {
		return errors.Join(failed, err)
	}
	return errors.Join(failed, st.Printer.Message(nil, loc.GetN(
		"%d file added to page %s (version %d)", "%d files added to page %s (version %d)",
		len(sent), len(sent), page.Name, version,
	)))
}

// addToPage saves the page id with files at its end, on its latest
// version, and returns the new version's number. A version saved meanwhile
// is read again.
func (o *opened) addToPage(ctx context.Context, id uuid.UUID, files []*api.FilesFileOutput) (int64, error) {
	for try := 1; ; try++ {
		current, err := o.r.PageMarkdown(ctx, id)
		if err != nil {
			return 0, err
		}
		var b strings.Builder
		if text := strings.TrimRight(current.Markdown, "\n"); text != "" {
			b.WriteString(text)
			b.WriteString("\n\n")
		}
		for _, f := range files {
			b.WriteString(refs.FileMarkdown(f))
			b.WriteString("\n\n")
		}
		version, err := o.r.SavePage(ctx, id, b.String(), current.Version)
		if err == nil || try == pageTries || !hasCode(err, exitcode.Conflict) {
			return version, err
		}
	}
}
