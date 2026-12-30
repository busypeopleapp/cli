package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The types of a node.
const (
	typeSFU  = "sfu"
	typeTURN = "turn"
)

// stateDraining is the state of a node that gets nothing new; stateActive
// is the other one.
const stateDraining = "draining"

// node is an SFU or a TURN server of the calls.
type node = api.CallnodesNodeOutput

func nodeTypes() []string { return []string{typeSFU, typeTURN} }

func nodesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "nodes",
		Usage: loc.Get("The servers of the calls: the SFUs, which carry them, and the TURN servers, which relay them"),
		Description: loc.Get(
			"A node is named by its name or its id. Registering one gives its key and starts no server; deleting one stops none. To remove a node without cutting calls: bp adm nodes drain <node> --wait, stop its server, then bp adm nodes delete <node>.",
		),
		Commands: []*cli.Command{
			nodeListCommand(st), nodeShowCommand(st), nodeCreateCommand(st), nodeUpdateCommand(st),
			nodeDrainCommand(st), nodeActivateCommand(st), nodeReplaceKeyCommand(st), nodeDeleteCommand(st),
			callKeysCommand(st), rotateKeyCommand(st),
		},
	}
}

func nodeListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the nodes, by name, with their load"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the names. The load is the devices of an SFU, or the relays of a TURN server, out of its capacity. In the interactive mode, a view: Enter shows a node, n registers one, e changes one, x drains one, a puts one back in service, r replaces a key, d deletes one.",
		),
		Flags: append(app.ListFlags(loc), &cli.StringFlag{
			Name: flagType, Usage: loc.Get("only those of this `type`: sfu or turn"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			query, err := nodeQuery(st, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list := func(ctx context.Context) ([]node, error) { return o.findNodes(ctx, query, opts.Options) }
			found, err := list(ctx)
			if err != nil {
				return err
			}
			unused, err := o.unusedSFUs(ctx, found)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return errors.Join(o.nodesView(ctx, env, found, list), o.warnIf(unused, unusedText(st)))
			}
			w := st.Printer.List(nodeColumns(st)...).Empty(loc.Get("No node."))
			for _, n := range found {
				if err = w.Add(n, nodeRow(st, n)...); err != nil {
					return err
				}
			}
			return errors.Join(w.Close(ctx), o.warnIf(unused, unusedText(st)))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagType: complete.Words(nodeTypes()...)}})
}

// nodeQuery is what the search and the flags of cmd ask for.
func nodeQuery(st *app.State, cmd *cli.Command) (api.CallsNodesGetParams, error) {
	query := api.CallsNodesGetParams{}
	if kind := cmd.String(flagType); cmd.IsSet(flagType) {
		if !slices.Contains(nodeTypes(), kind) {
			return query, app.UsageError{
				Err: st.Locale.Errorf("--%s takes one of: %s", flagType, strings.Join(nodeTypes(), ", ")),
			}
		}
		query.Kind = new(api.CallsNodesGetParamsKind(kind))
	}
	if search := strings.Join(cmd.Args().Slice(), " "); search != "" {
		query.Name = &search
	}
	return query, nil
}

// findNodes reads the nodes query asks for, by name.
func (o *opened) findNodes(ctx context.Context, query api.CallsNodesGetParams, opts paging.Options) ([]node, error) {
	query.Order = new(api.CallsNodesGetParamsOrderName)
	return collect(ctx, opts, func(ctx context.Context, rng string) (paging.Page[node], error) {
		p := query
		p.Range = &rng
		res, err := o.c.CallsNodesGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[node]{}, o.failedNodes(err)
		}
		return paging.Page[node]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
}

// sfus are all the SFUs, the embedded one included.
func (o *opened) sfus(ctx context.Context) ([]node, error) {
	return o.findNodes(ctx, api.CallsNodesGetParams{Kind: new(api.CallsNodesGetParamsKindSfu)}, everything())
}

// node is the node ref names: its name or its id.
func (o *opened) node(ctx context.Context, ref string) (*node, error) {
	list, err := o.findNodes(ctx, api.CallsNodesGetParams{}, everything())
	if err != nil {
		return nil, err
	}
	return refs.Pick(o.st.Locale, ref, list, //nolint:wrapcheck // Not found, as is.
		func(n node) (uuid.UUID, []string) { return n.Id, []string{n.Name} },
		o.st.Locale.Errorf("no node %s in %s: see bp adm nodes ls", ref, o.ws.Host))
}

// failedNodes is failed for the routes that name no node: a server without
// them is too old.
func (o *opened) failedNodes(err error) error {
	if errors.Is(err, api.ErrNotFound) {
		return exitcode.New(exitcode.ServerTooOld, o.st.Locale.Errorf(
			"the server of %s is too old: it doesn't register the servers of its calls", o.ws.Host,
		))
	}
	return o.failed(err)
}

// openNode opens the session, and finds the node of the only argument.
func openNode(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *node, error) {
	args, err := st.Args(ctx, cmd, app.Field{
		Title: st.Locale.Get("Node"), Required: true, Complete: named(completeNodes(st)),
	})
	if err != nil {
		return nil, nil, err
	}
	if len(args) != 1 || args[0] == "" {
		return nil, nil, wrongArgs(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	n, err := o.node(ctx, args[0])
	return o, n, err
}

// openOwnNode is openNode, for a change: the embedded SFU has none.
func openOwnNode(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *node, error) {
	o, n, err := openNode(ctx, st, cmd)
	if err == nil && n.Embedded {
		err = exitcode.New(exitcode.Conflict, st.Locale.Errorf(
			"%s is the SFU inside the server: it can't be changed here, only turned off with SFU_EMBEDDED", n.Name,
		))
	}
	return o, n, err
}

// warn tells what to know about a change, on stderr but with --quiet.
func (o *opened) warn(text string) error {
	if o.st.Quiet {
		return nil
	}
	return o.st.Printer.Notice(text) //nolint:wrapcheck // The output's own error.
}

func (o *opened) warnIf(when bool, text string) error {
	if !when {
		return nil
	}
	return o.warn(text)
}

// unusedSFUs tells whether SFUs of found get no call because the one
// inside the server gets them all.
func (o *opened) unusedSFUs(ctx context.Context, found []node) (bool, error) {
	own := func(n node) bool { return n.Kind == typeSFU && !n.Embedded }
	if !slices.ContainsFunc(found, own) ||
		slices.ContainsFunc(found, func(n node) bool { return own(n) && deref(n.AcceptsCalls) }) {
		return false, nil
	}
	all, err := o.sfus(ctx)
	return slices.ContainsFunc(all, embeddedInUse), err
}

func embeddedInUse(n node) bool { return n.Embedded && deref(n.AcceptsCalls) }

func unusedText(st *app.State) string {
	return st.Locale.Get(
		"The SFU inside the server gets all the calls: the other SFUs get none until SFU_EMBEDDED is turned off on the server.",
	)
}

func nodeColumns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("NAME"), loc.Get("TYPE"), loc.Get("STATE"), loc.Get("HEALTH"), loc.Get("LOAD"), loc.Get("CALLS"),
		loc.Get("VERSION"), loc.Get("LAST SEEN"),
	}
}

func nodeRow(st *app.State, n node) []string {
	health := healthText(st, n)
	if n.KeyConflictAt != nil {
		health = st.Locale.Get("%s, key used twice", health)
	}
	return []string{
		n.Name,
		n.Kind,
		nodeState(st, n),
		health,
		loadText(n),
		amount(n.Calls),
		deref(n.Version),
		minute(st.Locale, n.LastSeenAt),
	}
}

func nodeState(st *app.State, n node) string {
	if n.State == stateDraining {
		return st.Locale.Get("draining")
	}
	return st.Locale.Get("active")
}

func healthText(st *app.State, n node) string {
	loc := st.Locale
	switch n.Health {
	case api.CallnodesNodeOutputHealthRegistered:
		return loc.Get("never connected")
	case api.CallnodesNodeOutputHealthUp:
		return loc.Get("connected")
	case api.CallnodesNodeOutputHealthDown:
		return loc.Get("disconnected")
	case api.CallnodesNodeOutputHealthLost:
		return loc.Get("lost")
	default:
		return string(n.Health)
	}
}

// loadText is the devices or the relays of n out of its capacity; a ? when
// they aren't known.
func loadText(n node) string {
	load := n.Devices
	if n.Kind == typeTURN {
		load = n.Relays
	}
	text := amount(load)
	if text == "" {
		text = "?"
	}
	return strings.Join([]string{text, strconv.FormatInt(int64(n.Capacity), 10)}, "/")
}

// amount is n, or nothing when it is unknown.
func amount(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}

// minute is t here, or nothing when there is none.
func minute(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return ""
	}
	return conversation.Moment(loc, *t)
}

func nodeShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdShow,
		Usage:     loc.Get("Show a node and its load"),
		ArgsUsage: loc.Get("<node>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			_, n, err := openNode(ctx, st, cmd)
			if err != nil {
				return err
			}
			return st.Printer.Object(n, nodeFields(st, *n))
		},
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

func nodeFields(st *app.State, n node) []output.Field {
	loc := st.Locale
	yesNo := func(yes bool) string {
		if yes {
			return loc.Get("yes")
		}
		return loc.Get("no")
	}
	load := loc.Get("Devices")
	if n.Kind == typeTURN {
		load = loc.Get("Relays")
	}
	addresses := n.TurnUrls
	if n.Url != nil {
		addresses = []string{*n.Url}
	}
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: n.Id.String()},
		{Label: loc.Get("Name"), Value: n.Name},
		{Label: loc.Get("Type"), Value: n.Kind},
		{Label: loc.Get("Region"), Value: deref(n.Region)},
		{Label: loc.Get("Address"), Value: strings.Join(addresses, "\n")},
		{Label: loc.Get("State"), Value: loc.Get("%s, since %s", nodeState(st, n), minute(loc, &n.StateChangedAt))},
		{Label: loc.Get("Health"), Value: healthText(st, n)},
		{Label: loc.Get("Down since"), Value: minute(loc, n.DownSince)},
		{Label: loc.Get("Last seen"), Value: minute(loc, n.LastSeenAt)},
	}
	if n.AcceptsCalls != nil {
		fields = append(fields, output.Field{Label: loc.Get("Gets new calls"), Value: yesNo(*n.AcceptsCalls)})
	}
	fields = append(fields,
		output.Field{Label: loc.Get("In use"), Value: yesNo(n.InUse)},
		output.Field{Label: loc.Get("Calls"), Value: amount(n.Calls)},
		output.Field{Label: load, Value: loadText(n)},
	)
	if n.BandwidthOut != nil {
		fields = append(fields, output.Field{
			Label: loc.Get("Bandwidth out"), Value: loc.Get("%.1f Mbit/s", float64(*n.BandwidthOut)/1e6),
		})
	}
	// 0 is what a node that doesn't run on Linux gives.
	if deref(n.Cpu) > 0 {
		fields = append(fields, output.Field{Label: loc.Get("Processor"), Value: fmt.Sprintf("%.0f%%", *n.Cpu)})
	}
	fields = append(fields,
		output.Field{Label: loc.Get("Load read"), Value: minute(loc, n.LoadAt)},
		output.Field{Label: loc.Get("Version"), Value: deref(n.Version)},
		output.Field{Label: loc.Get("Public IPs"), Value: strings.Join(n.PublicIps, "\n")},
		output.Field{Label: loc.Get("Notes"), Value: strings.Join(nodeNotes(st, n), "\n")},
	)
	return slices.DeleteFunc(fields, func(f output.Field) bool { return strings.TrimSpace(f.Value) == "" })
}

// nodeNotes are what to know of n beyond its state.
func nodeNotes(st *app.State, n node) []string {
	loc := st.Locale
	var notes []string
	if n.KeyConflictAt != nil {
		notes = append(notes, loc.Get(
			"two servers use its key, seen %s: give each its own node, or replace the key",
			minute(loc, n.KeyConflictAt),
		))
	}
	if n.KeyPending {
		notes = append(notes, loc.Get("its new key wasn't used yet: the previous one still works"))
	}
	if n.Embedded {
		notes = append(notes, loc.Get("the SFU inside the server: it can't be changed here"))
	}
	if n.FromInit {
		notes = append(notes, loc.Get("listed in INIT_CALLS_NODES"))
	}
	return notes
}

// completeNodes completes the names of the nodes.
func completeNodes(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin nodes" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := o.findNodes(ctx, api.CallsNodesGetParams{}, everything())
			values := make([]complete.Value, len(list))
			for i, n := range list {
				values[i] = refs.Named(n.Id, n.Name, strings.Join([]string{n.Kind, nodeState(st, n)}, ", "))
			}
			return values, err
		})
}
