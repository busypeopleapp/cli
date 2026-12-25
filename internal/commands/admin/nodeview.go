package admin

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/tui"
)

// nodesView opens the interactive list of nodes, read again with list
// after a change. The keys it gives, and what is left to do elsewhere, are
// shown once it closes.
func (o *opened) nodesView(
	ctx context.Context, env tui.Env, found []node, list func(ctx context.Context) ([]node, error),
) error {
	loc := o.st.Locale
	own := func(n node) bool { return !n.Embedded }
	draining := func(n node) bool { return n.State == stateDraining }
	var after []string
	later := func(name string, made api.CallnodesNodeKeyOutput) {
		after = append(after, strings.Join([]string{
			loc.Get("The variables of %s, shown only once:", name), variables(made),
		}, "\n"))
	}
	err := tui.Records[node]{
		Title: loc.Get("Nodes"), Columns: nodeColumns(o.st), List: list,
		Row: func(n node) []string { return nodeRow(o.st, n) },
		Open: func(n node) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, n.Name, func(context.Context) (string, error) {
				return output.FieldsMarkdown(nodeFields(o.st, n)), nil
			}, nil, nil)
		},
		Actions: []tui.RecordAction[node]{
			{
				Key: "n", Help: loc.Get("new"), Always: true,
				Run: func(ctx context.Context, env tui.Env, _ node) (string, error) {
					d := &draftNode{}
					if err := o.askNewNode(ctx, env, d); err != nil {
						return "", err
					}
					made, err := o.postNode(ctx, *d)
					if err != nil {
						return "", err
					}
					later(d.name, *made)
					if d.kind == typeSFU {
						after = append(after, allowText(o.st, d.addresses[0]))
					}
					return loc.Get("node %s registered: its key is shown when this list closes", d.name), nil
				},
			},
			{
				Key: "e", Help: loc.Get("edit"), Enabled: own,
				Run: func(ctx context.Context, env tui.Env, n node) (string, error) {
					d := draftOf(n)
					if err := o.askNode(ctx, env, &d, false); err != nil {
						return "", err
					}
					now, notes, err := o.patchNode(ctx, n, d)
					if err != nil {
						return "", err
					}
					if now == nil {
						return "", tui.ErrAborted
					}
					after = append(after, notes...)
					return loc.Get("%s changed", now.Name), nil
				},
			},
			{
				Key: "x", Help: loc.Get("drain"), Run: o.drainIn,
				Enabled: func(n node) bool { return own(n) && !draining(n) },
			},
			{
				Key: "a", Help: loc.Get("activate"),
				Enabled: func(n node) bool { return own(n) && draining(n) },
				Run: func(ctx context.Context, _ tui.Env, n node) (string, error) {
					now, err := o.setState(ctx, n, api.CallnodesPatchInputStateActive)
					if err != nil {
						return "", err
					}
					return activatedText(o.st, *now), nil
				},
			},
			{
				Key: "r", Help: loc.Get("replace its key"), Enabled: own,
				Run: func(ctx context.Context, env tui.Env, n node) (string, error) {
					if err := o.st.ConfirmIn(ctx, env, replaceKeyQuestion(o.st, n, false)); err != nil {
						return "", err //nolint:wrapcheck // An aborted form, as is.
					}
					made, err := o.replaceKey(ctx, n, false)
					if err != nil {
						return "", err
					}
					later(n.Name, *made)
					return loc.Get("%s has a new key, shown when this list closes", n.Name), nil
				},
			},
			{Key: "d", Help: loc.Get("delete"), Enabled: own, Run: o.deleteNodeIn},
		},
	}.Show(ctx, env, found)
	return o.showLinks(after, err)
}

// drainIn drains n, once asked when no other SFU gets new calls.
func (o *opened) drainIn(ctx context.Context, env tui.Env, n node) (string, error) {
	last, err := o.lastSFU(ctx, n)
	if err != nil {
		return "", err
	}
	if last {
		question := strings.Join([]string{lastSFUText(o.st), o.st.Locale.Get("Drain %s?", n.Name)}, "\n")
		if err = o.st.ConfirmIn(ctx, env, question); err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
	}
	now, err := o.setState(ctx, n, api.CallnodesPatchInputStateDraining)
	if err != nil {
		return "", err
	}
	return drainedText(o.st, *now), nil
}

// deleteNodeIn deletes n once asked. The question says what it cuts, read
// again first; with --yes, which answers it, a node in use is refused.
func (o *opened) deleteNodeIn(ctx context.Context, env tui.Env, n node) (string, error) {
	res, err := o.c.CallsNodesIdGetWithResponse(ctx, n.Id)
	if err != nil {
		return "", o.failed(err)
	}
	n = *res.JSON200
	if n.InUse && o.st.Yes {
		return "", o.nodeInUse(n)
	}
	warnings, err := o.deletionWarnings(ctx, n)
	if err != nil {
		return "", err
	}
	question := strings.Join(append(warnings, deleteNodeQuestion(o.st, n)), "\n")
	if err = o.st.ConfirmIn(ctx, env, question); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	return o.deleteNode(ctx, n, n.InUse)
}
