package workspace

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

func domainsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "domains",
		Usage: loc.Get("Prove the email domains of the workspace"),
		Description: loc.Get(
			"The workspace's own identity providers (bp wsp idp) only sign in emails of its verified domains.",
		),
		Commands: []*cli.Command{
			domainsListCommand(st), domainsAddCommand(st), domainsVerifyCommand(st), domainsDeleteCommand(st),
		},
	}
}

func domainsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the domains, and the DNS record that proves each"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.domains(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("DOMAIN"), loc.Get("STATUS"), loc.Get("CHECKED"), loc.Get("TXT RECORD"),
				loc.Get("VALUE")).Empty(loc.Get("No domain: add one with bp wsp domains add."))
			for _, d := range list {
				if err = w.Add(d, d.Domain, domainStatus(st, d.Status), moment(st, d.LastCheckedAt), d.RecordName,
					d.RecordValue); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func domainsAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        verbAdd,
		Usage:       loc.Get("Add a domain, and show the DNS record that proves it"),
		ArgsUsage:   loc.Get("<domain>"),
		Description: loc.Get("Add the TXT record to the domain's DNS, then run bp wsp domains verify."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Domain"), Required: true})
			if err != nil {
				return err
			}
			if err = exactly(st, cmd, args, 1); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesDomainsPostWithResponse(ctx,
				&api.WorkspacesDomainsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.WorkspacesPostDomainInput{Domain: args[0]})
			if err != nil {
				return o.r.APIError(err)
			}
			d := res.JSON201
			if err = st.Printer.Object(d, []output.Field{
				{Label: loc.Get("Domain"), Value: d.Domain},
				{Label: loc.Get("Status"), Value: domainStatus(st, d.Status)},
				{Label: loc.Get("TXT record"), Value: d.RecordName},
				{Label: loc.Get("Value"), Value: d.RecordValue},
			}); err != nil {
				return err
			}
			return st.Printer.Notice(
				loc.Get("Add this TXT record to the domain's DNS, then run bp wsp domains verify %s.", d.Domain),
			)
		},
	}
}

func domainsVerifyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "verify",
		Usage:     loc.Get("Look for the DNS record of a domain, which verifies it"),
		ArgsUsage: loc.Get("<domain>"),
		Description: loc.Get(
			"A new record may take a while to be seen. It is checked again every day: keep it.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, d, err := openDomain(ctx, st, cmd)
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesDomainsDomainIdVerifyPostWithResponse(ctx, d.Id,
				&api.WorkspacesDomainsDomainIdVerifyPostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return o.r.APIError(err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("domain %s verified", d.Domain))
		},
	}, complete.Spec{Args: []complete.Func{completeDomains(st)}})
}

func domainsDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbDelete,
		Aliases:   []string{aliasDelete},
		Usage:     loc.Get("Remove a domain"),
		ArgsUsage: loc.Get("<domain>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, d, err := openDomain(ctx, st, cmd)
			if err != nil {
				return err
			}
			return o.removeDomain(ctx, d)
		},
	}, complete.Spec{Args: []complete.Func{completeDomains(st)}})
}

func (o *opened) removeDomain(ctx context.Context, d *api.WorkspacesDomainOutput) error {
	loc := o.st.Locale
	return o.remove(ctx, d,
		loc.Get("Remove %s? The workspace's identity providers no longer sign in its emails.", d.Domain),
		loc.Get("domain %s removed", d.Domain),
		func() error {
			_, errDelete := o.c.WorkspacesDomainsDomainIdDeleteWithResponse(ctx, d.Id,
				&api.WorkspacesDomainsDomainIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
			return errDelete //nolint:wrapcheck // remove explains it.
		})
}

// openDomain opens the session, and finds the domain of the argument.
func openDomain(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *api.WorkspacesDomainOutput, error) {
	loc := st.Locale
	return openItem(ctx, st, cmd,
		app.Field{Title: loc.Get("Domain"), Required: true, Complete: completeDomains(st)},
		(*opened).domains,
		func(d api.WorkspacesDomainOutput) (uuid.UUID, []string) { return d.Id, []string{d.Domain} },
		func(ref string) error { return loc.Errorf("no domain %s: see bp wsp domains ls", ref) })
}

func (o *opened) domains(ctx context.Context) ([]api.WorkspacesDomainOutput, error) {
	res, err := o.c.WorkspacesDomainsGetWithResponse(ctx,
		&api.WorkspacesDomainsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}

func domainStatus(st *app.State, status string) string {
	loc := st.Locale
	switch status {
	case "pending":
		return loc.Get("to verify")
	case "verified":
		return loc.Get("verified")
	case "suspended":
		return loc.Get("suspended: its record is gone")
	default:
		return status
	}
}

func completeDomains(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "wsp-domains" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.domains(ctx)
			values := make([]complete.Value, len(list))
			for i, d := range list {
				values[i] = complete.Value{Value: d.Domain, Description: domainStatus(st, d.Status)}
			}
			return values, err
		})
}
