package app

import (
	"fmt"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
)

// The names of the global flags.
const (
	flagWorkspace      = "workspace"
	flagConfigDir      = "config-dir"
	flagJSON           = "json"
	flagJQ             = "jq"
	flagJSONL          = "jsonl"
	flagNonInteractive = "non-interactive"
	flagVerbose        = "verbose"
	flagQuiet          = "quiet"
	flagYes            = "yes"
	flagNoColor        = "no-color"
	flagLang           = "lang"
	flagNoImages       = "no-images"
	flagTimeout        = "timeout"
	flagDeviceName     = "device-name"
	flagVersion        = "version"
)

// globalFlags returns the global flags, available on every command
// (urfave/cli v3 flags are persistent by default).
func globalFlags(loc i18n.Locale, getenv func(string) string) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name: flagWorkspace, Aliases: []string{"w"}, Sources: envVar(getenv, "BP_WORKSPACE"),
			Usage: loc.Get("`workspace` to use for this command, instead of the current one"),
		},
		&cli.StringFlag{
			Name: flagConfigDir, Sources: envVar(getenv, "BP_CONFIG_DIR"), TakesFile: true,
			Usage: loc.Get("config and tokens `folder` (default ~/.config/busypeople)"),
		},
		&cli.BoolFlag{Name: flagJSON, Usage: loc.Get("JSON output; implies --non-interactive")},
		&cli.StringFlag{Name: flagJQ, Usage: loc.Get("filters the JSON output with a jq `expression`; implies --json")},
		&cli.BoolFlag{
			Name:  flagJSONL,
			Usage: loc.Get("JSON Lines output, one object per line as soon as it arrives; implies --non-interactive"),
		},
		&cli.BoolFlag{
			Name: flagNonInteractive, Aliases: []string{"n"}, Sources: envVar(getenv, "BP_NON_INTERACTIVE"),
			Usage: loc.Get("no UI, no prompts, plain text"),
		},
		&cli.BoolFlag{
			Name: flagVerbose, Aliases: []string{"v"}, Sources: envVar(getenv, "BP_VERBOSE"),
			Usage: loc.Get("requests and answers with their headers, debug logs (stderr)"),
		},
		&cli.BoolFlag{
			Name: flagQuiet, Aliases: []string{"q"},
			Usage: loc.Get("only the essential output (ids, no headers)"),
		},
		&cli.BoolFlag{
			Name: flagYes, Aliases: []string{"y"},
			Usage: loc.Get("answers yes to confirmations"),
		},
		&cli.BoolFlag{Name: flagNoColor, Usage: loc.Get("no colors (NO_COLOR is honored too)")},
		&cli.StringFlag{
			Name:  flagLang,
			Usage: loc.Get("`language` of bp (en, fr); LC_ALL, LC_MESSAGES, LANG otherwise"),
		},
		&cli.BoolFlag{
			Name: flagNoImages, Sources: envVar(getenv, "BP_NO_IMAGES"),
			Usage: loc.Get("text placeholders instead of images"),
		},
		&cli.DurationFlag{
			Name: flagTimeout, Sources: envVar(getenv, "BP_TIMEOUT"), Value: DefaultTimeout,
			Usage: loc.Get("request timeout, as a `duration` (45s, 2m)"),
		},
		&cli.StringFlag{
			Name: flagDeviceName, Sources: envVar(getenv, "BP_DEVICE_NAME"),
			Usage: loc.Get("`name` of this machine in my sessions (default: its host name); none sends none"),
		},
		&cli.BoolFlag{Name: flagVersion, Usage: loc.Get("prints the version of bp")},
	}
}

// globalCompletions completes the values of the global flags. The language
// names are written in their own language, as language pickers do.
func globalCompletions(st *State) map[string]complete.Func {
	return map[string]complete.Func{
		flagWorkspace: CompleteWorkspaces(st),
		flagLang: complete.Static(
			complete.Value{Value: "en", Description: "English"},
			complete.Value{Value: "fr", Description: "Français"},
		),
	}
}

// envVar is a flag's environment variable, read through getenv (State's)
// rather than the process's, so that tests give their own environment.
// The help shows it as urfave/cli's own do ([$BP_TIMEOUT]).
func envVar(getenv func(string) string, key string) cli.ValueSourceChain {
	return cli.NewValueSourceChain(&envSource{getenv: getenv, key: key})
}

type envSource struct {
	getenv func(string) string
	key    string
}

func (e *envSource) Lookup() (string, bool) {
	value := e.getenv(e.key)
	return value, value != ""
}

func (e *envSource) IsFromEnv() bool  { return true }
func (e *envSource) Key() string      { return e.key }
func (e *envSource) String() string   { return fmt.Sprintf("environment variable %q", e.key) }
func (e *envSource) GoString() string { return fmt.Sprintf("&envSource{key:%q}", e.key) }
