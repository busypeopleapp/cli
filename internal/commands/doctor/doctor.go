// Package doctor is bp doctor: it checks bp's setup and tells how to fix
// what is wrong. It runs even when config.toml is wrong, to say so.
package doctor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/editor"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/version"
)

// Command returns bp doctor.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return app.Lenient(&cli.Command{
		Name:  "doctor",
		Usage: loc.Get("Check the setup of bp: config, sessions, servers, completion, terminal, editor"),
		Description: loc.Get(
			"Checks the setup of bp and says how to fix what is wrong. It exits with 1 when a check fails; warnings don't change the exit code.",
		),
		Action: func(ctx context.Context, _ *cli.Command) error {
			return run(ctx, st)
		},
	})
}

func run(ctx context.Context, st *app.State) error {
	loc := st.Locale
	d := &doctor{st: st, loc: loc}
	groups := []output.CheckGroup{
		{Title: "bp", Checks: []output.Check{d.version()}},
		{Title: loc.Get("Configuration"), Checks: []output.Check{d.configFolder(), d.configFile(), d.cacheFolder()}},
	}
	groups = append(groups, d.remote(ctx)...)
	groups = append(groups, []output.CheckGroup{
		{Title: loc.Get("Completion"), Checks: []output.Check{d.completion(ctx)}},
		{Title: loc.Get("Terminal"), Checks: []output.Check{d.output(), d.colors(), d.size(), d.images(ctx)}},
		{Title: loc.Get("Tools"), Checks: []output.Check{d.editor(), d.pager(), d.skill()}},
	}...)
	columns := [4]string{loc.Get("CHECK"), loc.Get("STATUS"), loc.Get("DETAIL"), loc.Get("HINT")}
	if err := st.Printer.Checks(ctx, columns, groups); err != nil {
		return err
	}
	for _, g := range groups {
		for _, c := range g.Checks {
			if c.Status == output.CheckError {
				return exitcode.New(exitcode.Failure, loc.Errorf("some checks failed"))
			}
		}
	}
	return nil
}

type doctor struct {
	st  *app.State
	loc i18n.Locale
}

func (d *doctor) version() output.Check {
	detail := version.Full() + ", " + runtime.Version() + ", " + runtime.GOOS + "/" + runtime.GOARCH
	return output.Check{ID: "bp.version", Status: output.CheckOK, Label: d.loc.Get("Version"), Detail: detail}
}

func (d *doctor) configFolder() output.Check {
	c := output.Check{ID: "config.folder", Label: d.loc.Get("Config folder"), Status: output.CheckOK}
	dir := d.st.ConfigDir
	info, err := os.Stat(dir)
	switch {
	case os.IsNotExist(err):
		c.Detail = d.loc.Get("%s (not created yet)", dir)
	case err != nil:
		c.Status, c.Detail = output.CheckError, err.Error()
	case !info.IsDir():
		c.Status, c.Detail = output.CheckError, d.loc.Get("%s is not a folder", dir)
	case runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0:
		c.Status = output.CheckWarning
		c.Detail = d.loc.Get("%s can be read by other users: it holds your sessions", dir)
		c.Hint = d.loc.Get("run: chmod 700 %s", dir)
	default:
		c.Detail = dir
	}
	return c
}

func (d *doctor) configFile() output.Check {
	c := output.Check{ID: "config.file", Label: config.FileName, Status: output.CheckOK}
	path := filepath.Join(d.st.ConfigDir, config.FileName)
	_, statErr := os.Stat(path)
	switch {
	case d.st.ConfigErr != nil:
		c.Status, c.Detail = output.CheckError, d.st.ConfigErr.Error()
		c.Hint = d.loc.Get("fix or remove %s; bp uses its defaults meanwhile, and only bp doctor runs", path)
	case os.IsNotExist(statErr):
		c.Detail = d.loc.Get("none: the defaults")
	default:
		c.Detail = path
		if v := d.st.Getenv("BP_IMAGES"); v != "" {
			if _, err := images.ParseProtocol(v); err != nil {
				c.Status = output.CheckError
				c.Detail = d.loc.Get("BP_IMAGES is %q: it must be kitty, iterm, sixel, blocks or empty", v)
			}
		}
	}
	return c
}

func (d *doctor) cacheFolder() output.Check {
	c := output.Check{ID: "cache.folder", Label: d.loc.Get("Cache folder"), Status: output.CheckOK}
	dir, err := config.CacheDir(d.st.Getenv)
	if err != nil {
		c.Status, c.Detail = output.CheckWarning, err.Error()
		c.Hint = d.loc.Get("set BP_CACHE_DIR; completion works without its cache, only slower")
		return c
	}
	if _, err = os.Stat(dir); os.IsNotExist(err) {
		c.Detail = d.loc.Get("%s (not created yet)", dir)
		return c
	}
	f, err := os.CreateTemp(dir, ".doctor-*")
	if err != nil {
		c.Status = output.CheckWarning
		c.Detail = d.loc.Get("%s can't be written to", dir)
		c.Hint = d.loc.Get("set BP_CACHE_DIR; completion works without its cache, only slower")
		return c
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	c.Detail = dir
	return c
}

func (d *doctor) editor() output.Check {
	c := output.Check{ID: "tools.editor", Label: d.loc.Get("Editor"), Status: output.CheckOK}
	line, from := editor.Find(d.st.Config.Editor, d.st.Getenv)
	if from == "" {
		c.Status, c.Detail = output.CheckWarning, d.loc.Get("%s, by default", line)
		c.Hint = d.loc.Get(
			"set editor in %s, or $VISUAL or $EDITOR, to write pages, tasks and messages",
			config.FileName,
		)
		return c
	}
	return d.command(c, line, from)
}

func (d *doctor) pager() output.Check {
	c := output.Check{ID: "tools.pager", Label: d.loc.Get("Pager"), Status: output.CheckOK}
	pager, from := d.st.Config.Pager, "config.toml"
	if pager == "" {
		pager, from = d.st.Getenv("PAGER"), "$PAGER"
	}
	if pager == "" {
		c.Detail = d.loc.Get("the built-in pager")
		return c
	}
	return d.command(c, pager, from)
}

// command checks that the program of a command line (an editor, a pager)
// can be found.
func (d *doctor) command(c output.Check, line, from string) output.Check {
	program := strings.Fields(line)
	if len(program) == 0 {
		c.Status, c.Detail = output.CheckWarning, d.loc.Get("none")
		return c
	}
	if _, err := exec.LookPath(program[0]); err != nil {
		c.Status = output.CheckError
		c.Detail = d.loc.Get("%s (from %s) is not found", program[0], from)
		c.Hint = d.loc.Get("install it, or change %s", from)
		return c
	}
	c.Detail = d.loc.Get("%s (from %s)", line, from)
	return c
}

// terminals returns stdin and stdout when both are terminals.
func (d *doctor) terminals() (*os.File, *os.File, bool) {
	in, okIn := d.st.Stdin.(*os.File)
	out, okOut := d.st.Stdout.(*os.File)
	if !okIn || !okOut || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return nil, nil, false
	}
	return in, out, true
}
