package files

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/download"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/upload"
)

// content is what to download of a file: itself, or one of its renditions.
type content struct {
	file *api.FilesFileOutput
	// variant is the rendition; nil for the file itself.
	variant *api.FilesVariantOutput
	name    string
	size    int64
}

// downloaded is a file downloaded, for the JSON modes.
type downloaded struct {
	api.FilesFileOutput

	Path string `json:"path"`
}

func downloadCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "download",
		Aliases:   []string{"dl"},
		Usage:     loc.Get("Download files"),
		ArgsUsage: loc.Get("<file...>"),
		Description: loc.Get(
			"To the current folder under their names, or to the file or folder of --output (- for stdout). A file already there is replaced once confirmed (--yes in scripts). --variant takes a smaller picture instead: see the renditions of bp f show.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name: flagOutput, Aliases: []string{"o"},
				Usage: loc.Get("writes to this `path`: a file, a folder, or - for stdout"),
			},
			&cli.StringFlag{Name: flagVariant, Usage: loc.Get("this `kind` of rendition instead: thumbnail or avatar")},
			&cli.Int64Flag{Name: flagWidth, Usage: loc.Get("the rendition this many `pixels` wide, else the widest")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runDownload(ctx, st, cmd) },
	}, complete.Spec{
		Rest:  refs.CompleteFiles(st),
		Flags: map[string]complete.Func{flagVariant: complete.Words(string(api.Thumbnail), string(api.Avatar))},
	})
}

func runDownload(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, fileArg(st))
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage(st, cmd)
	}
	out := cmd.String(flagOutput)
	if len(args) > 1 && out != "" && !download.IsDir(out) {
		return app.UsageError{Err: loc.Errorf("several files go to a folder: %s is not one", out)}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	for _, ref := range args {
		if err = o.download(ctx, st, cmd, ref); err != nil {
			return err
		}
	}
	return nil
}

// download downloads the file ref names, as the flags of cmd say.
func (o *opened) download(ctx context.Context, st *app.State, cmd *cli.Command, ref string) error {
	f, err := o.r.File(ctx, ref)
	if err != nil {
		return err
	}
	c := whole(f)
	if cmd.IsSet(flagVariant) || cmd.IsSet(flagWidth) {
		if c, err = rendition(st, f, cmd.String(flagVariant), cmd.Int64(flagWidth)); err != nil {
			return err
		}
	}
	out := cmd.String(flagOutput)
	if out == richtext.Stdin {
		return o.print(ctx, st, c)
	}
	path := download.Destination(out, c.name)
	if err = download.Replace(st, path, func(question string) error { return st.Confirm(ctx, question) }); err != nil {
		return err
	}
	if err = o.save(ctx, st, c, path); err != nil {
		return err
	}
	return st.Printer.Message(downloaded{FilesFileOutput: *f, Path: path},
		st.Locale.Get("%s downloaded to %s", f.Name, path))
}

// whole is f itself.
func whole(f *api.FilesFileOutput) content {
	return content{file: f, name: download.SafeName(f.Name), size: f.Size}
}

// rendition is the rendition of f of a kind (a thumbnail by default) and
// width, the widest when 0.
func rendition(st *app.State, f *api.FilesFileOutput, kind string, width int64) (content, error) {
	loc := st.Locale
	if kind == "" {
		kind = string(api.Thumbnail)
	}
	var best *api.FilesVariantOutput
	for i, v := range f.Variants {
		if v.Kind == kind && (v.Width == width || (width == 0 && (best == nil || v.Width > best.Width))) {
			best = &f.Variants[i]
		}
	}
	if best == nil {
		if len(f.Variants) == 0 {
			return content{}, exitcode.New(exitcode.NotFound, loc.Errorf("%s has no rendition", f.Name))
		}
		return content{}, exitcode.New(exitcode.NotFound,
			loc.Errorf("%s has no such rendition: it has %s", f.Name, renditions(f)))
	}
	name := download.SafeName(f.Name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if exts, err := mime.ExtensionsByType(best.MimeType); err == nil && len(exts) > 0 &&
		!slices.Contains(exts, strings.ToLower(ext)) {
		ext = "." + strings.TrimPrefix(best.MimeType, "image/")
	}
	return content{
		file: f, variant: best, size: best.Size,
		name: base + "-" + strings.ReplaceAll(renditions(&api.FilesFileOutput{
			Variants: []api.FilesVariantOutput{*best},
		}), " ", "-") + ext,
	}, nil
}

// get starts the download of c. The caller closes its body.
func (o *opened) get(ctx context.Context, st *app.State, c content) (io.ReadCloser, error) {
	var res *http.Response
	var err error
	if c.variant != nil {
		res, err = o.r.Client().FilesIdVariantsKindWidthGet(ctx, c.file.Id,
			api.FilesIdVariantsKindWidthGetParamsKind(c.variant.Kind),
			int32(min(c.variant.Width, 1<<30)),
			&api.FilesIdVariantsKindWidthGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	} else {
		res, err = o.r.Client().FilesIdContentGet(ctx, c.file.Id,
			&api.FilesIdContentGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	}
	if err != nil {
		if hasStatus(err, http.StatusConflict) {
			return nil, exitcode.New(exitcode.Conflict,
				st.Locale.Errorf("%s has no content yet: its upload didn't end", c.file.Name))
		}
		return nil, upload.Error(st, o.ws, c.file.Name, err)
	}
	if o.r.Private().Revealed(c.file.Id) == nil {
		return res.Body, nil
	}
	// Encrypted as a whole: nothing of it is good until all of it is there.
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, upload.Error(st, o.ws, c.file.Name, err)
	}
	if data, err = o.r.Private().Unseal(c.file.Id, data); err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// print writes c to stdout.
func (o *opened) print(ctx context.Context, st *app.State, c content) error {
	body, err := o.get(ctx, st, c)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if err = st.Printer.Stream(body); err != nil {
		return upload.Error(st, o.ws, c.file.Name, err)
	}
	return nil
}

// save downloads c to path, its progress shown.
func (o *opened) save(ctx context.Context, st *app.State, c content, path string) error {
	body, err := o.get(ctx, st, c)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	hash := ""
	if c.variant == nil && c.file.ContentHash != nil {
		hash = *c.file.ContentHash
	}
	return download.Save(st, download.File{Name: c.file.Name, Size: c.size, Hash: hash}, path, body,
		func(err error) error { return upload.Error(st, o.ws, c.file.Name, err) })
}
