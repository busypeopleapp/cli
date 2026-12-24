// Package api is bp api: raw calls to the API of a workspace or of an
// instance's administration, with the session of bp auth.
package api

import (
	"context"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
)

// Flag names.
const (
	flagData     = "data"
	flagField    = "field"
	flagQuery    = "query"
	flagHeader   = "header"
	flagPaginate = "paginate"
	flagRaw      = "raw"
	flagOutput   = "output"
	flagEditor   = "editor"
)

// Command returns bp api.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "api",
		Usage: loc.Get("Call any route of the API"),
		Description: loc.Get(
			`Calls a route of the API with your session, and prints the answer: indented JSON, colored in a terminal. bp api workspace uses the session of the workspace (--workspace, else the current one), bp api admin the session of an instance's administration (bp auth instance).

  bp api ws GET /projects
  bp api ws POST /projects -f name=Website -f private:=true
  bp api ws PATCH /tasks/01J... -d @task.json
  bp api ws POST /projects -e
  bp api ws GET /projects --paginate --jq '.list[].name'
  bp api adm GET /settings -v

The exit code follows the answer's status: 3 for 401, 4 for 404, 5 for 403...`,
		),
		Commands: []*cli.Command{
			callCommand(st, "workspace", []string{"ws"}, loc.Get("Call a route with the workspace's session"), false),
			callCommand(
				st,
				"admin",
				[]string{"adm"},
				loc.Get("Call a route with the session of an instance's administration"),
				true,
			),
			routesCommand(st),
			describeCommand(st),
		},
	}
}

// callCommand returns bp api workspace, or bp api admin.
func callCommand(st *app.State, name string, aliases []string, usage string, admin bool) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      name,
		Aliases:   aliases,
		Usage:     usage,
		ArgsUsage: loc.Get("[method] <path>"),
		Description: loc.Get(
			`The method is GET, or POST when a body is given; the path starts with / and may hold a query (/tasks?status=done).

The body is -d (JSON as is, @file to read a file, - to read stdin), or fields given with -f: key=value is a string, key:=value a JSON value (number, true, null, array, object), and a dotted key (user.name=Ana) builds nested objects. -f fields can't be used with GET or HEAD: use -Q for the query.

-e opens the editor (the editor preference, $VISUAL or $EDITOR) on a template of the route's body: every field with its description, type and limits, the required ones filled in, the others commented out. Comments and trailing commas are allowed. bp checks the body against the route's schema before sending it, and opens the editor again with what is wrong at the top until it is right; an empty file sends nothing.`,
		),
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    flagData,
				Aliases: []string{"d"},
				Usage:   loc.Get("request `body`: JSON, @file, or - for stdin"),
			},
			&cli.BoolFlag{
				Name:    flagEditor,
				Aliases: []string{"e"},
				Usage:   loc.Get("write the body in the editor, from a template of the route's fields"),
			},
			&cli.StringSliceFlag{
				Name:    flagField,
				Aliases: []string{"f"},
				Usage:   loc.Get("body `field`: key=string or key:=JSON, repeatable"),
			},
			&cli.StringSliceFlag{
				Name:    flagQuery,
				Aliases: []string{"Q"},
				Usage:   loc.Get("query `parameter`: key=value, repeatable"),
			},
			&cli.StringSliceFlag{
				Name:    flagHeader,
				Aliases: []string{"H"},
				Usage:   loc.Get("request `header`: \"Key: value\", repeatable"),
			},
			&cli.BoolFlag{
				Name:  flagPaginate,
				Usage: loc.Get("follow the pages of a list and merge them into one {\"list\": [...]}"),
			},
			&cli.BoolFlag{Name: flagRaw, Usage: loc.Get("print the answer as the server sent it")},
			&cli.StringFlag{
				Name:    flagOutput,
				Aliases: []string{"o"},
				Usage:   loc.Get("write the answer to a `file` instead"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			call, err := parse(st, cmd)
			if err != nil {
				return err
			}
			return run(ctx, st, call, admin)
		},
	}, completeCall(st, admin))
}
