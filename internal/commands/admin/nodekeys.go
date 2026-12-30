package admin

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/tui"
)

// keyRoom is the key that signs the tokens of the calls; typeTURN is the
// one of the TURN servers.
const keyRoom = "room"

// callKey is the state of a key of the calls.
type callKey = api.CallnodesKeyOutput

func callKeyNames() []string { return []string{keyRoom, typeTURN} }

func callKeysCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "keys",
		Usage: loc.Get("Show the state of the keys of the calls, never the keys"),
		Description: loc.Get(
			"room signs the tokens that let devices in the calls, turn the credentials of the TURN servers. Each is replaced by itself from time to time.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.callKeys(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(
				loc.Get("KEY"), loc.Get("CREATED"), loc.Get("NEXT ROTATION"), loc.Get("STATE"),
			).Empty(loc.Get("None."))
			for _, k := range list {
				if err = w.Add(
					k,
					k.Kind,
					minute(loc, k.CreatedAt),
					minute(loc, k.NextRotationAt),
					callKeyText(st, k),
				); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func (o *opened) callKeys(ctx context.Context) ([]callKey, error) {
	res, err := o.c.CallsKeysGetWithResponse(ctx)
	if err != nil {
		return nil, o.failedNodes(err)
	}
	return res.JSON200.List, nil
}

// callKeyText is where the rotation of k is.
func callKeyText(st *app.State, k callKey) string {
	loc := st.Locale
	switch {
	case !k.Rotatable:
		return loc.Get("set by the setting calls.turn_secret: it is never replaced")
	case deref(k.Rotating):
		names := make([]string, len(k.WaitingNodes))
		for i, n := range k.WaitingNodes {
			names[i] = n.Name
		}
		return loc.Get("being replaced: waiting for %s", strings.Join(names, ", "))
	case k.PreviousValidUntil != nil:
		return loc.Get("in use; the previous one works until %s", minute(loc, k.PreviousValidUntil))
	default:
		return loc.Get("in use")
	}
}

func rotateKeyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "rotate-key",
		Usage:     loc.Get("Replace a key of the calls"),
		ArgsUsage: loc.Get("<room|turn>"),
		Description: loc.Get(
			"No call is cut: the previous key works for an hour more once every node has the new one. With --drop-old, for a key that leaked, the previous ones are refused at once, after a confirmation.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagDropOld,
			Usage: loc.Get(
				"refuses the previous keys at once: the devices in a call reconnect (room), or lose their relay within 10 minutes (turn)",
			),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{
				Title: loc.Get("Key"), Required: true, Choices: []tui.Option[string]{
					{Label: loc.Get("room, for the tokens of the calls"), Value: keyRoom},
					{Label: loc.Get("turn, for the credentials of the TURN servers"), Value: typeTURN},
				},
			})
			if err != nil {
				return err
			}
			if len(args) != 1 || !slices.Contains(callKeyNames(), args[0]) {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			dropOld := cmd.Bool(flagDropOld)
			if dropOld {
				if err = o.confirmDropOld(ctx, args[0]); err != nil {
					return err
				}
			}
			k, err := o.rotateKey(ctx, args[0], dropOld)
			if err != nil {
				return err
			}
			return st.Printer.Message(k, loc.Get("the key %s has a new version, %s", k.Kind, callKeyText(st, *k)))
		},
	}, complete.Spec{Args: []complete.Func{complete.Words(callKeyNames()...)}})
}

// confirmDropOld asks before the previous keys of name are refused, once
// it told which nodes would go on with them.
func (o *opened) confirmDropOld(ctx context.Context, name string) error {
	loc := o.st.Locale
	kind, question := api.CallsNodesGetParamsKindSfu, loc.Get(
		"Refuse the previous room keys at once? The devices in a call are cut for a moment, then come back by themselves.",
	)
	if name == typeTURN {
		kind, question = api.CallsNodesGetParamsKindTurn, loc.Get(
			"Refuse the previous turn keys at once? The devices that use a relay lose it within 10 minutes: they find another path, or join again.",
		)
	}
	list, err := o.findNodes(ctx, api.CallsNodesGetParams{Kind: &kind}, everything())
	if err != nil {
		return err
	}
	var away []string
	for _, n := range list {
		if n.Health == api.CallnodesNodeOutputHealthDown || n.Health == api.CallnodesNodeOutputHealthLost {
			away = append(away, n.Name)
		}
	}
	if len(away) > 0 {
		names := strings.Join(away, ", ")
		text := loc.Get("Not connected: %s. The previous keys still work there until it is connected again.", names)
		if name == keyRoom {
			text = loc.Get(
				"Not connected: %s. Until it is connected again, the previous keys still work there, and nobody can join its calls.",
				names,
			)
		}
		if err = o.warn(text); err != nil {
			return err
		}
	}
	return o.st.Confirm(ctx, question) //nolint:wrapcheck // It says what to do.
}

func (o *opened) rotateKey(ctx context.Context, name string, dropOld bool) (*callKey, error) {
	in := api.CallnodesPostRotateInput{}
	if dropOld {
		in.DropOld = &dropOld
	}
	res, err := o.c.CallsKeysKindRotatePostWithResponse(ctx, api.CallsKeysKindRotatePostParamsKind(name), in)
	if err != nil {
		return nil, o.failedNodes(err)
	}
	return res.JSON200, nil
}
