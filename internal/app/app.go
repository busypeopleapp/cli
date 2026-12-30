// Package app builds bp's command tree: the root command, its global flags,
// and the state every command reads (config folder, preferences, locale,
// printer).
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"busypeople.tech/cli/internal/aliases"
	"busypeople.tech/cli/internal/browser"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/httplog"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
	"busypeople.tech/cli/locales"
)

// Name is the name of the binary.
const Name = "bp"

// DefaultTimeout is the default request timeout (--timeout).
const DefaultTimeout = 30 * time.Second

// State is what the global flags and the environment resolve to, read by
// every command. It is filled before the command runs.
type State struct {
	Locale    i18n.Locale
	ConfigDir string
	Config    *config.Config
	Printer   *output.Printer
	Workspace string
	Verbose   bool
	Quiet     bool
	Yes       bool
	NoImages  bool
	Timeout   time.Duration
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Getenv    func(string) string
	// HTTP sends the requests, with the --timeout.
	HTTP *http.Client
	// OpenURL opens a link in the browser.
	OpenURL func(link string) error
	// OpenFile opens a file in the OS's viewer; nil opens none.
	OpenFile func(path string) error
	// Keyring is the OS keychain of the tokens; nil keeps them in files.
	Keyring session.Keyring
	// Zone is the IANA name of the local time zone; empty when unknown.
	Zone string
	// DeviceName names this machine in the user's sessions; empty sends none.
	DeviceName string
	// SystemRoot is the System's.
	SystemRoot string
	// Cache keeps completion values (CacheDir/completion).
	Cache *complete.Cache
	// Completing is true when the shell asks for completions: errors are
	// then silent.
	Completing bool
	// ConfigErr is what is wrong with config.toml, when something is: the
	// defaults are used instead, and only commands marked Lenient run.
	ConfigErr error

	// commands are the top-level commands New was given, for Reference.
	commands []CommandFunc
	// hostname is the System's.
	hostname func() (string, error)
}

// System is what bp reaches outside itself: its streams, the
// environment, the network, the browser and the keychain. Tests replace
// them all.
type System struct {
	Getenv func(string) string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Transport sends the requests; nil is http.DefaultTransport.
	Transport http.RoundTripper
	// OpenURL opens a link in the browser; nil opens none.
	OpenURL func(link string) error
	// OpenFile opens a file in the OS's viewer; nil opens none.
	OpenFile func(path string) error
	// Keyring is the OS keychain; nil keeps the tokens in files.
	Keyring session.Keyring
	// Zone returns the IANA name of the local time zone, empty when
	// unknown; nil knows none.
	Zone func() string
	// Hostname returns the name of the machine; nil knows none.
	Hostname func() (string, error)
	// SystemRoot is the folder the system's own folders (/usr, /opt...) are
	// looked for in; empty is the real root.
	SystemRoot string
}

// OS returns the process's System: its environment and streams, the
// network, the user's browser and the OS keychain.
func OS() System {
	return System{
		Getenv:   os.Getenv,
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		OpenURL:  browser.Opener(os.Getenv),
		OpenFile: browser.OpenFile,
		Keyring:  session.OSKeyring(),
		Zone:     func() string { return when.LocalZone(os.Getenv, os.Readlink) },
		Hostname: os.Hostname,
	}
}

// CommandFunc builds a top-level command from the state, which is filled
// before the command runs. The command packages each export one, listed by
// internal/commands.
type CommandFunc func(st *State) *cli.Command

// Lenient marks cmd to run even when config.toml is wrong (State.ConfigErr
// tells what), as bp doctor does, and returns it.
func Lenient(cmd *cli.Command) *cli.Command {
	if cmd.Metadata == nil {
		cmd.Metadata = map[string]any{}
	}
	cmd.Metadata[metaLenient] = true
	return cmd
}

// IsCommand tells whether name is a command of root, or the alias of one,
// counting help and completion, which urfave/cli adds when bp runs: an
// alias can't take it.
func IsCommand(root *cli.Command, name string) bool {
	return name == helpName || name == "completion" || root.Command(name) != nil
}

// Run runs bp with args (os.Args) on sys (OS(), or fakes in tests) and
// returns its exit code. commands are the top-level commands beside
// version and completion.
func Run(ctx context.Context, sys System, args []string, commands ...CommandFunc) int {
	loc, err := i18n.Load(locales.Data, i18n.Resolve(scanFlag(args, flagLang), sys.Getenv))
	if err != nil {
		_, _ = fmt.Fprintln(sys.Stderr, err)
		return exitcode.Failure
	}
	st := &State{
		Locale: loc, Stdin: sys.Stdin, Stdout: sys.Stdout, Stderr: sys.Stderr, Getenv: sys.Getenv,
		HTTP:       &http.Client{Transport: sys.Transport},
		OpenURL:    sys.OpenURL,
		OpenFile:   sys.OpenFile,
		Keyring:    sys.Keyring,
		Zone:       zoneOf(sys),
		Completing: len(args) > 0 && args[len(args)-1] == completionFlag,
	}
	st.hostname = sys.Hostname
	st.SystemRoot = sys.SystemRoot
	stderr := sys.Stderr
	root := New(st, commands...)
	at := commandIndex(args, root.Flags)
	expanded, err := expandAlias(args, at, sys.Getenv, root)
	if err != nil {
		_, _ = fmt.Fprintf(sys.Stderr, "%s: %s\n", Name, loc.Errorf("the alias %s is broken: %s", args[at], err))
		return exitcode.Usage
	}
	args = expanded
	if err = root.Run(ctx, args); err != nil {
		if st.Completing {
			// A shell shows no error while completing.
			return exitcode.OK
		}
		_, _ = fmt.Fprintf(stderr, "%s: %s\n", Name, err)
		return ExitCode(err)
	}
	return exitcode.OK
}

// New returns the root command, with commands beside version and
// completion. Its Before fills st from the global flags.
func New(st *State, commands ...CommandFunc) *cli.Command {
	loc := st.Locale
	st.commands = commands
	useTranslatedHelp()
	root := &cli.Command{
		Name:                  Name,
		Metadata:              map[string]any{metaLocale: loc, metaGroup: true},
		Usage:                 loc.Get("Work with BusyPeople from the terminal"),
		EnableShellCompletion: true,
		ConfigureShellCompletionCommand: func(cmd *cli.Command) {
			configureCompletionCommand(st, cmd)
		},
		Suggest:         true,
		HideHelpCommand: true,
		Reader:          st.Stdin,
		Writer:          st.Stdout,
		ErrWriter:       st.Stderr,
		Flags:           globalFlags(loc, st.Getenv),
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			err := st.fill(cmd)
			if st.Completing {
				// Complete what can be without a valid config.
				return ctx, nil
			}
			return ctx, err
		},
		// Errors are printed and turned into exit codes by Run, never by
		// os.Exit inside the tree.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		OnUsageError: func(_ context.Context, cmd *cli.Command, err error, _ bool) error {
			return wrongFlag(st, cmd, err)
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Bool(flagVersion) {
				return printVersion(st)
			}
			return groupAction(st, cmd)
		},
		Commands: []*cli.Command{
			versionCommand(st),
		},
	}
	for _, command := range commands {
		root.Commands = append(root.Commands, command(st))
	}
	for _, command := range root.Commands {
		requireConfig(st, command)
		nameUnknown(st, command)
	}
	complete.Set(root, complete.Spec{Flags: globalCompletions(st)})
	complete.Install(root, complete.DefaultTimeout, st.Getenv)
	return root
}

// UsageError is a wrong command line; it exits with exitcode.Usage.
type UsageError struct {
	Err error
}

func (e UsageError) Error() string {
	return e.Err.Error()
}

func (e UsageError) Unwrap() error {
	return e.Err
}

// ExitCode returns the exit code of an error returned by a command.
func ExitCode(err error) int {
	if _, ok := errors.AsType[UsageError](err); ok {
		return exitcode.Usage
	}
	if coder, ok := errors.AsType[cli.ExitCoder](err); ok {
		return coder.ExitCode()
	}
	return exitcode.Failure
}

// ImageProtocol is the protocol the images key of config.toml or
// BP_IMAGES forces, Auto when none (or a wrong one) does.
func (st *State) ImageProtocol() images.Protocol {
	forced, err := images.ParseProtocol(st.Config.Images)
	if v := st.Getenv("BP_IMAGES"); v != "" {
		forced, err = images.ParseProtocol(v)
	}
	if err != nil {
		return images.Auto
	}
	return forced
}

// imageCheckTimeout bounds the terminal's image check.
const imageCheckTimeout = 2 * time.Second

// completionFlag is the flag the completion scripts append.
const completionFlag = "--generate-shell-completion"

func (st *State) fill(cmd *cli.Command) error {
	st.Cache = &complete.Cache{}
	if dir, err := config.CacheDir(st.Getenv); err == nil {
		st.Cache.Dir = filepath.Join(dir, "completion")
	}
	if cmd.Bool(flagJSON) && cmd.Bool(flagJSONL) {
		return UsageError{Err: st.Locale.Errorf("--json and --jsonl can't be used together")}
	}
	var err error
	if st.ConfigDir, err = config.Dir(cmd.String(flagConfigDir), st.Getenv); err != nil {
		return err
	}
	if st.Config, err = config.Load(st.ConfigDir); err != nil {
		st.ConfigErr, st.Config = err, &config.Config{}
	}
	st.Workspace = cmd.String(flagWorkspace)
	st.Verbose = cmd.Bool(flagVerbose)
	st.Quiet = cmd.Bool(flagQuiet)
	st.Yes = cmd.Bool(flagYes)
	st.NoImages = cmd.Bool(flagNoImages)
	st.DeviceName = st.deviceName(cmd)
	st.Timeout = cmd.Duration(flagTimeout)
	st.HTTP.Timeout = st.Timeout
	if st.Verbose && !st.Completing {
		st.HTTP.Transport = &httplog.Transport{Next: st.HTTP.Transport, Out: st.Stderr}
	}
	theme := st.Config.Theme
	if _, err = tui.ResolveDark(theme, func() bool { return true }); err != nil {
		st.ConfigErr = st.Locale.Errorf(
			"the theme of %s is %q: it must be light, dark or empty",
			config.FileName,
			theme,
		)
		theme = ""
	}
	if _, err = images.ParseProtocol(st.Config.Images); err != nil {
		st.ConfigErr = st.Locale.Errorf(
			"the images of %s is %q: it must be kitty, iterm, sixel, blocks or empty",
			config.FileName,
			st.Config.Images,
		)
	}
	opts := st.printerOptions(cmd, theme)
	st.Printer, err = output.New(st.Stdout, opts)
	if errors.Is(err, output.ErrInvalidPreference) {
		st.ConfigErr = st.Locale.Errorf(
			"the output of %s is %q: it must be interactive, plain, json or jsonl", config.FileName, st.Config.Output,
		)
		opts.Preference = ""
		st.Printer, err = output.New(st.Stdout, opts)
	}
	if err != nil {
		return UsageError{Err: err}
	}
	// People read the dates of their locale; scripts, and --quiet, ISO ones.
	st.Locale.SetLocalDates(st.Printer.Mode() == output.Interactive && !st.Quiet)
	return nil
}

// printerOptions returns the options of the printer: the global flags, the
// preferences of config.toml, and the terminal.
func (st *State) printerOptions(cmd *cli.Command, theme string) output.Options {
	// glow's reader shows long Markdown, unless config.toml names a pager;
	// $PAGER pages the other long text.
	pager := st.Config.Pager
	var reader output.Reader
	if pager == "" {
		pager = st.Getenv("PAGER")
		reader = output.Glow
	}
	return output.Options{
		JSON:           cmd.Bool(flagJSON),
		JSONL:          cmd.Bool(flagJSONL),
		JQ:             cmd.String(flagJQ),
		NonInteractive: cmd.Bool(flagNonInteractive),
		Quiet:          st.Quiet,
		NoColor:        cmd.Bool(flagNoColor),
		Preference:     st.Config.Output,
		Terminal:       isTerminal(st.Stdin) && isTerminal(st.Stdout),
		ErrTerminal:    isTerminal(st.Stderr),
		Getenv:         st.Getenv,
		Stderr:         st.Stderr,
		Dark: func() bool {
			dark, _ := tui.ResolveDark(theme, func() bool { return hasDarkBackground(st.Stdin, st.Stdout) })
			return dark
		},
		Size:   func() (int, int, bool) { return terminalSize(st.Stdout) },
		Pager:  pager,
		Stdin:  st.Stdin,
		Locale: st.Locale,
		Images: func() (images.Support, error) {
			ctx, cancel := context.WithTimeout(context.Background(), imageCheckTimeout)
			defer cancel()
			return images.Detect(ctx, images.Terminal{
				In: st.Stdin, Out: st.Stdout, Getenv: st.Getenv, Forced: st.ImageProtocol(),
			})
		},
		NoImages: st.NoImages,
		Reader:   reader,
	}
}

// requireConfig makes cmd and its subcommands, but the Lenient ones, fail
// with State.ConfigErr when config.toml is wrong. The root's own action
// (help, --version), version and completion always run: a shell loads the
// completion at every start.
func requireConfig(st *State, cmd *cli.Command) {
	if lenient, _ := cmd.Metadata[metaLenient].(bool); lenient {
		return
	}
	if action := cmd.Action; action != nil {
		cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
			if st.ConfigErr != nil {
				return st.ConfigErr
			}
			return action(ctx, cmd)
		}
	}
	for _, sub := range cmd.Commands {
		requireConfig(st, sub)
	}
}

// scanFlag finds the value of a global flag before the commands parse
// the flags: --lang chooses the locale of the help, and --config-dir the
// aliases to expand.
func scanFlag(args []string, name string) string {
	for i, arg := range args {
		if arg == "--" {
			return ""
		}
		if v, ok := strings.CutPrefix(arg, "--"+name+"="); ok {
			return v
		}
		if arg == "--"+name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// commandIndex is the index in args (os.Args) of the command: the first
// argument that is neither one of flags, the global ones, nor its value.
// It is 0 when there is none, or a flag that isn't global comes first.
func commandIndex(args []string, flags []cli.Flag) int {
	valued := map[string]bool{}
	for _, f := range flags {
		documented, ok := f.(cli.DocGenerationFlag)
		for _, name := range f.Names() {
			valued[name] = ok && documented.TakesValue()
		}
	}
	for i := 1; i < len(args); i++ {
		name, isFlag := strings.CutPrefix(args[i], "-")
		if !isFlag {
			return i
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(name, "-"), "=")
		takesValue, global := valued[name]
		if !global {
			return 0
		}
		if takesValue && !inline {
			i++
		}
	}
	return 0
}

// expandAlias expands the alias the argument at names, if any (see
// internal/aliases). A config.toml that can't be read has none: the
// command then reports it.
func expandAlias(args []string, at int, getenv func(string) string, root *cli.Command) ([]string, error) {
	dir, err := config.Dir(scanFlag(args, flagConfigDir), getenv)
	if err != nil {
		return args, nil //nolint:nilerr // No config folder, no aliases.
	}
	cfg, err := config.Load(dir)
	if err != nil || len(cfg.Aliases) == 0 {
		return args, nil //nolint:nilerr // The command reports a broken config.toml.
	}
	return aliases.Expand(args, at, cfg.Aliases, func(name string) bool { return IsCommand(root, name) })
}

// configureCompletionCommand translates urfave/cli's completion command,
// added to the tree when bp runs, and patches the scripts it prints.
func configureCompletionCommand(st *State, cmd *cli.Command) {
	loc := st.Locale
	cmd.Hidden = false
	Lenient(cmd)
	nameUnknown(st, cmd)
	cmd.Usage = loc.Get("Print the completion script of a shell (bash, zsh, fish, pwsh)")
	cmd.Description = loc.Get(
		`Prints the script that completes the commands, flags and values of bp in a shell. To load it:

  bash  add 'eval "$(bp completion bash)"' to ~/.bashrc
  zsh   add "source <(bp completion zsh)" to ~/.zshrc, after compinit; with oh-my-zsh:
        mkdir -p $ZSH_CUSTOM/plugins/bp && bp completion zsh > $ZSH_CUSTOM/plugins/bp/_bp
        then add bp to plugins=(...) in ~/.zshrc
  fish  bp completion fish > ~/.config/fish/completions/bp.fish
  pwsh  bp completion pwsh > bp.ps1, then add ". path/to/bp.ps1" to $PROFILE

Values complete from what they start with, or from a part of their name
when none does: "bp d show road<Tab>" offers the id of Specs/roadmap.`,
	)
	for _, c := range append([]*cli.Command{cmd}, cmd.Commands...) {
		c.ShellComplete = complete.Handler(complete.DefaultTimeout, st.Getenv)
		if c != cmd {
			c.Usage = loc.Get("Print the completion script of %s", c.Name)
		}
		if patches, ok := scriptPatches[c.Name]; ok {
			c.Action = patchScript(c.Action, patches)
		}
	}
}

func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// hasDarkBackground asks the terminal for its background color; dark when
// the streams are not terminals or it doesn't answer.
func hasDarkBackground(stdin io.Reader, stdout io.Writer) bool {
	in, okIn := stdin.(*os.File)
	out, okOut := stdout.(*os.File)
	if !okIn || !okOut {
		return true
	}
	return lipgloss.HasDarkBackground(in, out)
}

// terminalSize returns the size of the terminal stdout is, in cells.
func terminalSize(stdout io.Writer) (int, int, bool) {
	f, ok := stdout.(*os.File)
	if !ok {
		return 0, 0, false
	}
	width, height, err := term.GetSize(int(f.Fd()))
	return width, height, err == nil && width > 0 && height > 0
}

// metaLenient is the key of a command's Metadata marking it Lenient.
const metaLenient = "lenient"

// zoneOf is the local time zone sys knows, empty when none.
func zoneOf(sys System) string {
	if sys.Zone == nil {
		return ""
	}
	return sys.Zone()
}
