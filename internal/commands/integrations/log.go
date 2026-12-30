package integrations

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/paging"
)

const flagFailed = "failed"

// errEnough stops reading pages once there are enough lines.
var errEnough = errors.New("enough lines")

type (
	delivery = api.IntegrationsDeliveryOutput
	call     = api.IntegrationsCallOutput
)

func deliveriesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return logCommand(st, &cli.Command{
		Name:  "deliveries",
		Usage: loc.Get("List what the webhook of an integration was sent, the last event first"),
		Description: loc.Get(
			"Kept 7 days. The answer is the HTTP status of its server, or why it couldn't be reached.",
		),
	}, webhooked, logOf[delivery]{
		failed: loc.Get("only those dropped, or whose last attempt failed"), empty: loc.Get("No delivery."),
		columns: deliveryColumns(st), read: (*opened).deliveries, row: (*opened).deliveryRow,
		id: func(d delivery) uuid.UUID { return d.Event },
	})
}

// logOf is a log of an integration: its lines, those that failed when
// asked, and how they are listed.
type logOf[T any] struct {
	// failed is the usage of --failed, and empty what an empty log says.
	failed, empty string
	columns       []string
	read          func(o *opened, ctx context.Context, i integration, failed bool, opts paging.Options) ([]T, error)
	row           func(o *opened, line T) []string
	id            func(line T) uuid.UUID
}

// logCommand sets the flags and the action of a command listing a log.
func logCommand[T any](
	st *app.State, cmd *cli.Command, fits func(i integration) bool, log logOf[T],
) *cli.Command {
	loc := st.Locale
	cmd.Flags = append(app.ListFlags(loc), &cli.BoolFlag{Name: flagFailed, Usage: log.failed})
	return onOne(st, cmd, fits, func(ctx context.Context, cmd *cli.Command, o *opened, i integration) error {
		opts, err := app.ListOptionsOf(loc, cmd)
		if err != nil {
			return err
		}
		list, err := log.read(o, ctx, i, cmd.Bool(flagFailed), opts.Options)
		if err != nil {
			return err
		}
		w := st.Printer.List(append([]string{loc.Get("ID")}, log.columns...)...).Empty(log.empty)
		for _, line := range list {
			if err = w.Add(line, append([]string{log.id(line).String()}, log.row(o, line)...)...); err != nil {
				return err
			}
		}
		return w.Close(ctx)
	})
}

func webhooked(i integration) bool {
	return i.Delivery == api.IntegrationsIntegrationOutputDeliveryWebhook
}

func (o *opened) deliveries(
	ctx context.Context, i integration, failed bool, opts paging.Options,
) ([]delivery, error) {
	return some(ctx, opts, failed, failedDelivery,
		func(ctx context.Context, rng string) (paging.Page[delivery], error) {
			res, err := o.c.IntegrationsIdDeliveriesGetWithResponse(ctx, i.Id,
				&api.IntegrationsIdDeliveriesGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
			if err != nil {
				return paging.Page[delivery]{}, o.r.APIError(err)
			}
			return page(paging.Body(res.JSON200, res.JSON206).List, res.HTTPResponse), nil
		})
}

func failedDelivery(d delivery) bool {
	return d.State == api.IntegrationsDeliveryOutputStateDropped ||
		d.State == api.IntegrationsDeliveryOutputStatePending && d.Attempts > 0
}

func deliveryColumns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("CREATED"), loc.Get("EVENT"), loc.Get("STATE"), loc.Get("ATTEMPTS"), loc.Get("ANSWER"),
		loc.Get("NEXT TRY"),
	}
}

func (o *opened) deliveryRow(d delivery) []string {
	var answer []string
	if d.LastStatus != nil {
		answer = append(answer, strconv.Itoa(int(*d.LastStatus)))
	}
	next := ""
	if d.NextAttemptAt != nil {
		next = conversation.Moment(o.st.Locale, *d.NextAttemptAt)
	}
	return []string{
		conversation.Moment(o.st.Locale, d.CreatedAt), d.Type, o.deliveryState(d), strconv.Itoa(int(d.Attempts)),
		strings.Join(append(answer, nonEmpty(deref(d.LastError))...), " "), next,
	}
}

func (o *opened) deliveryState(d delivery) string {
	loc := o.st.Locale
	switch d.State {
	case api.IntegrationsDeliveryOutputStateDelivered:
		return loc.Get("delivered")
	case api.IntegrationsDeliveryOutputStatePending:
		return loc.Get("waiting")
	case api.IntegrationsDeliveryOutputStateDropped:
		switch deref(d.DroppedReason) {
		case api.IntegrationsDeliveryOutputDroppedReasonBacklog:
			return loc.Get("dropped: too many waiting")
		case api.IntegrationsDeliveryOutputDroppedReasonExpired:
			return loc.Get("dropped: failed for a day")
		case api.IntegrationsDeliveryOutputDroppedReasonRemoved:
			return loc.Get("dropped: integration removed")
		case api.IntegrationsDeliveryOutputDroppedReasonNoWebhook:
			return loc.Get("dropped: no webhook anymore")
		}
		return loc.Get("dropped")
	}
	return string(d.State)
}

func callsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return logCommand(st, &cli.Command{
		Name:  "calls",
		Usage: loc.Get("List the API calls of an integration, the last first"),
		Description: loc.Get(
			"The route, the scope it needs, the answer and what it was about; never what was sent or answered.",
		),
	}, nil, logOf[call]{
		failed: loc.Get("only those refused or failed"), empty: loc.Get("No call."),
		columns: callColumns(st), read: (*opened).calls, row: (*opened).callRow,
		id: func(c call) uuid.UUID { return c.Id },
	})
}

func (o *opened) calls(ctx context.Context, i integration, failed bool, opts paging.Options) ([]call, error) {
	return some(ctx, opts, failed,
		func(c call) bool { return c.Outcome != api.IntegrationsCallOutputOutcomeOk },
		func(ctx context.Context, rng string) (paging.Page[call], error) {
			res, err := o.c.IntegrationsIdCallsGetWithResponse(ctx, i.Id,
				&api.IntegrationsIdCallsGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
			if err != nil {
				return paging.Page[call]{}, o.r.APIError(err)
			}
			return page(paging.Body(res.JSON200, res.JSON206).List, res.HTTPResponse), nil
		})
}

func callColumns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("AT"), loc.Get("METHOD"), loc.Get("ROUTE"), loc.Get("STATUS"), loc.Get("OUTCOME"), loc.Get("SCOPE"),
		loc.Get("ABOUT"), loc.Get("TOOK"),
	}
}

func (o *opened) callRow(c call) []string {
	about := ""
	if c.Target != nil {
		about = strings.Join([]string{c.Target.Type, c.Target.Id}, " ")
	}
	return []string{
		conversation.Moment(o.st.Locale, c.CreatedAt), c.Method, c.Route, strconv.FormatInt(c.Status, 10), o.outcome(c),
		deref(c.Scope), about, o.st.Locale.Get("%d ms", c.DurationMs),
	}
}

func (o *opened) outcome(c call) string {
	loc := o.st.Locale
	switch c.Outcome {
	case api.IntegrationsCallOutputOutcomeOk:
		return loc.Get("ok")
	case api.IntegrationsCallOutputOutcomeDenied:
		return loc.Get("not allowed")
	case api.IntegrationsCallOutputOutcomeRateLimited:
		return loc.Get("too many calls")
	case api.IntegrationsCallOutputOutcomeClientError:
		return loc.Get("wrong call")
	case api.IntegrationsCallOutputOutcomeServerError:
		return loc.Get("server error")
	}
	return string(c.Outcome)
}

func scopesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "scopes",
		Usage:       loc.Get("List the scopes integrations can ask for"),
		Description: loc.Get("For those who write a manifest. A write scope includes the read one."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("this command takes no argument")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			scopes, err := o.allScopes(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("SCOPE"), loc.Get("WHAT")).Empty(loc.Get("No scope."))
			for _, s := range scopes {
				if err = w.Add(s, s.Scope, s.Description); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func page[T any](items []T, res *http.Response) paging.Page[T] {
	return paging.Page[T]{Items: items, ContentRange: res.Header.Get("Content-Range")}
}

// some reads lines, only those that failed when asked. The API has no
// filter for them: every page is then read until there are enough.
func some[T any](
	ctx context.Context, opts paging.Options, failed bool, isFailed func(T) bool,
	fetch func(ctx context.Context, rng string) (paging.Page[T], error),
) ([]T, error) {
	read := opts
	read.All = opts.All || failed
	list := []T{}
	err := paging.Fetch(ctx, read, fetch, func(item T) error {
		if failed && !isFailed(item) {
			return nil
		}
		list = append(list, item)
		if !opts.All && len(list) == opts.Limit {
			return errEnough
		}
		return nil
	})
	if err != nil && !errors.Is(err, errEnough) {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	return list, nil
}
