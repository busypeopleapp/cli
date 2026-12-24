package groups

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const contentJSON = "application/json"

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "create",
		Aliases:     []string{"add"},
		Usage:       loc.Get("Create a group of members"),
		ArgsUsage:   loc.Get("<name>"),
		Description: loc.Get("Two groups can't have the same name, whatever its case."),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
			&cli.StringSliceFlag{
				Name: flagMember, Aliases: []string{"m"}, Usage: loc.Get("a `member` to add to it; can be repeated"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			env, views := st.Printer.Views()
			if cmd.Args().Len() == 0 && !views || cmd.Args().Len() > 1 {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			in := api.WorkspacesPostGroupInput{Name: strings.TrimSpace(cmd.Args().First())}
			if text := cmd.String(flagDescription); text != "" {
				in.Description = &text
			}
			ids, err := o.memberIDs(ctx, cmd.StringSlice(flagMember))
			if err != nil {
				return err
			}
			if cmd.Args().Len() == 0 {
				if err = o.askNew(ctx, env, &in, &ids); err != nil {
					return err
				}
			}
			if in.Name == "" {
				return wrongArgs(st, cmd)
			}
			g, err := o.create(ctx, in, ids)
			if err != nil {
				return err
			}
			return st.Printer.Message(g, created(st, *g))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagMember: refs.CompleteMembers(st)}})
}

// memberIDs are the ids of the members list names.
func (o *opened) memberIDs(ctx context.Context, list []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(list))
	for i, ref := range list {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = m.ID
	}
	return ids, nil
}

// askNew asks for what a new group lacks: its name, its description, and
// its first members.
func (o *opened) askNew(ctx context.Context, env tui.Env, in *api.WorkspacesPostGroupInput, ids *[]uuid.UUID) error {
	description := deref(in.Description)
	if err := o.askTexts(ctx, env, &in.Name, &description); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = nil
	if description = strings.TrimSpace(description); description != "" {
		in.Description = &description
	}
	if len(*ids) > 0 {
		return nil
	}
	picked, err := o.pickMembers(ctx, env, o.st.Locale.Get("Its first members"), nil)
	*ids = picked
	return err
}

// askTexts asks for the name and the description of a group.
func (o *opened) askTexts(ctx context.Context, env tui.Env, name, description *string) error {
	loc := o.st.Locale
	return tui.Form(ctx, env, []tui.FormField{ //nolint:wrapcheck // An aborted form, as is.
		{Title: loc.Get("Name"), Value: name, Required: true},
		{Title: loc.Get("Description (optional)"), Value: description},
	})
}

func (o *opened) create(ctx context.Context, in api.WorkspacesPostGroupInput, ids []uuid.UUID) (*group, error) {
	if len(ids) > 0 {
		in.Members = &ids
	}
	res, err := o.c.WorkspacesGroupsPostWithResponse(ctx,
		&api.WorkspacesGroupsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON201, nil
}

func created(st *app.State, g group) string {
	return st.Locale.GetN(
		"group %s created, with %d member", "group %s created, with %d members", int(g.MembersCount), g.Name,
		g.MembersCount,
	)
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Rename a group, or change its description"),
		ArgsUsage: loc.Get("<group>"),
		Description: loc.Get(
			`Only what is given changes; --description "" clears it. Without a flag in the interactive mode, a form has both.`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")},
			&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			changes, err := changesOf(st, cmd)
			if err != nil {
				return err
			}
			env, views := st.Printer.Views()
			if len(changes) == 0 && !views {
				return app.UsageError{Err: loc.Errorf("nothing to change: give --name or --description")}
			}
			o, g, err := openGroup(ctx, st, cmd)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				if changes, err = o.ask(ctx, env, *g); err != nil {
					return err
				}
			}
			if len(changes) == 0 {
				return st.Printer.Message(g, loc.Get("nothing changed"))
			}
			now, err := o.update(ctx, *g, changes)
			if err != nil {
				return err
			}
			return st.Printer.Message(now, loc.Get("%s changed", now.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteGroups(st)}})
}

// changesOf are the changes the flags of cmd ask for.
func changesOf(st *app.State, cmd *cli.Command) (map[string]string, error) {
	changes := map[string]string{}
	for _, flag := range []string{flagName, flagDescription} {
		if cmd.IsSet(flag) {
			changes[flag] = strings.TrimSpace(cmd.String(flag))
		}
	}
	if name, set := changes[flagName]; set && name == "" {
		return nil, app.UsageError{Err: st.Locale.Errorf("--name can't be empty")}
	}
	return changes, nil
}

// ask asks for the name and the description of g, and returns those that
// changed.
func (o *opened) ask(ctx context.Context, env tui.Env, g group) (map[string]string, error) {
	name, description := g.Name, deref(g.Description)
	if err := o.askTexts(ctx, env, &name, &description); err != nil {
		return nil, err
	}
	changes := map[string]string{}
	if name = strings.TrimSpace(name); name != g.Name {
		changes[flagName] = name
	}
	if description = strings.TrimSpace(description); description != deref(g.Description) {
		changes[flagDescription] = description
	}
	return changes, nil
}

// update sends only changes, by the names the API gives them, which are
// those of the flags.
func (o *opened) update(ctx context.Context, g group, changes map[string]string) (*group, error) {
	body, err := json.Marshal(changes)
	if err != nil {
		return nil, o.st.Locale.Errorf("can't write the request: %v", err)
	}
	res, err := o.c.WorkspacesGroupsGroupIdPatchWithBodyWithResponse(ctx, g.Id,
		&api.WorkspacesGroupsGroupIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON,
		bytes.NewReader(body))
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func removeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "remove",
		Aliases:     []string{"rm"},
		Usage:       loc.Get("Delete groups"),
		ArgsUsage:   loc.Get("<group>..."),
		Description: loc.Get("Their members stay in the workspace, without the access the group gave them."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, groupField(st))
			if err != nil {
				return err
			}
			if len(args) == 0 || args[0] == "" {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			groups := make([]group, len(args))
			names := make([]string, len(args))
			for i, ref := range args {
				g, errGroup := o.r.Group(ctx, ref)
				if errGroup != nil {
					return errGroup
				}
				groups[i], names[i] = *g, g.Name
			}
			if err = st.Confirm(ctx, removeQuestion(st, strings.Join(names, ", "))); err != nil {
				return err
			}
			return app.Each(ctx, st, groups, func(ctx context.Context, g group) (any, string, error) {
				text, errRemove := o.remove(ctx, g)
				return g, text, errRemove
			})
		},
	}, complete.Spec{Rest: refs.CompleteGroups(st)})
}

func removeQuestion(st *app.State, names string) string {
	return st.Locale.Get("Delete %s? The members lose the access it gave them.", names)
}

func (o *opened) remove(ctx context.Context, g group) (string, error) {
	if _, err := o.c.WorkspacesGroupsGroupIdDeleteWithResponse(ctx, g.Id,
		&api.WorkspacesGroupsGroupIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return "", o.r.APIError(err)
	}
	return o.st.Locale.Get("group %s deleted", g.Name), nil
}
