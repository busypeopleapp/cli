package docs

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

// FoldersCommand returns bp folders, the folders of the pages: bp d lists
// what they hold.
func FoldersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "folders",
		Aliases: []string{"fd"},
		Usage:   loc.Get("Create and arrange the folders of the pages"),
		Description: loc.Get(
			"A folder is named by its id, or by its path from the root: the names of its folders then its own, separated by /, case ignored (Specs/2026); / is the root. bp d ls lists what a folder holds. Without a subcommand in the interactive mode, the folders: Enter goes into one, Backspace up, and n, r, m, d and a create, rename, move, trash a folder or show its access.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			env, views := st.Printer.Views()
			if cmd.Args().Len() > 0 || !views {
				return cli.ShowSubcommandHelp(cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.exploreFolders(ctx, st, env)
		},
		Commands: []*cli.Command{
			folderCreateCommand(st),
			folderRenameCommand(st),
			folderMoveCommand(st),
			folderTrashCommand(st),
			folderRestoreCommand(st),
			folderPathCommand(st),
			folderAccessCommand(st),
		},
	}
}

// The access levels a folder action needs.
const (
	levelEdit   = "edit"
	levelManage = "manage"
)

// The systems of the folders the server makes: /projects and
// /integrations, where nothing is created, and the folder of an integration;
// a project's folder is the system project.
const (
	systemProjects     = "projects"
	systemIntegrations = "integrations"
	systemIntegration  = "integration"
)

// folderAndName are the arguments of bp fd rename.
const folderAndName = 2

// The flags of bp fd create and bp fd move.
const (
	flagParent  = "parent"
	flagParents = "parents"
	flagAfter   = "after"
	flagBefore  = "before"
)

func folderCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"mkdir", "new"},
		Usage:     loc.Get("Create a folder"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"Creates the folder in --parent, or at the root. The name may be a path, Specs/2027: its folders must exist, unless --parents creates them. A folder's name is unique among its siblings, whatever its case.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagParent, Usage: loc.Get("the `folder` to create it in (the root by default)")},
			&cli.BoolFlag{
				Name:    flagParents,
				Aliases: []string{"p"},
				Usage:   loc.Get("creates the missing folders of the path"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(
				ctx,
				cmd,
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{
					Title:    loc.Get("In the folder (optional)"),
					Flag:     flagParent,
					Complete: refs.CompleteFolders(st),
				},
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
			parent, err := o.r.Folder(ctx, cmd.String(flagParent))
			if err != nil {
				return err
			}
			names := strings.Split(strings.Trim(args[0], refs.PathSeparator), refs.PathSeparator)
			for i, name := range names {
				last := i == len(names)-1
				if parent, err = o.subfolder(ctx, st, parent, name, last || cmd.Bool(flagParents), last); err != nil {
					return err
				}
			}
			return st.Printer.Message(
				parent,
				loc.Get("folder %s created", refs.PathSeparator+o.r.FolderPath(ctx, parent)),
			)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagParent: refs.CompleteFolders(st)}})
}

func folderRenameCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "rename",
		Usage:     loc.Get("Rename a folder"),
		ArgsUsage: loc.Get("<folder> <name>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withFolder(ctx, st, cmd, folderAndName,
				[]app.Field{{Title: loc.Get("New name"), Required: true}},
				func(o *opened, folder *api.DocumentsFolderOutput, args []string) error {
					if err := fixedFolder(st, folder); err != nil {
						return err
					}
					res, err := o.r.Client().DocumentsFoldersFolderIdPatchWithResponse(ctx, folder.Id,
						&api.DocumentsFoldersFolderIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
						api.DocumentsPatchFolderInput{Name: args[0]})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Message(res.JSON200, loc.Get("folder %s renamed %s", folder.Name, args[0]))
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteFolders(st)}})
}

func folderMoveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "move",
		Aliases:   []string{"mv"},
		Usage:     loc.Get("Move a folder into another, or among its siblings"),
		ArgsUsage: loc.Get("<folder>"),
		Description: loc.Get(
			"--to moves the folder, with what it holds, into another (/ for the root), last of it. --after or --before places it next to a sibling, in the folder of --to or where it is.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagTo, Usage: loc.Get("the `folder` to move it into")},
			&cli.StringFlag{Name: flagAfter, Usage: loc.Get("the `folder` to place it right after")},
			&cli.StringFlag{Name: flagBefore, Usage: loc.Get("the `folder` to place it right before")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withFolder(
				ctx,
				st,
				cmd,
				1,
				[]app.Field{
					{
						Title:    loc.Get("Into the folder"),
						Flag:     flagTo,
						Required: true,
						Complete: refs.CompleteFolders(st),
					},
				},
				func(o *opened, folder *api.DocumentsFolderOutput, _ []string) error {
					if err := fixedFolder(st, folder); err != nil {
						return err
					}
					return o.moveFolder(ctx, st, cmd, folder)
				},
			)
		},
	}, complete.Spec{
		Args: []complete.Func{refs.CompleteFolders(st)},
		Flags: map[string]complete.Func{
			flagTo:     refs.CompleteFolders(st),
			flagAfter:  refs.CompleteFolders(st),
			flagBefore: refs.CompleteFolders(st),
		},
	})
}

func folderTrashCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "trash",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Move folders to the trash"),
		ArgsUsage: loc.Get("<folder...>"),
		Description: loc.Get(
			"A folder goes to the trash with its folders and the pages it holds; pages only linked into it stay where they are. bp fd restore brings it back. Without arguments in the interactive mode, the trash opens: r restores, d deletes for good.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if done, err := openTrash(ctx, st, cmd); done {
				return err
			}
			return withFolder(ctx, st, cmd, -1, nil,
				func(o *opened, folder *api.DocumentsFolderOutput, more []string) error {
					folders, err := o.trashable(ctx, st, folder, more)
					if err != nil {
						return err
					}
					for _, f := range folders {
						path := refs.PathSeparator + o.r.FolderPath(ctx, f)
						_, err = o.r.Client().DocumentsFoldersFolderIdDeleteWithResponse(ctx, f.Id,
							&api.DocumentsFoldersFolderIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
						if err != nil {
							return st.APIError(o.ws, err)
						}
						if err = st.Printer.Message(f, loc.Get("folder %s moved to the trash", path)); err != nil {
							return err
						}
					}
					return nil
				})
		},
	}, complete.Spec{Rest: refs.CompleteFolders(st)})
}

// trashable is folder and the folders named by more, once each is known to
// be one that can go to the trash: none goes when one can't.
func (o *opened) trashable(ctx context.Context, st *app.State, folder *api.DocumentsFolderOutput,
	more []string,
) ([]*api.DocumentsFolderOutput, error) {
	folders := []*api.DocumentsFolderOutput{folder}
	for _, ref := range more {
		f, err := o.namedFolder(ctx, st, ref)
		if err != nil {
			return nil, err
		}
		folders = append(folders, f)
	}
	for _, f := range folders {
		if err := fixedFolder(st, f); err != nil {
			return nil, err
		}
	}
	return folders, nil
}

func folderRestoreCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbRestore,
		Usage:     loc.Get("Take folders out of the trash"),
		ArgsUsage: loc.Get("<folder...>"),
		Description: loc.Get(
			"A folder is named by its id or its name, as bp d trash ls lists them. It comes back with what went with it, into its folder, or at the root when that folder is gone.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Folder"), Required: true, Complete: completeTrashedFolders(st)})
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			for _, ref := range args {
				folder, errFolder := o.trashedFolder(ctx, st, ref)
				if errFolder != nil {
					return errFolder
				}
				res, errRestore := o.r.Client().DocumentsFoldersFolderIdRestorePostWithResponse(ctx, folder.Id,
					&api.DocumentsFoldersFolderIdRestorePostParams{XBusypeopleWorkspace: o.r.Workspace()})
				if errRestore != nil {
					return st.APIError(o.ws, errRestore)
				}
				path := refs.PathSeparator + o.r.FolderPath(ctx, res.JSON200)
				if err = st.Printer.Message(res.JSON200, loc.Get("folder %s restored", path)); err != nil {
					return err
				}
			}
			return nil
		},
	}, complete.Spec{Rest: completeTrashedFolders(st)})
}

func folderPathCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "path",
		Usage:     loc.Get("Print the path of a folder"),
		ArgsUsage: loc.Get("<folder>"),
		Description: loc.Get(
			"Prints the path of the folder from the root (/Specs/2026), for a folder named by its id.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withFolder(ctx, st, cmd, 1, nil,
				func(o *opened, folder *api.DocumentsFolderOutput, _ []string) error {
					path := refs.PathSeparator + o.r.FolderPath(ctx, folder)
					return st.Printer.Value(folderPath{ID: folder.Id, Path: path}, path)
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteFolders(st)}})
}

func folderAccessCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "access",
		Usage: loc.Get("Read and change who may open a folder"),
		Description: loc.Get(
			"Each entry gives a level, view, comment, edit or manage, to the workspace's members, a member, a group, or a project's members. A folder also gets the access of its parents, unless it is restricted; its pages get its access in turn. A project's folder stays restricted, its members editing it and its admins managing it.",
		),
		Commands: []*cli.Command{
			complete.Set(&cli.Command{
				Name:      verbGet,
				Usage:     loc.Get("Show who may open a folder, and how"),
				ArgsUsage: loc.Get("<folder>"),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return withFolder(ctx, st, cmd, 1, nil,
						func(o *opened, folder *api.DocumentsFolderOutput, _ []string) error {
							a, err := o.folderAccess(ctx, st, folder)
							if err != nil {
								return err
							}
							return st.Printer.Object(a, o.accessFields(ctx, st, a))
						})
				},
			}, complete.Spec{Args: []complete.Func{refs.CompleteFolders(st)}}),
			complete.Set(&cli.Command{
				Name:      verbSet,
				Usage:     loc.Get("Change who may open a folder"),
				ArgsUsage: loc.Get("<folder>"),
				Description: loc.Get(
					"Changes only the entries given, and keeps the others: --member alice@example.com=edit, --group design=comment, --project mobile=view, --workspace view; none takes an access away. --restricted=false gives the folder the access of its parents again.",
				),
				Flags: accessSetFlags(st, loc.Get("only the folder's own entries count, not its parents'")),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return withFolder(ctx, st, cmd, 1, nil,
						func(o *opened, folder *api.DocumentsFolderOutput, _ []string) error {
							return o.setFolderAccess(ctx, st, cmd, folder)
						})
				},
			}, accessSetCompletion(refs.CompleteFolders(st))),
		},
	}
}

// folderPath is the JSON of bp fd path.
type folderPath struct {
	ID   uuid.UUID `json:"id"`
	Path string    `json:"path"`
}

// withFolder runs do on the folder the first argument of cmd names, with
// the other arguments. In the interactive mode, run without arguments, a
// form asks for the folder, then the more fields. want is the number of
// arguments, the folder included; -1 for any number.
func withFolder(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	want int,
	more []app.Field,
	do func(o *opened, folder *api.DocumentsFolderOutput, args []string) error,
) error {
	if cmd.Args().Len() > 0 && want >= 0 && cmd.Args().Len() != want {
		return usage(st, cmd)
	}
	fields := append([]app.Field{
		{Title: st.Locale.Get("Folder"), Required: true, Complete: refs.CompleteFolders(st)},
	}, more...)
	args, err := st.Args(ctx, cmd, fields...)
	if err != nil {
		return err
	}
	if len(args) == 0 || (want >= 0 && len(args) != want) {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	folder, err := o.namedFolder(ctx, st, args[0])
	if err != nil {
		return err
	}
	return do(o, folder, args[1:])
}

// changeable tells whether folder can be renamed, moved or trashed: not
// /projects, /integrations nor a folder of a project or of an integration,
// not in an archived project.
func changeable(folder *api.DocumentsFolderOutput) bool {
	return folder.System == nil && !folder.ReadOnly
}

// closed tells whether nothing can be created in folder: /projects,
// /integrations and the folders of an archived project.
func closed(folder *api.DocumentsFolderOutput) bool {
	system := deref(folder.System)
	return folder.ReadOnly || system == systemProjects || system == systemIntegrations
}

// fixedFolder refuses a folder that can't be renamed, moved or trashed.
func fixedFolder(st *app.State, folder *api.DocumentsFolderOutput) error {
	system := deref(folder.System)
	switch {
	case system == systemIntegrations || system == systemIntegration:
		return app.UsageError{Err: st.Locale.Errorf(
			"%s is a folder of the integrations: it can't be renamed, moved or trashed", folder.Name)}
	case folder.System != nil:
		return app.UsageError{Err: st.Locale.Errorf(
			"%s is a folder of the projects: it can't be renamed, moved or trashed", folder.Name)}
	case folder.ReadOnly:
		return app.UsageError{Err: st.Locale.Errorf("%s is in an archived project: it can't change", folder.Name)}
	}
	return nil
}

// hasLevel tells whether the access level has at least want.
func hasLevel(level, want string) bool {
	return slices.Index(accessLevels, level) >= slices.Index(accessLevels, want)
}

// namedFolder is the folder ref names, which can't be the root.
func (o *opened) namedFolder(ctx context.Context, st *app.State, ref string) (*api.DocumentsFolderOutput, error) {
	folder, err := o.r.Folder(ctx, ref)
	if err != nil {
		return nil, err
	}
	if folder == nil {
		return nil, app.UsageError{Err: st.Locale.Errorf("the root is not a folder to change: name one")}
	}
	return folder, nil
}

// subfolder is the folder name in parent (the root when nil): the one
// there, else a new one when create, an error otherwise. new refuses
// one already there.
func (o *opened) subfolder(
	ctx context.Context,
	st *app.State,
	parent *api.DocumentsFolderOutput,
	name string,
	create, isNew bool,
) (*api.DocumentsFolderOutput, error) {
	loc := st.Locale
	var parentID *uuid.UUID
	if parent != nil {
		parentID = &parent.Id
	}
	tree, err := o.r.Tree(ctx, parentID)
	if err != nil {
		return nil, err
	}
	for i := range tree.Folders {
		if strings.EqualFold(tree.Folders[i].Name, name) {
			if isNew {
				return nil, app.UsageError{Err: loc.Errorf("a folder %s is already there", name)}
			}
			return &tree.Folders[i], nil
		}
	}
	if !create {
		return nil, app.UsageError{Err: loc.Errorf("no folder %s: give --parents to create it", name)}
	}
	if parent != nil && closed(parent) {
		return nil, app.UsageError{Err: loc.Errorf("nothing can be created in %s", parent.Name)}
	}
	res, err := o.r.Client().DocumentsFoldersPostWithResponse(ctx,
		&api.DocumentsFoldersPostParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.DocumentsPostFolderInput{Name: name, Parent: parentID})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON201, nil
}

// moveFolder is the action of bp fd move.
func (o *opened) moveFolder(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	folder *api.DocumentsFolderOutput,
) error {
	loc := st.Locale
	if !cmd.IsSet(flagTo) && !cmd.IsSet(flagAfter) && !cmd.IsSet(flagBefore) {
		return app.UsageError{Err: loc.Errorf("give --to, --after or --before")}
	}
	in := api.DocumentsMoveFolderInput{Parent: folder.Parent}
	if cmd.IsSet(flagTo) {
		to, err := o.folder(ctx, cmd.String(flagTo))
		if err != nil {
			return err
		}
		in.Parent = to
	}
	for _, place := range []struct {
		flag string
		id   **uuid.UUID
	}{{flagAfter, &in.After}, {flagBefore, &in.Before}} {
		if !cmd.IsSet(place.flag) {
			continue
		}
		sibling, err := o.namedFolder(ctx, st, cmd.String(place.flag))
		if err != nil {
			return err
		}
		*place.id = &sibling.Id
	}
	res, err := o.r.Client().DocumentsFoldersFolderIdMovePostWithResponse(ctx, folder.Id,
		&api.DocumentsFoldersFolderIdMovePostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	path := refs.PathSeparator + o.r.FolderPath(ctx, res.JSON200)
	return st.Printer.Message(res.JSON200, loc.Get("folder %s moved to %s", folder.Name, path))
}

// folderAccess is the access of folder.
func (o *opened) folderAccess(
	ctx context.Context,
	st *app.State,
	folder *api.DocumentsFolderOutput,
) (*api.DocumentsAccessOutput, error) {
	res, err := o.r.Client().DocumentsFoldersFolderIdAccessGetWithResponse(ctx, folder.Id,
		&api.DocumentsFoldersFolderIdAccessGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200, nil
}

// setFolderAccess is the action of bp fd access set.
func (o *opened) setFolderAccess(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	folder *api.DocumentsFolderOutput,
) error {
	current, err := o.folderAccess(ctx, st, folder)
	if err != nil {
		return err
	}
	restricted, entries, err := o.mergeAccess(ctx, st, cmd, current)
	if err != nil {
		return err
	}
	res, err := o.r.Client().DocumentsFoldersFolderIdAccessPutWithResponse(ctx, folder.Id,
		&api.DocumentsFoldersFolderIdAccessPutParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.DocumentsPutFolderAccessInput{Restricted: restricted, Entries: entries})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(res.JSON200, st.Locale.Get("access of folder %s changed", folder.Name))
}

// trashedFolder is the trashed folder ref names: its id, or its name as
// the trash lists it.
func (o *opened) trashedFolder(ctx context.Context, st *app.State, ref string) (*api.DocumentsFolderOutput, error) {
	trash, err := o.trash(ctx, st)
	if err != nil {
		return nil, err
	}
	return refs.Pick(st.Locale, ref, trash.Folders,
		func(f api.DocumentsFolderOutput) (uuid.UUID, []string) { return f.Id, []string{f.Name} },
		st.Locale.Errorf("no folder %s in the trash of %s: see bp d trash ls", ref, o.ws.Host))
}

// completeTrashedFolders completes the folders of the trash.
func completeTrashedFolders(st *app.State) complete.Func {
	return func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		trash, err := o.trash(ctx, st)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, 0, len(trash.Folders))
		for _, f := range trash.Folders {
			values = append(values, refs.Named(f.Id, f.Name, trashedAt(st.Locale, f.TrashedAt)))
		}
		return values, nil
	}
}
