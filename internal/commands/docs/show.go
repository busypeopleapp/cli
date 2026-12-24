package docs

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// The export formats, as --format takes them.
const (
	formatMarkdown = "md"
	formatHTML     = "html"
	formatPDF      = "pdf"
	formatDocx     = "docx"
)

// exportFormats are the formats of the API, by --format.
var exportFormats = map[string]api.DocumentsDocumentIdExportGetParamsFormat{
	formatMarkdown: api.DocumentsDocumentIdExportGetParamsFormatMarkdown,
	formatHTML:     api.DocumentsDocumentIdExportGetParamsFormatHtml,
	formatPDF:      api.DocumentsDocumentIdExportGetParamsFormatPdf,
	formatDocx:     api.DocumentsDocumentIdExportGetParamsFormatDocx,
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Aliases:   []string{"cat"},
		Usage:     loc.Get("Show a page"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"Rendered in the interactive mode, with its pictures; in plain text its Markdown, links named and widgets as text; as it is with --raw in every mode. When it opens in the reader, e edits it; tab goes to a diagram or formula, which enter then edits alone, in your editor when one is set.",
		),
		Flags: []cli.Flag{
			&cli.Int64Flag{Name: flagVersion, Aliases: []string{"V"}, Usage: loc.Get("shows this version `number`")},
			&cli.BoolFlag{Name: flagRaw, Usage: loc.Get("prints its Markdown as it is")},
			refs.WebFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(
				ctx,
				cmd,
				app.Field{Title: loc.Get("Page"), Required: true, Complete: refs.CompletePages(st)},
			)
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			page, err := o.r.Page(ctx, args[0])
			if err != nil {
				return err
			}
			if cmd.Bool(refs.FlagWeb) {
				return refs.Browse(st, o.r.PageLink(page.Id), false)
			}
			var text refs.PageText
			if cmd.IsSet(flagVersion) {
				text, err = o.r.PageVersion(ctx, page.Id, cmd.Int64(flagVersion))
			} else {
				text, err = o.r.PageMarkdown(ctx, page.Id)
			}
			if err != nil {
				return err
			}
			var edit *output.Edit
			if !cmd.IsSet(flagVersion) {
				edit = o.editPage(st, page, text.Markdown)
			}
			return o.printPage(ctx, st, page, text, cmd.Bool(flagRaw), edit)
		},
	}, pageArgs(st))
}

func exportCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "export",
		Usage:     loc.Get("Export a page to Markdown, HTML, PDF or Word"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"Written to stdout, or to the file of --output. PDF and Word go to a file when stdout is a terminal.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name: flagFormat, Aliases: []string{"f"}, Value: formatMarkdown,
				Usage: loc.Get("the `format`: md, html, pdf or docx"),
			},
			&cli.StringFlag{Name: flagOutput, Aliases: []string{"o"}, Usage: loc.Get("writes it to this `file`")},
			&cli.BoolFlag{Name: "toc", Usage: loc.Get("starts with a table of contents (html, pdf, docx)")},
			&cli.BoolFlag{Name: "comments", Usage: loc.Get("adds the comment threads as endnotes (html, pdf, docx)")},
			&cli.StringFlag{Name: "paper", Usage: loc.Get("the `size` of a PDF's paper: a4 or letter")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runExport(ctx, st, cmd)
		},
	}, complete.Spec{
		Args: []complete.Func{refs.CompletePages(st)},
		Flags: map[string]complete.Func{
			flagFormat: complete.Static(
				complete.Value{Value: formatMarkdown, Description: "Markdown"},
				complete.Value{Value: formatHTML, Description: "HTML"},
				complete.Value{Value: formatPDF, Description: "PDF"},
				complete.Value{Value: formatDocx, Description: "Word"},
			),
			"paper": complete.Static(complete.Value{Value: "a4"}, complete.Value{Value: "letter"}),
		},
	})
}

// runExport is bp d export.
func runExport(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 1 {
		return usage(st, cmd)
	}
	format, ok := exportFormats[cmd.String(flagFormat)]
	if !ok {
		return app.UsageError{Err: loc.Errorf("--format takes md, html, pdf or docx")}
	}
	name := cmd.String(flagOutput)
	binary := format == api.DocumentsDocumentIdExportGetParamsFormatPdf ||
		format == api.DocumentsDocumentIdExportGetParamsFormatDocx
	if name == "" && binary && st.Printer.Mode() == output.Interactive {
		return app.UsageError{Err: loc.Errorf("give the file to write it to with --output")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	page, err := o.r.Page(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	params := api.DocumentsDocumentIdExportGetParams{XBusypeopleWorkspace: o.r.Workspace(), Format: format}
	if cmd.IsSet("toc") {
		params.Toc = new(cmd.Bool("toc"))
	}
	if cmd.IsSet("comments") {
		params.Comments = new(cmd.Bool("comments"))
	}
	if cmd.IsSet("paper") {
		params.Paper = new(api.DocumentsDocumentIdExportGetParamsPaper(cmd.String("paper")))
	}
	res, err := o.r.Client().DocumentsDocumentIdExportGetWithResponse(ctx, page.Id, &params)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	if name == "" || name == "-" {
		return st.Printer.Bytes(res.Body)
	}
	if err = os.WriteFile(filepath.Clean(name), res.Body, 0o600); err != nil {
		return loc.Errorf("failed to write %s: %s", name, err)
	}
	return st.Printer.Message(nil, loc.Get("page %s exported to %s", page.Name, name))
}

// withNewline is text ending with a newline.
func withNewline(text string) string {
	if strings.HasSuffix(text, "\n") {
		return text
	}
	return text + "\n"
}

// printPage prints text, a version of page: its Markdown as it is when
// raw, rendered with its pictures otherwise, edited by the reader with edit.
func (o *opened) printPage(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	text refs.PageText,
	raw bool,
	edit *output.Edit,
) error {
	if raw {
		return st.Printer.Bytes([]byte(withNewline(text.Markdown)))
	}
	details := pageDetails{
		DocumentsDocumentDetailsOutput: *page,
		Path:                           o.r.PagePath(ctx, page),
		Version:                        text.Version,
		Markdown:                       text.Markdown,
	}
	return st.Printer.EditableMarkdown(ctx, details, text.Markdown, refs.PicturePrefixes, o.r.Picture, edit)
}

// editPage is how the reader edits page, shown from its Markdown shown: the
// latest one is changed, then saved as a new version on the one it read.
func (o *opened) editPage(st *app.State, page *api.DocumentsDocumentDetailsOutput, shown string) *output.Edit {
	return &output.Edit{
		Source:      shown,
		Editor:      func(ctx context.Context, md string) (string, error) { return richtext.Edit(ctx, st, md) },
		BlockEditor: richtext.BlockEditor(st),
		Change: func(ctx context.Context, change func(string) (string, error)) (output.Edited, error) {
			current, err := o.r.PageMarkdown(ctx, page.Id)
			if err != nil {
				return output.Edited{}, err
			}
			text, err := change(current.Markdown)
			if err != nil || strings.TrimSpace(text) == strings.TrimSpace(current.Markdown) {
				return output.Edited{}, err
			}
			if _, err = o.r.SavePage(ctx, page.Id, text, current.Version); err != nil {
				return output.Edited{}, err
			}
			return output.Edited{Shown: text, Source: text}, nil
		},
	}
}
