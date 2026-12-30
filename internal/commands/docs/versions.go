package docs

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The actions of a block in the changes of a version.
const (
	changeCreate = "create"
	changeUpdate = "update"
	changeDelete = "delete"
)

// change is what a version did to one block of the page.
type change struct {
	Block  string  `json:"block"`
	Action string  `json:"action"`
	From   *string `json:"from,omitempty"`
	To     *string `json:"to,omitempty"`
}

// versionChanges is a version and the changes it made, as bp d versions
// diff prints them in JSON.
type versionChanges struct {
	Version int64    `json:"version"`
	Changes []change `json:"changes"`
}

func versionsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "versions",
		Aliases: []string{"v"},
		Usage:   loc.Get("Read the versions of a page, and restore one"),
		Description: loc.Get(
			"A version is named by its number, as bp d versions ls shows it. Each save of a page is a version; restoring one saves it again as the latest.",
		),
		Commands: []*cli.Command{
			versionsListCommand(st),
			versionShowCommand(st),
			versionDiffCommand(st),
			versionRestoreCommand(st),
		},
	}
}

func versionsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the versions of a page, the latest first"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"WHO saved a version is empty when the server did not keep it yet. CHANGES counts the blocks (paragraphs, headings, list items...) each version added (+), changed (~) and removed (-). In the interactive mode Enter reads a version, ctrl+o previews it with its pictures and d shows its changes.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, _ []string) error {
					versions, err := o.r.PageVersions(ctx, page.Id)
					if err != nil {
						return err
					}
					columns := []string{
						loc.Get("VERSION"), loc.Get("SAVED"), loc.Get("WHO"), loc.Get("VIA"), loc.Get("CHANGES"),
					}
					rows := o.versionRows(ctx, versions)
					if env, views := st.Printer.Views(); views && len(rows) > 0 {
						return o.versionsView(ctx, st, env, page, versions, columns, rows)
					}
					w := st.Printer.List(columns...).Empty(loc.Get("The page has no version yet."))
					for i, v := range versions {
						if err = w.Add(v, rows[i]...); err != nil {
							return err
						}
					}
					return w.Close(ctx)
				})
		},
	}, pageArgs(st))
}

func versionShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Aliases:   []string{"cat"},
		Usage:     loc.Get("Show a version of a page"),
		ArgsUsage: loc.Get("<page> <version>"),
		Description: loc.Get(
			"Rendered in the interactive mode, with its pictures; its Markdown in plain text, and with --raw in every mode. The same as bp d show --version.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagRaw, Usage: loc.Get("prints its Markdown as it is")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 2, versionField(st), //nolint:mnd // A page and a version.
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					n, err := versionNumber(st, args[0])
					if err != nil {
						return err
					}
					text, err := o.r.PageVersion(ctx, page.Id, n)
					if err != nil {
						return err
					}
					return o.printPage(ctx, st, page, text, cmd.Bool(flagRaw), nil)
				})
		},
	}, versionArgs(st))
}

func versionDiffCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "diff",
		Usage:     loc.Get("Show what a version changed, block by block"),
		ArgsUsage: loc.Get("<page> [version]"),
		Description: loc.Get(
			"The blocks (paragraphs, headings, list items...) the version added (+), removed (-) or changed (- before, + after), from the version before it; the latest version by default.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, -1, nil,
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					if len(args) > 1 {
						return usage(st, cmd)
					}
					v, err := o.version(ctx, st, page, args)
					if err != nil {
						return err
					}
					changes := changesOf(v.Diff)
					raw := versionChanges{Version: v.Version, Changes: changes}
					return st.Printer.Markdown(ctx, raw, diffMarkdown(st, v.Version, changes))
				})
		},
	}, versionArgs(st))
}

func versionRestoreCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbRestore,
		Usage:     loc.Get("Restore a version of a page: saved again as its latest version"),
		ArgsUsage: loc.Get("<page> <version>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 2, versionField(st), //nolint:mnd // A page and a version.
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					n, err := versionNumber(st, args[0])
					if err != nil {
						return err
					}
					v, err := o.r.FindVersion(ctx, page.Id, n)
					if err != nil {
						return err
					}
					res, err := o.r.Client().DocumentsDocumentIdVersionsVersionIdRestorePostWithResponse(ctx,
						page.Id, v.Id,
						&api.DocumentsDocumentIdVersionsVersionIdRestorePostParams{
							XBusypeopleWorkspace: o.r.Workspace(),
						})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Message(res.JSON201,
						loc.Get("version %d of page %s restored: now version %d", n, page.Name, res.JSON201.Version))
				})
		},
	}, versionArgs(st))
}

func historyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "history",
		Usage:     loc.Get("Show the history of a block of a page, the latest first"),
		ArgsUsage: loc.Get("<page> <block>"),
		Description: loc.Get(
			"A block is a top-level paragraph, heading, list... of the page, named by its id: the completion lists them with their text.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return withPage(ctx, st, cmd, 2, //nolint:mnd // A page and a block.
				func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field {
					return []app.Field{{Title: loc.Get("Block"), Required: true,
						Complete: func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
							return blockValues(ctx, o, page.Id)
						}}}
				},
				func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error {
					block, err := uuid.Parse(args[0])
					if err != nil {
						return app.UsageError{Err: loc.Errorf(
							"%s is no block id: the completion of bp d history lists the blocks", args[0])}
					}
					res, err := o.r.Client().DocumentsDocumentIdBlocksBlockIdHistoryGetWithResponse(ctx, page.Id, block,
						&api.DocumentsDocumentIdBlocksBlockIdHistoryGetParams{XBusypeopleWorkspace: o.r.Workspace()})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					revisions := res.JSON200.List
					if len(revisions) == 0 {
						return st.Printer.Markdown(ctx, revisions, loc.Get("No history for this block."))
					}
					return st.Printer.Markdown(ctx, revisions, o.historyMarkdown(ctx, revisions))
				})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st), completeBlocks(st)}})
}

// versionsView shows the versions of page in a table: Enter reads one,
// ctrl+o previews it, d shows its changes.
func (o *opened) versionsView(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	page *api.DocumentsDocumentDetailsOutput,
	versions []api.DocumentsVersionMetaOutput,
	columns []string,
	rows [][]string,
) error {
	loc := st.Locale
	title := o.r.PageTitle(ctx, page.Id, page.Name)
	versionTitle := func(row int) string {
		return loc.Get("%s (version %d)", title, versions[row].Version)
	}
	markdown := func(row int) func(ctx context.Context) (string, error) {
		return func(ctx context.Context) (string, error) {
			text, err := o.r.VersionMarkdown(ctx, page.Id, versions[row].Id)
			return text.Markdown, err
		}
	}
	table := tui.NewTable(env, columns, rows).Title(loc.Get("Versions of %s", page.Name)).
		OnOpen(func(row int) tea.Cmd {
			return st.Printer.OpenMarkdown(ctx, env, versionTitle(row), markdown(row),
				refs.PicturePrefixes, o.r.Picture)
		}).
		OnPreview(func(row int) tea.Cmd {
			return st.Printer.PrintMarkdown(ctx, env, versionTitle(row), markdown(row),
				refs.PicturePrefixes, o.r.Picture)
		}).
		Actions(tui.Action{
			Key: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", loc.Get("changes"))),
			Run: func(row int) tea.Cmd {
				diff := diffMarkdown(st, versions[row].Version, changesOf(versions[row].Diff))
				return st.Printer.OpenMarkdown(
					ctx,
					env,
					loc.Get("%s (changes of version %d)", title, versions[row].Version),
					func(context.Context) (string, error) { return diff, nil },
					nil,
					nil,
				)
			},
		})
	_, err := env.Run(ctx, table)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// version returns the version args names, the latest one without it.
func (o *opened) version(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	args []string,
) (*api.DocumentsVersionMetaOutput, error) {
	if len(args) > 0 {
		n, err := versionNumber(st, args[0])
		if err != nil {
			return nil, err
		}
		return o.r.FindVersion(ctx, page.Id, n)
	}
	versions, err := o.r.PageVersions(ctx, page.Id)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, app.UsageError{Err: st.Locale.Errorf("the page %s has no version yet", page.Name)}
	}
	return &versions[0], nil
}

// historyMarkdown writes the revisions of a block: when, who, and its
// text then.
func (o *opened) historyMarkdown(ctx context.Context, revisions []api.DocumentsBlockRevisionOutput) string {
	authors := make([]*uuid.UUID, len(revisions))
	for i, r := range revisions {
		authors[i] = r.CreatedBy
	}
	names := o.authorNames(ctx, authors)
	var b strings.Builder
	for i, r := range revisions {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		who := cmp.Or(names[i], "-")
		if r.ViaApp != nil {
			who = fmt.Sprintf("%s (%s)", who, r.ViaApp.Name)
		}
		text := ""
		if r.Markdown != nil {
			text = strings.TrimSpace(*r.Markdown)
		}
		fmt.Fprintf(&b, "**%s** · %s\n\n%s\n", day(o.loc, r.CreatedAt), who, text)
	}
	return b.String()
}

// versionField asks for the version of a command run without arguments.
func versionField(st *app.State) func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field {
	return func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field {
		return []app.Field{{Title: st.Locale.Get("Version"), Required: true,
			Complete: func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
				return versionValues(ctx, o, page.Id)
			}}}
	}
}

// versionArgs completes <page> <version>.
func versionArgs(st *app.State) complete.Spec {
	return complete.Spec{Args: []complete.Func{refs.CompletePages(st), completeVersions(st)}}
}

// completeVersions completes the versions of the page of the first
// argument.
func completeVersions(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		page, err := o.r.Page(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		return versionValues(ctx, o, page.Id)
	}
}

// versionValues are the versions of the page id, with when they were
// saved.
func versionValues(ctx context.Context, o *opened, id uuid.UUID) ([]complete.Value, error) {
	versions, err := o.r.PageVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, len(versions))
	for i, v := range versions {
		values[i] = complete.Value{Value: strconv.FormatInt(v.Version, 10), Description: day(o.loc, v.CreatedAt)}
	}
	return values, nil
}

// completeBlocks completes the blocks of the page of the first argument.
func completeBlocks(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		page, err := o.r.Page(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		return blockValues(ctx, o, page.Id)
	}
}

// blockValues are the top-level blocks of the page id: their ids, with
// their kind and the start of their text.
func blockValues(ctx context.Context, o *opened, id uuid.UUID) ([]complete.Value, error) {
	blocks, err := o.r.PageBlocks(ctx, id)
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, len(blocks))
	for i, b := range blocks {
		values[i] = complete.Value{Value: b.ID.String(), Description: b.Type + ": " + excerpt(b.Text)}
	}
	return values, nil
}

// excerptLength is how many characters of a text a completion shows.
const excerptLength = 60

// excerpt is the start of text, on one line.
func excerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > excerptLength {
		return string(r[:excerptLength-1]) + "…"
	}
	return text
}

// versionNumber parses the version number ref.
func versionNumber(st *app.State, ref string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(ref, "v"), 10, 64)
	if err != nil || n < 1 {
		return 0, app.UsageError{Err: st.Locale.Errorf("%s is no version number: see bp d versions ls", ref)}
	}
	return n, nil
}

// changesOf reads the changes of a version, in a stable order: added,
// changed then removed blocks, by text.
func changesOf(diff map[string]any) []change {
	changes := make([]change, 0, len(diff))
	for block, entry := range diff {
		data, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		c := change{Block: block}
		if json.Unmarshal(data, &c) != nil {
			continue
		}
		c.Block = block
		changes = append(changes, c)
	}
	order := map[string]int{changeCreate: 0, changeUpdate: 1, changeDelete: 2} //nolint:mnd // Their order.
	slices.SortFunc(changes, func(a, b change) int {
		return cmp.Or(cmp.Compare(order[a.Action], order[b.Action]),
			cmp.Compare(changeText(a), changeText(b)), cmp.Compare(a.Block, b.Block))
	})
	return changes
}

// changeText is the text of a change, after it or else before it.
func changeText(c change) string {
	if c.To != nil {
		return *c.To
	}
	if c.From != nil {
		return *c.From
	}
	return ""
}

// changeCounts sums changes up: +added ~changed -removed.
func changeCounts(changes []change) string {
	var added, changed, removed int
	for _, c := range changes {
		switch c.Action {
		case changeCreate:
			added++
		case changeUpdate:
			changed++
		case changeDelete:
			removed++
		}
	}
	return fmt.Sprintf("+%d ~%d -%d", added, changed, removed)
}

// diffMarkdown writes the changes of version n as a diff in Markdown.
func diffMarkdown(st *app.State, n int64, changes []change) string {
	loc := st.Locale
	if len(changes) == 0 {
		return loc.Get("Version %d changed no block.", n) + "\n"
	}
	var body strings.Builder
	for i, c := range changes {
		if i > 0 {
			body.WriteString("\n")
		}
		if c.From != nil && c.Action != changeCreate {
			writePrefixed(&body, "- ", *c.From)
		}
		if c.To != nil && c.Action != changeDelete {
			writePrefixed(&body, "+ ", *c.To)
		}
	}
	fence := "```"
	for strings.Contains(body.String(), fence) {
		fence += "`"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%sdiff\n%s%s\n", loc.Get("Changes of version %d:", n), fence, body.String(), fence)
	return b.String()
}

// writePrefixed writes each line of text after prefix.
func writePrefixed(b *strings.Builder, prefix, text string) {
	for line := range strings.Lines(strings.TrimRight(text, "\n") + "\n") {
		b.WriteString(prefix)
		b.WriteString(line)
	}
}

// authorNames names each of authors: by their id once they left, and with
// nothing when it isn't known who it was.
func (o *opened) authorNames(ctx context.Context, authors []*uuid.UUID) []string {
	var ids []uuid.UUID
	for _, id := range authors {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	known, _ := o.r.MemberNames(ctx, nil, ids...)
	names := make([]string, len(authors))
	for i, id := range authors {
		if id != nil {
			names[i] = cmp.Or(known[*id], id.String())
		}
	}
	return names
}

// versionRows are the rows of versions in bp d versions ls.
func (o *opened) versionRows(ctx context.Context, versions []api.DocumentsVersionMetaOutput) [][]string {
	authors := make([]*uuid.UUID, len(versions))
	for i, v := range versions {
		authors[i] = v.CreatedBy
	}
	names := o.authorNames(ctx, authors)
	rows := make([][]string, len(versions))
	for i, v := range versions {
		via := ""
		if v.ViaApp != nil {
			via = v.ViaApp.Name
		}
		rows[i] = []string{
			strconv.FormatInt(v.Version, 10), day(o.loc, v.CreatedAt), names[i], via, changeCounts(changesOf(v.Diff)),
		}
	}
	return rows
}
