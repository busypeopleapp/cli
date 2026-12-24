package refs

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
)

// DefaultCalendar names the user's default calendar, which may have no
// name.
const DefaultCalendar = "default"

// Calendars are the calendars in the user's list: their own, the default
// one first, then those they subscribed to or manage.
func (r *Resolver) Calendars(ctx context.Context) ([]api.CalendarsCalendarOutput, error) {
	res, err := r.c.CalendarsGetWithResponse(ctx, &api.CalendarsGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return res.JSON200.List, nil
}

// SharedCalendars are the shared calendars of the workspace, by name.
func (r *Resolver) SharedCalendars(ctx context.Context) ([]api.CalendarsCalendarOutput, error) {
	var list []api.CalendarsCalendarOutput
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.CalendarsCalendarOutput], error) {
			res, err := r.c.CalendarsSharedGetWithResponse(ctx,
				&api.CalendarsSharedGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
			if err != nil {
				return paging.Page[api.CalendarsCalendarOutput]{}, r.st.APIError(r.ws, err)
			}
			return paging.Page[api.CalendarsCalendarOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		}, func(c api.CalendarsCalendarOutput) error {
			list = append(list, c)
			return nil
		})
	return list, err //nolint:wrapcheck // The API's error, or none.
}

// MemberCalendars are the personal calendars of a member, as the user sees
// them.
func (r *Resolver) MemberCalendars(ctx context.Context, member uuid.UUID) ([]api.CalendarsCalendarOutput, error) {
	res, err := r.c.CalendarsMembersUserGetWithResponse(ctx, member,
		&api.CalendarsMembersUserGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return res.JSON200.List, nil
}

// Calendar finds a calendar by id, by name (case ignored) among the user's
// list then the shared ones, or the user's default one.
func (r *Resolver) Calendar(ctx context.Context, ref string) (*api.CalendarsCalendarOutput, error) {
	notFound := r.st.Locale.Errorf("no calendar %s in %s: see bp calendar ls, or --shared", ref, r.ws.Host)
	if id, err := uuid.Parse(ref); err == nil {
		res, errGet := r.c.CalendarsIdGetWithResponse(ctx, id, &api.CalendarsIdGetParams{XBusypeopleWorkspace: r.id})
		return found(r, errGet, jsonOf(res, func() *api.CalendarsCalendarOutput { return res.JSON200 }), notFound)
	}
	keys := func(c api.CalendarsCalendarOutput) (uuid.UUID, []string) {
		names := []string{r.CalendarName(c)}
		if c.Default && MyCalendar(c) {
			names = append(names, DefaultCalendar)
		}
		return c.Id, names
	}
	list, err := r.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(list, func(c api.CalendarsCalendarOutput) bool {
		_, names := keys(c)
		return slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, ref) })
	}) {
		if list, err = r.SharedCalendars(ctx); err != nil {
			return nil, err
		}
	}
	return Pick(r.st.Locale, ref, list, keys, notFound)
}

// CalendarName is what to call a calendar: some have no name to show.
func (r *Resolver) CalendarName(c api.CalendarsCalendarOutput) string {
	switch {
	case c.Name != nil && *c.Name != "":
		return *c.Name
	case MyCalendar(c):
		return r.st.Locale.Get("Default")
	default:
		return r.st.Locale.Get("private calendar")
	}
}

// MyCalendar tells a personal calendar of the user: nobody else manages
// one.
func MyCalendar(c api.CalendarsCalendarOutput) bool {
	return c.Kind == api.Personal && c.CanManage
}

// EventLink is the link of an event in the web app.
func (r *Resolver) EventLink(event, calendar uuid.UUID) Link {
	q := url.Values{"event": {event.String()}, "event_calendar": {calendar.String()}}
	return Link{Kind: KindEvent, ID: event.String(), URL: r.WebLink("/calendar?" + q.Encode())}
}

// CompleteCalendars completes the calendars in the user's list.
func CompleteCalendars(st *app.State) complete.Func {
	return completeCalendars(st, "calendars", (*Resolver).Calendars)
}

// CompleteSharedCalendars completes the shared calendars the user has not
// in their list.
func CompleteSharedCalendars(st *app.State) complete.Func {
	return completeCalendars(st, "calendars/shared",
		func(r *Resolver, ctx context.Context) ([]api.CalendarsCalendarOutput, error) {
			list, err := r.SharedCalendars(ctx)
			return slices.DeleteFunc(list, func(c api.CalendarsCalendarOutput) bool { return c.Subscribed }), err
		})
}

func completeCalendars(
	st *app.State,
	key string,
	read func(r *Resolver, ctx context.Context) ([]api.CalendarsCalendarOutput, error),
) complete.Func {
	return Cached(st, func(*cli.Command) string { return key },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			list, err := read(r, ctx)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, len(list))
			for i, c := range list {
				about := string(c.Kind)
				if c.Description != nil && *c.Description != "" {
					about = *c.Description
				}
				switch {
				case c.Default && MyCalendar(c):
					values[i] = complete.Value{Value: DefaultCalendar, Description: r.CalendarName(c)}
				case c.Name == nil:
					values[i] = complete.Value{Value: c.Id.String(), Description: r.CalendarName(c)}
				default:
					values[i] = Named(c.Id, *c.Name, about)
				}
			}
			return values, nil
		})
}
