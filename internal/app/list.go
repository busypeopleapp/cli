package app

import (
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
)

// DefaultLimit is how many items a list command shows without --limit.
const DefaultLimit = 30

// The names of the list commands' flags.
const (
	flagLimit = "limit"
	flagAll   = "all"
	flagSort  = "sort"
	flagDesc  = "desc"
)

// ListOptions are the values of the list flags.
type ListOptions struct {
	paging.Options

	// Sort is the field to sort by, one of the command's sortable fields;
	// empty for the server's order.
	Sort string
	// Desc sorts in descending order.
	Desc bool
}

// ListFlags returns the flags of a list command: --limit (-L) and --all,
// and --sort and --desc when it has sortable fields.
func ListFlags(loc i18n.Locale, sortable ...string) []cli.Flag {
	flags := []cli.Flag{
		&cli.IntFlag{
			Name: flagLimit, Aliases: []string{"L"}, Value: DefaultLimit,
			Usage: loc.Get("shows at most this `number` of items"),
		},
		&cli.BoolFlag{Name: flagAll, Usage: loc.Get("shows every item, fetching all the pages")},
	}
	if len(sortable) > 0 {
		flags = append(flags,
			&cli.StringFlag{
				Name:  flagSort,
				Usage: loc.Get("sorts by this `field`: %s", strings.Join(sortable, ", ")),
			},
			&cli.BoolFlag{Name: flagDesc, Usage: loc.Get("sorts in descending order")},
		)
	}
	return flags
}

// ListCompletions completes the values of the list flags (--sort), for
// the command's complete.Spec.
func ListCompletions(sortable ...string) map[string]complete.Func {
	if len(sortable) == 0 {
		return nil
	}
	return map[string]complete.Func{flagSort: complete.Words(sortable...)}
}

// ListOptionsOf reads the list flags of cmd, declared by ListFlags with the
// same sortable fields. A --limit below 1 or a --sort field that is not
// sortable is a UsageError.
func ListOptionsOf(loc i18n.Locale, cmd *cli.Command, sortable ...string) (ListOptions, error) {
	opts := ListOptions{Limit: cmd.Int(flagLimit), All: cmd.Bool(flagAll)}
	if !opts.All && opts.Limit < 1 {
		return ListOptions{}, UsageError{Err: loc.Errorf("--limit must be 1 or more")}
	}
	if len(sortable) == 0 {
		return opts, nil
	}
	opts.Sort, opts.Desc = cmd.String(flagSort), cmd.Bool(flagDesc)
	if opts.Sort != "" && !slices.Contains(sortable, opts.Sort) {
		return ListOptions{}, UsageError{
			Err: loc.Errorf("--sort %s is not a field to sort by: %s", opts.Sort, strings.Join(sortable, ", ")),
		}
	}
	if opts.Desc && opts.Sort == "" {
		return ListOptions{}, UsageError{Err: loc.Errorf("--desc needs --sort")}
	}
	return opts, nil
}
