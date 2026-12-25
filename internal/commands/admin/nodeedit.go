package admin

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagURL      = "url"
	flagTURNURL  = "turn-url"
	flagCapacity = "capacity"
	flagRegion   = "region"
	flagDraining = "draining"
	flagDropOld  = "drop-old"

	// maxCapacity is the largest capacity the server takes.
	maxCapacity = 100_000
)

// draftNode is a node to register, or what one becomes.
type draftNode struct {
	kind, name, region string
	// addresses are the one of an SFU, or those of a TURN server.
	addresses []string
	capacity  int32
	draining  bool
}

func draftOf(n node) draftNode {
	d := draftNode{
		kind: n.Kind, name: n.Name, region: deref(n.Region), addresses: slices.Clone(n.TurnUrls), capacity: n.Capacity,
	}
	if n.Kind == typeSFU {
		d.addresses = []string{deref(n.Url)}
	}
	return d
}

// nodeFlags are the flags create and update share.
func nodeFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagURL, Usage: loc.Get("the `address` of an SFU, in wss:// or ws://")},
		&cli.StringSliceFlag{
			Name:  flagTURNURL,
			Usage: loc.Get("an `address` of a TURN server, in turn: or turns: (repeat it, 8 at most)"),
		},
		&cli.IntFlag{
			Name: flagCapacity,
			Usage: loc.Get(
				"the most devices of an SFU, or relays of a TURN server, that its host takes: a `number`",
			),
		},
		&cli.StringFlag{Name: flagRegion, Usage: loc.Get("where it is, as a `text` for the administrators")},
	}
}

func nodeCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdCreate,
		Aliases:   []string{cmdAdd},
		Usage:     loc.Get("Register an SFU or a TURN server, and get its key"),
		ArgsUsage: loc.Get("<sfu|turn> <name>"),
		Description: loc.Get(
			"An SFU needs --url and --capacity, a TURN server --turn-url and --capacity. It starts no server: start it with the variables shown, which go to the standard output, so that > node.env keeps them. The key is shown only once. Without an argument in the interactive mode, a form.",
		),
		Flags: append(nodeFlags(st), &cli.BoolFlag{
			Name: flagDraining, Usage: loc.Get("gives it nothing until bp adm nodes activate, to check it first"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error { return createNode(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{complete.Words(nodeTypes()...)}})
}

func createNode(ctx context.Context, st *app.State, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	env, views := st.Printer.Views()
	asked := len(args) == 0 && views
	d := &draftNode{draining: cmd.Bool(flagDraining)}
	if !asked {
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return wrongArgs(st, cmd)
		}
		if !slices.Contains(nodeTypes(), args[0]) {
			return app.UsageError{Err: st.Locale.Errorf(
				"no type %s of node: it is one of %s", args[0], strings.Join(nodeTypes(), ", "),
			)}
		}
		d.kind, d.name = args[0], strings.TrimSpace(args[1])
		if err := d.read(st, cmd); err != nil {
			return err
		}
		if err := d.missing(st); err != nil {
			return err
		}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if asked {
		if err = o.askNewNode(ctx, env, d); err != nil {
			return err
		}
	}
	// Read first: once the node is made, nothing may hide its key.
	unused := false
	if d.kind == typeSFU {
		all, errRead := o.sfus(ctx)
		if errRead != nil {
			return errRead
		}
		unused = slices.ContainsFunc(all, embeddedInUse)
	}
	made, err := o.postNode(ctx, *d)
	if err != nil {
		return err
	}
	if err = o.printKey(*made, nodeCreated(st, *d)); err != nil {
		return err
	}
	return errors.Join(o.warnIf(d.kind == typeSFU, allowText(st, d.addresses[0])), o.warnIf(unused, unusedText(st)))
}

// allowText says what browsers need to reach the address of an SFU.
func allowText(st *app.State, address string) string {
	return st.Locale.Get(
		"The web app must allow %s in its Content-Security-Policy (BUSYPEOPLE_SFU_URL): otherwise browsers block the calls of this SFU, even when it is connected.",
		address,
	)
}

// read puts the flags of cmd in d.
func (d *draftNode) read(st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	mine, other := flagURL, flagTURNURL
	if d.kind == typeTURN {
		mine, other = other, mine
	}
	if cmd.IsSet(other) {
		return app.UsageError{Err: loc.Errorf("--%s isn't for a node of the type %s: give --%s", other, d.kind, mine)}
	}
	if cmd.IsSet(mine) {
		d.addresses = []string{cmd.String(flagURL)}
		if d.kind == typeTURN {
			d.addresses = cmd.StringSlice(flagTURNURL)
		}
		if err := d.checkAddresses(st); err != nil {
			return app.UsageError{Err: err}
		}
	}
	if cmd.IsSet(flagCapacity) {
		n, err := readCapacity(st, strconv.Itoa(cmd.Int(flagCapacity)))
		if err != nil {
			return app.UsageError{Err: err}
		}
		d.capacity = n
	}
	if cmd.IsSet(flagRegion) {
		d.region = strings.TrimSpace(cmd.String(flagRegion))
	}
	return nil
}

// missing refuses a node without what it needs.
func (d *draftNode) missing(st *app.State) error {
	var names []string
	if len(d.addresses) == 0 {
		if d.kind == typeTURN {
			names = append(names, "--"+flagTURNURL)
		} else {
			names = append(names, "--"+flagURL)
		}
	}
	if d.capacity == 0 {
		names = append(names, "--"+flagCapacity)
	}
	if len(names) == 0 {
		return nil
	}
	return app.UsageError{
		Err: st.Locale.Errorf("a node of the type %s needs: %s", d.kind, strings.Join(names, ", ")),
	}
}

// checkAddresses refuses those no server of its type has; the server
// checks the rest.
func (d *draftNode) checkAddresses(st *app.State) error {
	loc := st.Locale
	schemes, wrong := []string{"wss://", "ws://"}, loc.Get("the address of an SFU starts with wss:// or ws://")
	if d.kind == typeTURN {
		schemes, wrong = []string{
			"turn:",
			"turns:",
		}, loc.Get(
			"the address of a TURN server starts with turn: or turns:",
		)
	}
	if len(d.addresses) == 0 {
		return errors.New(wrong)
	}
	for i, address := range d.addresses {
		d.addresses[i] = strings.TrimSpace(address)
		if !slices.ContainsFunc(schemes, func(s string) bool { return strings.HasPrefix(d.addresses[i], s) }) {
			return errors.New(wrong)
		}
	}
	return nil
}

func readCapacity(st *app.State, text string) (int32, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 32)
	if err != nil || n < 1 || n > maxCapacity {
		return 0, st.Locale.Errorf("a capacity is a number from 1 to %d", maxCapacity)
	}
	return int32(n), nil
}

// askNewNode asks for the type of a node to register, then for the rest.
func (o *opened) askNewNode(ctx context.Context, env tui.Env, d *draftNode) error {
	loc := o.st.Locale
	kind, err := tui.Pick(ctx, env, loc.Get("What does it do?"), []tui.Option[string]{
		{Label: loc.Get("it carries the calls (SFU)"), Value: typeSFU},
		{Label: loc.Get("it relays the devices that can't reach an SFU (TURN)"), Value: typeTURN},
	})
	if err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	d.kind = kind
	return o.askNode(ctx, env, d, true)
}

// askNode asks for everything in d, starting from what it has.
func (o *opened) askNode(ctx context.Context, env tui.Env, d *draftNode, fresh bool) error {
	loc := o.st.Locale
	addresses, capacity, state := strings.Join(d.addresses, "\n"), "", stateActive
	if d.capacity > 0 {
		capacity = strconv.Itoa(int(d.capacity))
	}
	if d.draining {
		state = stateDraining
	}
	check := func(text string) error {
		return (&draftNode{kind: d.kind, addresses: strings.Fields(text)}).checkAddresses(o.st)
	}
	address := tui.FormField{Title: loc.Get("Address (wss://...)"), Value: &addresses, Required: true, Check: check}
	unit := loc.Get("Capacity: the most devices its host takes")
	if d.kind == typeTURN {
		address.Title, address.Lines = loc.Get("Addresses (turn:...), one a line"), true
		unit = loc.Get("Capacity: the most relays its host takes")
	}
	form := []tui.FormField{
		{Title: loc.Get("Name"), Value: &d.name, Required: true},
		address,
		{Title: unit, Value: &capacity, Required: true, Check: func(text string) error {
			_, err := readCapacity(o.st, text)
			return err
		}},
		{Title: loc.Get("Region (optional)"), Value: &d.region},
	}
	if fresh {
		form = append(form, tui.FormField{
			Title: loc.Get("Once it is connected"), Value: &state, Options: []tui.Option[string]{
				{Label: loc.Get("use it"), Value: stateActive},
				{Label: loc.Get("wait until it is activated, to check it first"), Value: stateDraining},
			},
		})
	}
	if err := tui.Form(ctx, env, form); err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	n, err := readCapacity(o.st, capacity)
	if err != nil {
		return err
	}
	d.name, d.region = strings.TrimSpace(d.name), strings.TrimSpace(d.region)
	d.addresses, d.capacity, d.draining = strings.Fields(addresses), n, state == stateDraining
	return nil
}

func (o *opened) postNode(ctx context.Context, d draftNode) (*api.CallnodesNodeKeyOutput, error) {
	in := api.CallnodesPostInput{Kind: api.CallnodesPostInputKind(d.kind), Name: d.name, Capacity: d.capacity}
	if d.kind == typeTURN {
		in.TurnUrls = &d.addresses
	} else {
		in.Url = &d.addresses[0]
	}
	if d.region != "" {
		in.Region = &d.region
	}
	if d.draining {
		in.State = new(api.CallnodesPostInputStateDraining)
	}
	res, err := o.c.CallsNodesPostWithResponse(ctx, in)
	if err != nil {
		return nil, o.failedNodes(err)
	}
	return res.JSON201, nil
}

func nodeCreated(st *app.State, d draftNode) string {
	loc := st.Locale
	said := loc.Get("node %s registered: start its server with these variables. The key is shown only once.", d.name)
	if d.draining {
		said = strings.Join([]string{said, loc.Get(
			"It gets nothing until bp adm nodes activate %s.", quoted(d.name),
		)}, "\n")
	}
	return said
}

// variables are the ones the server of a node starts with, as in a file of
// variables.
func variables(made api.CallnodesNodeKeyOutput) string {
	prefix := "SFU_"
	if made.Node.Kind == typeTURN {
		prefix = "TURN_"
	}
	return strings.Join([]string{
		prefix + "CONTROL_URL=" + made.ControlUrl,
		prefix + "CONTROL_KEY=" + made.Key,
	}, "\n")
}

// printKey says what was done, then prints the key: on stdout, even with
// --quiet, since it can't be read again.
func (o *opened) printKey(made api.CallnodesNodeKeyOutput, said string) error {
	if err := o.st.Printer.Message(nil, said); err != nil {
		return err //nolint:wrapcheck // The output's own error.
	}
	return o.st.Printer.Value(made, variables(made)) //nolint:wrapcheck // The output's own error.
}

func nodeUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdUpdate,
		Aliases:   []string{aliasEdit},
		Usage:     loc.Get("Change the name, addresses, capacity or region of a node"),
		ArgsUsage: loc.Get("<node>"),
		Description: loc.Get(
			"Only what is given changes; the --turn-url given replace all those it has, and an empty --region clears it. Its type can't change. Without a flag in the interactive mode, a form.",
		),
		Flags: append(
			[]cli.Flag{&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")}}, nodeFlags(st)...,
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return updateNode(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

func updateNode(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	env, views := st.Printer.Views()
	given := slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return cmd.IsSet(f.Names()[0]) })
	if !given && !views {
		return app.UsageError{Err: loc.Errorf(
			"nothing to change: give --name, --url, --turn-url, --capacity or --region",
		)}
	}
	if cmd.IsSet(flagName) && strings.TrimSpace(cmd.String(flagName)) == "" {
		return app.UsageError{Err: loc.Errorf("--%s can't be empty", flagName)}
	}
	o, n, err := openOwnNode(ctx, st, cmd)
	if err != nil {
		return err
	}
	d := draftOf(*n)
	if given {
		if cmd.IsSet(flagName) {
			d.name = strings.TrimSpace(cmd.String(flagName))
		}
		err = d.read(st, cmd)
	} else {
		err = o.askNode(ctx, env, &d, false)
	}
	if err != nil {
		return err
	}
	now, notes, err := o.patchNode(ctx, *n, d)
	if err != nil {
		return err
	}
	if now == nil {
		return st.Printer.Message(n, loc.Get("nothing changed"))
	}
	if err = st.Printer.Message(now, loc.Get("%s changed", now.Name)); err != nil {
		return err
	}
	return o.warnIf(len(notes) > 0, strings.Join(notes, "\n"))
}

// patchNode changes what differs in d from n, and returns what is left to
// do elsewhere; nil when nothing differs.
func (o *opened) patchNode(ctx context.Context, n node, d draftNode) (*node, []string, error) {
	loc, was := o.st.Locale, draftOf(n)
	var in api.CallnodesPatchInput
	if d.name != was.name {
		in.Name = &d.name
	}
	if d.region != was.region {
		in.Region = &d.region
	}
	if d.capacity != was.capacity {
		in.Capacity = &d.capacity
	}
	moved := !slices.Equal(d.addresses, was.addresses)
	switch {
	case moved && d.kind == typeTURN:
		in.TurnUrls = &d.addresses
	case moved:
		in.Url = &d.addresses[0]
	}
	if in == (api.CallnodesPatchInput{}) {
		return nil, nil, nil
	}
	res, err := o.c.CallsNodesIdPatchWithResponse(ctx, n.Id, in)
	if err != nil {
		return nil, nil, o.failed(err)
	}
	var notes []string
	if in.Url != nil {
		notes = append(notes, allowText(o.st, *in.Url))
	}
	if in.Url != nil && deref(res.JSON200.Calls) > 0 {
		notes = append(notes, loc.Get(
			"It has calls: keep the previous address, %s, leading to it until they end.", was.addresses[0],
		))
	}
	return res.JSON200, notes, nil
}

func nodeReplaceKeyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "replace-key",
		Usage:     loc.Get("Give a node a new key"),
		ArgsUsage: loc.Get("<node>"),
		Description: loc.Get(
			"The key it has works until the new one is first used: restart its server with the variables shown, which go to the standard output. Restarting an SFU cuts its calls: drain it first. The key is shown only once.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagDropOld, Usage: loc.Get("for a key that leaked: refuses the one it has at once"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, n, err := openOwnNode(ctx, st, cmd)
			if err != nil {
				return err
			}
			dropOld := cmd.Bool(flagDropOld)
			if err = st.Confirm(ctx, replaceKeyQuestion(st, *n, dropOld)); err != nil {
				return err
			}
			made, err := o.replaceKey(ctx, *n, dropOld)
			if err != nil {
				return err
			}
			if err = o.printKey(*made, loc.Get(
				"%s has a new key: restart its server with these variables. The key is shown only once.", n.Name,
			)); err != nil {
				return err
			}
			return o.warnIf(dropOld && n.Kind == typeTURN, loc.Get(
				"Who had its key could read the secret of the TURN servers too: replace it with bp adm nodes rotate-key turn --drop-old.",
			))
		},
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

func replaceKeyQuestion(st *app.State, n node, dropOld bool) string {
	loc := st.Locale
	switch {
	case !dropOld:
		return loc.Get("Replace the key of %s? The one it has works until the new one is first used.", n.Name)
	case n.Kind == typeSFU:
		return loc.Get(
			"Replace the key of %s, and refuse the one it has at once? Its calls end unless its server is back with the new one within 5 minutes.",
			n.Name,
		)
	default:
		return loc.Get(
			"Replace the key of %s, and refuse the one it has at once? It gets no new device until its server has the new one.",
			n.Name,
		)
	}
}

func (o *opened) replaceKey(ctx context.Context, n node, dropOld bool) (*api.CallnodesNodeKeyOutput, error) {
	in := api.CallnodesPostKeyInput{}
	if dropOld {
		in.DropOld = &dropOld
	}
	res, err := o.c.CallsNodesIdKeyPostWithResponse(ctx, n.Id, in)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}
