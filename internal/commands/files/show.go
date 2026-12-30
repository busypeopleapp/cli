package files

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/download"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

// openable are the extensions of the files bp opens on this computer:
// documents, pictures, sounds and videos. The OS would run a program or a
// script it is given, and anyone in the workspace may have uploaded it.
var openable = []string{
	".avif", ".bmp", ".gif", ".heic", ".jpeg", ".jpg", ".png", ".tif", ".tiff", ".webp",
	".aac", ".flac", ".m4a", ".mp3", ".oga", ".ogg", ".opus", ".wav",
	".avi", ".m4v", ".mkv", ".mov", ".mp4", ".mpeg", ".mpg", ".ogv", ".webm",
	".csv", ".docx", ".epub", ".json", ".log", ".md", ".odp", ".ods", ".odt", ".pdf", ".pptx", ".rtf",
	".tsv", ".txt", ".xlsx", ".yaml", ".yml",
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show a file, with a preview of a picture"),
		ArgsUsage: loc.Get("<file>"),
		Description: loc.Get(
			"A file is named by its id, its name when only one has it, or its link in a page's Markdown. --open downloads it to the cache and opens it on this computer: documents, pictures, sounds and videos only, since a program would run.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    flagOpen,
				Aliases: []string{"o"},
				Usage:   loc.Get("opens it in its app on this computer"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, fileArg(st))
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
			f, err := o.r.File(ctx, args[0])
			if err != nil {
				return err
			}
			if cmd.Bool(flagOpen) {
				if err = o.openFile(ctx, st, f); err != nil {
					return err
				}
				return st.Printer.Message(f, loc.Get("%s opened", f.Name))
			}
			if err = st.Printer.Object(f, fields(st, f)); err != nil {
				return err
			}
			if st.Printer.Mode() != output.Interactive || !refs.IsPicture(f.MimeType) {
				return nil
			}
			return st.Printer.MarkdownPictures(ctx, nil, refs.FileMarkdown(f),
				[]string{refs.ShortFilePrefix}, o.r.Picture)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteFiles(st)}})
}

// fields are the details of f.
func fields(st *app.State, f *api.FilesFileOutput) []output.Field {
	loc := st.Locale
	list := []output.Field{
		{Label: loc.Get("ID"), Value: f.Id.String()},
		{Label: loc.Get("Name"), Value: f.Name},
		{Label: loc.Get("Type"), Value: f.MimeType},
		{Label: loc.Get("Size"), Value: blocks.Size(loc, f.Size)},
	}
	if f.Width != nil && f.Height != nil {
		list = append(list, output.Field{Label: loc.Get("Pixels"), Value: fmt.Sprintf("%d × %d", *f.Width, *f.Height)})
	}
	if f.Status != string(api.FilesGetParamsStatusReady) {
		list = append(list, output.Field{Label: loc.Get("Status"), Value: loc.Get("not uploaded yet")})
	}
	list = append(list, output.Field{Label: loc.Get("Added"), Value: added(loc, f)})
	if len(f.Variants) > 0 {
		list = append(list, output.Field{Label: loc.Get("Renditions"), Value: renditions(f)})
	}
	return append(list, output.Field{Label: "Markdown", Value: refs.FileMarkdown(f)})
}

// renditions are the kinds and widths --variant and --width take:
// thumbnail 200, 400.
func renditions(f *api.FilesFileOutput) string {
	var kinds []string
	widths := map[string][]string{}
	for _, v := range f.Variants {
		if !slices.Contains(kinds, v.Kind) {
			kinds = append(kinds, v.Kind)
		}
		widths[v.Kind] = append(widths[v.Kind], strconv.FormatInt(v.Width, 10))
	}
	for i, kind := range kinds {
		kinds[i] = kind + " " + strings.Join(widths[kind], ", ")
	}
	return strings.Join(kinds, "; ")
}

// openFile opens f in its app on this computer, from the cache folder
// (files/<id>/): a file's content never changes.
func (o *opened) openFile(ctx context.Context, st *app.State, f *api.FilesFileOutput) error {
	loc := st.Locale
	name := download.SafeName(f.Name)
	if !slices.Contains(openable, strings.ToLower(filepath.Ext(name))) {
		return loc.Errorf(
			"%s isn't opened from bp, only documents, pictures, sounds and videos are: download it with bp f download %s",
			f.Name,
			f.Id,
		)
	}
	if st.OpenFile == nil {
		return loc.Errorf("nothing opens files on this computer")
	}
	cache, err := config.CacheDir(st.Getenv)
	if err != nil {
		return loc.Errorf("no cache folder to download %s to: %v", f.Name, err)
	}
	dir := filepath.Join(cache, "files", f.Id.String())
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return loc.Errorf("can't write to %s: %v", dir, err)
	}
	path := filepath.Join(dir, name)
	if info, errStat := os.Stat(path); errStat != nil || info.Size() != f.Size {
		if err = o.save(ctx, st, whole(f), path); err != nil {
			return err
		}
	}
	if err = st.OpenFile(path); err != nil {
		return loc.Errorf("can't open %s: %v", path, err)
	}
	return nil
}
