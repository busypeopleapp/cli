package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
)

const (
	flagWait    = "wait"
	flagMaxWait = "max-wait"
	flagForce   = "force"

	// firstPoll is how long drain --wait waits before it reads the node
	// again, twice as long each time until lastPoll.
	firstPoll = 250 * time.Millisecond
	lastPoll  = 5 * time.Second
	// maxOutage is how long drain --wait goes on while the server doesn't
	// answer, as during its update.
	maxOutage = 5 * time.Minute
)

func nodeDrainCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "drain",
		Usage:     loc.Get("Stop giving a node new calls, or new relays; those it has go on"),
		ArgsUsage: loc.Get("<node>"),
		Description: loc.Get(
			"People can still join the calls it has. With --wait, it ends well once nothing uses the node: its server can then be stopped. A TURN server stays in use for a minute at least.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagWait, Usage: loc.Get("waits until nothing uses it")},
			&cli.StringFlag{
				Name: flagMaxWait,
				Usage: loc.Get(
					"with --wait, fails after this `duration` (30m, 2h) when it is still in use; no limit by default",
				),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			maxWait, err := maxWaitOf(st, cmd)
			if err != nil {
				return err
			}
			o, n, err := openOwnNode(ctx, st, cmd)
			if err != nil {
				return err
			}
			last, err := o.lastSFU(ctx, *n)
			if err != nil {
				return err
			}
			if err = o.warnIf(last, lastSFUText(st)); err != nil {
				return err
			}
			now, err := o.setState(ctx, *n, api.CallnodesPatchInputStateDraining)
			if err != nil {
				return err
			}
			if cmd.Bool(flagWait) {
				if now, err = o.waitUnused(ctx, *now, maxWait); err != nil {
					return err
				}
			}
			return st.Printer.Message(now, drainedText(st, *now))
		},
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

// maxWaitOf is the --max-wait of cmd, 0 without one.
func maxWaitOf(st *app.State, cmd *cli.Command) (time.Duration, error) {
	if !cmd.IsSet(flagMaxWait) {
		return 0, nil
	}
	if !cmd.Bool(flagWait) {
		return 0, app.UsageError{Err: st.Locale.Errorf("--%s goes with --%s", flagMaxWait, flagWait)}
	}
	d, ok := readDuration(cmd.String(flagMaxWait))
	if !ok || d <= 0 {
		return 0, app.UsageError{Err: st.Locale.Errorf("--%s takes a time such as 90s, 30m or 2h", flagMaxWait)}
	}
	return d, nil
}

// lastSFU tells whether no other SFU than n gets new calls.
func (o *opened) lastSFU(ctx context.Context, n node) (bool, error) {
	if n.Kind != typeSFU {
		return false, nil
	}
	all, err := o.sfus(ctx)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(all, func(other node) bool {
		return other.Id != n.Id && deref(other.AcceptsCalls)
	}), nil
}

func lastSFUText(st *app.State) string {
	return st.Locale.Get("No other SFU gets new calls: nobody can start one until another does.")
}

func (o *opened) setState(ctx context.Context, n node, state api.CallnodesPatchInputState) (*node, error) {
	res, err := o.c.CallsNodesIdPatchWithResponse(ctx, n.Id, api.CallnodesPatchInput{State: &state})
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

func drainedText(st *app.State, n node) string {
	if n.InUse {
		return st.Locale.Get("%s gets nothing new. Don't stop its server yet: %s", n.Name, useText(st, n))
	}
	return st.Locale.Get("nothing uses %s: stop its server, then delete it with bp adm nodes rm %s",
		n.Name, quoted(n.Name))
}

// useText is what uses n.
func useText(st *app.State, n node) string {
	loc := st.Locale
	calls, devices, relays := int(deref(n.Calls)), int(deref(n.Devices)), int(deref(n.Relays))
	switch {
	case n.Kind == typeSFU:
		return loc.Get("%[1]s, %[2]s", loc.GetN("%d call", "%d calls", calls, calls),
			loc.GetN("%d device", "%d devices", devices, devices))
	case relays > 0:
		return loc.GetN("%d relay", "%d relays", relays, relays)
	default:
		return loc.Get("devices may still be opening a relay, for a minute")
	}
}

// waitUnused waits until nothing uses n, which is draining, for maxWait at
// most when it isn't 0.
func (o *opened) waitUnused(ctx context.Context, n node, maxWait time.Duration) (*node, error) {
	loc := o.st.Locale
	start, shown := time.Now(), ""
	pr := o.st.Printer.Progress("", 0)
	defer pr.Done()
	for every := firstPoll; n.InUse && n.State == stateDraining; every = min(2*every, lastPoll) {
		if left := useText(o.st, n); left != shown {
			shown = left
			text := loc.Get("Waiting for %s: %s", n.Name, left)
			pr.SetLabel(text)
			if err := o.warnIf(o.st.Printer.Mode() == output.Plain, text); err != nil {
				return nil, err
			}
		}
		if maxWait > 0 {
			every = min(every, maxWait-time.Since(start))
		}
		if every <= 0 {
			return nil, exitcode.New(exitcode.Conflict, loc.Errorf(
				"%s is still in use after %s: %s. It still gets nothing new", n.Name, writeDuration(maxWait), shown,
			))
		}
		now, err := o.readAgain(ctx, n, every)
		if err != nil {
			return nil, err
		}
		n = *now
	}
	if n.State != stateDraining {
		return nil, exitcode.New(exitcode.Conflict, loc.Errorf(
			"%s was put back in service: don't stop its server", n.Name,
		))
	}
	return &n, nil
}

// readAgain reads n after a while, and once more after each time the
// server doesn't answer, for maxOutage at most.
func (o *opened) readAgain(ctx context.Context, n node, after time.Duration) (*node, error) {
	for start := time.Now(); ; after = lastPoll {
		select {
		case <-ctx.Done():
			return nil, ctx.Err() //nolint:wrapcheck // Stopped by the user.
		case <-time.After(after):
		}
		res, err := o.c.CallsNodesIdGetWithResponse(ctx, n.Id)
		if err == nil {
			return res.JSON200, nil
		}
		if ctx.Err() != nil || !outage(err) || time.Since(start) > maxOutage {
			return nil, o.failed(err)
		}
	}
}

// outage tells whether err may go away by itself: no answer, or one of a
// server that can't work for now.
func outage(err error) bool {
	if answer, ok := errors.AsType[*api.APIError](err); ok {
		return answer.Status >= http.StatusInternalServerError || answer.Status == http.StatusTooManyRequests
	}
	return true
}

func nodeActivateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "activate",
		Usage:     loc.Get("Put a node that was drained back in service"),
		ArgsUsage: loc.Get("<node>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, n, err := openOwnNode(ctx, st, cmd)
			if err != nil {
				return err
			}
			now, err := o.setState(ctx, *n, api.CallnodesPatchInputStateActive)
			if err != nil {
				return err
			}
			unused, err := o.unusedSFUs(ctx, []node{*now})
			if err != nil {
				return err
			}
			return errors.Join(st.Printer.Message(now, activatedText(st, *now)), o.warnIf(unused, unusedText(st)))
		},
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

func activatedText(st *app.State, n node) string {
	if n.Health != api.CallnodesNodeOutputHealthUp {
		return st.Locale.Get("%s is in service, once its server is connected", n.Name)
	}
	return st.Locale.Get("%s is in service", n.Name)
}

func nodeDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdDelete,
		Aliases:   []string{aliasDelete},
		Usage:     loc.Get("Delete a node nothing uses"),
		ArgsUsage: loc.Get("<node>"),
		Description: loc.Get(
			"Drain it first. Its server isn't stopped, but can no longer connect. --yes answers the question; it never ends calls: only --force does.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagForce, Usage: loc.Get("deletes it even in use, which ends its calls, or cuts its relays"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			force := cmd.Bool(flagForce)
			o, n, err := openOwnNode(ctx, st, cmd)
			if err != nil {
				return err
			}
			if n.InUse && !force {
				return o.nodeInUse(*n)
			}
			warnings, err := o.deletionWarnings(ctx, *n)
			if err != nil {
				return err
			}
			for _, text := range warnings {
				if err = o.warn(text); err != nil {
					return err
				}
			}
			if err = st.Confirm(ctx, deleteNodeQuestion(st, *n)); err != nil {
				return err
			}
			said, err := o.deleteNode(ctx, *n, force)
			if err != nil {
				return err
			}
			return st.Printer.Message(n, said)
		},
	}, complete.Spec{Args: []complete.Func{completeNodes(st)}})
}

func (o *opened) nodeInUse(n node) error {
	return exitcode.New(exitcode.Conflict, o.st.Locale.Errorf(
		"%[1]s is in use: %[2]s. Wait until nothing uses it with bp adm nodes drain %[3]s --wait, or cut them with --force",
		n.Name,
		useText(o.st, n),
		quoted(n.Name),
	))
}

// deletionWarnings are what deleting n leaves to do.
func (o *opened) deletionWarnings(ctx context.Context, n node) ([]string, error) {
	loc := o.st.Locale
	var warnings []string
	if n.FromInit {
		warnings = append(warnings, loc.Get(
			"%s is listed in INIT_CALLS_NODES: take it out of there too, or the next server init registers it again.",
			n.Name,
		))
	}
	if n.Kind != typeTURN {
		return warnings, nil
	}
	keys, err := o.callKeys(ctx)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(keys, func(k callKey) bool { return k.Kind == typeTURN && !k.Rotatable }) {
		warnings = append(warnings, loc.Get(
			"%s keeps the secret of the TURN servers, which the setting calls.turn_secret sets: it works until you change that setting.",
			n.Name,
		))
	}
	return warnings, nil
}

func deleteNodeQuestion(st *app.State, n node) string {
	loc := st.Locale
	switch {
	case !n.InUse:
		return loc.Get("Delete %s?", n.Name)
	case n.Kind == typeSFU:
		return loc.Get("Delete %s, and end its calls at once (%s)?", n.Name, useText(st, n))
	default:
		return loc.Get("Delete %s, and cut its relays at once (%s)?", n.Name, useText(st, n))
	}
}

// deleteNode deletes n, and says so; with force, even in use.
func (o *opened) deleteNode(ctx context.Context, n node, force bool) (string, error) {
	params := &api.CallsNodesIdDeleteParams{}
	if force {
		params.Force = &force
	}
	_, err := o.c.CallsNodesIdDeleteWithResponse(ctx, n.Id, params)
	if answer, ok := errors.AsType[*api.APIError](err); ok && answer.Type == "CallNodeInUse" {
		// In use since it was read: the error says by what.
		var use struct {
			Calls   *int64 `json:"calls"`
			Devices *int64 `json:"devices"`
			Relays  *int64 `json:"relays"`
		}
		if json.Unmarshal(answer.Data, &use) == nil {
			n.Calls, n.Devices, n.Relays = use.Calls, use.Devices, use.Relays
		}
		return "", o.nodeInUse(n)
	}
	if err != nil {
		return "", o.failed(err)
	}
	said := o.st.Locale.Get("node %s deleted", n.Name)
	if n.Health != api.CallnodesNodeOutputHealthRegistered {
		said = strings.Join([]string{said, o.st.Locale.Get(
			"Its server is only disconnected: stop it on its host if it still runs.",
		)}, "\n")
	}
	return said, nil
}
