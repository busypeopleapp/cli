package formview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/integration/forms"
	"charm.land/bubbles/v2/key"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/tui"
)

// searchFrom is how many options start a question by searching them.
const searchFrom = 12

// ask asks one input until its answer is right, keeps it, and leaves it on
// the screen.
func (f *Filler) ask(ctx context.Context, step *botforms.Step, it *forms.Item) error {
	for {
		v, err := f.answer(ctx, step, it)
		if err != nil {
			return err
		}
		rule, err := step.Broken(it, v)
		if err != nil {
			return err //nolint:wrapcheck // Says what it is about.
		}
		if rule == "" || f.nothing(it) {
			step.Answer(it.ID, v)
			return f.answered(ctx, step, it)
		}
		if err = f.warn(label(f.Env.Locale, it) + ": " + step.Explain(it, rule)); err != nil {
			return err
		}
	}
}

// nothing tells whether it is a picker whose list, read already, is empty:
// asking again would not end.
func (f *Filler) nothing(it *forms.Item) bool {
	return it.Type.Picker() && len(f.lists[listKey(it)]) == 0
}

func (f *Filler) answer(ctx context.Context, step *botforms.Step, it *forms.Item) (any, error) {
	switch {
	case it.Type == forms.TypeCheckbox || it.Type == forms.TypeSwitch:
		on, _ := step.Value(it).(bool)
		return tui.YesNo(ctx, f.Env, f.title(it), f.about(step, it), on)
	case it.Type == forms.TypeMultiline:
		return f.long(ctx, step, it)
	case it.Type == forms.TypeSelect || it.Type.Picker():
		return f.choose(ctx, step, it)
	}
	return f.typed(ctx, step, it)
}

// typed asks for one line, refused under it as long as it is wrong.
func (f *Filler) typed(ctx context.Context, step *botforms.Step, it *forms.Item) (any, error) {
	loc, before := f.Env.Locale, step.Value(it)
	start := ""
	if before != nil {
		start = conversation.Clean(step.Typed(it, before))
	}
	read := func(typed string) (any, forms.Rule) {
		if before != nil && typed == start {
			return before, "" // Left as it was, even what Clean hides.
		}
		return step.Read(it, typed)
	}
	text := start
	err := tui.Form(ctx, f.Env, []tui.FormField{{
		Title: f.title(it), Description: f.about(step, it), Value: &text,
		Placeholder: botforms.Say(loc, it.Placeholder),
		Check: func(typed string) error {
			v, rule := read(typed)
			if rule == "" {
				var err error
				if rule, err = step.Broken(it, v); err != nil {
					return err //nolint:wrapcheck // Says what it is about.
				}
			}
			if rule != "" {
				return errors.New(step.Explain(it, rule))
			}
			return nil
		},
	}})
	if err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	v, _ := read(text)
	return v, nil
}

// long asks for a text of several lines, written in the user's editor.
func (f *Filler) long(ctx context.Context, step *botforms.Step, it *forms.Item) (any, error) {
	loc := f.Env.Locale
	current, _ := step.Value(it).(string)
	if err := f.text(f.about(step, it)); err != nil {
		return nil, err
	}
	keep := loc.Get("leave it empty")
	if current != "" {
		keep = loc.Get("keep it as it is")
		if err := f.Env.Print(conversation.CleanLines(current)); err != nil {
			return nil, err
		}
	}
	n, err := tui.Choose(ctx, f.Env, f.title(it),
		key.NewBinding(key.WithKeys("e", "enter"), key.WithHelp("e", loc.Get("write it in the editor"))),
		key.NewBinding(key.WithKeys("k"), key.WithHelp("k", keep)))
	if err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	text := current
	if n == 0 {
		if text, err = richtext.Edit(ctx, f.Forms.St, current); err != nil {
			return nil, err //nolint:wrapcheck // Says what it is about.
		}
		text = strings.TrimRight(text, "\r\n") // Editors end the last line.
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil //nolint:nilnil // No answer.
	}
	return text, nil
}

// choose asks for one or some of the options of a select, or of the items
// of a picker.
func (f *Filler) choose(ctx context.Context, step *botforms.Step, it *forms.Item) (any, error) {
	loc := f.Env.Locale
	options, err := f.options(ctx, it)
	if err != nil {
		return nil, err
	}
	if len(options) == 0 {
		return nil, f.warn(f.title(it) + ": " + loc.Get("there is nothing you can choose"))
	}
	var current []string
	for _, id := range ids(step.Value(it)) {
		i := slices.IndexFunc(options, func(o tui.Option[string]) bool { return sameID(o.Value, id) })
		if i >= 0 {
			current = append(current, options[i].Value)
			continue
		}
		if err = f.warn(label(loc, it) + ": " + loc.Get(
			"what was chosen is unavailable: choose again")); err != nil {
			return nil, err
		}
	}
	question := tui.Choices[string]{Title: f.title(it), Description: f.about(step, it), Options: options}
	if it.Multiple {
		chosen, errMany := question.Many(ctx, f.Env, current)
		if errMany != nil || len(chosen) == 0 {
			return nil, errMany //nolint:wrapcheck // An aborted form, as is.
		}
		return chosen, nil
	}
	question.Search = len(options) >= searchFrom
	if !it.Required {
		question.Options = append([]tui.Option[string]{{Label: loc.Get("(none)")}}, options...)
	}
	first := question.Options[0].Value
	if len(current) > 0 {
		first = current[0]
	}
	chosen, err := question.One(ctx, f.Env, first)
	if err != nil || chosen == "" {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	return chosen, nil
}

// title is the label of an input, and whether it can stay empty.
func (f *Filler) title(it *forms.Item) string {
	name := label(f.Env.Locale, it)
	if it.Required || it.Type == forms.TypeCheckbox || it.Type == forms.TypeSwitch {
		return name
	}
	return f.Env.Locale.Get("%s (optional)", name)
}

// about is the help of an input, and how its answer is typed.
func (f *Filler) about(step *botforms.Step, it *forms.Item) string {
	var lines []string
	for _, line := range []string{botforms.SayLines(f.Env.Locale, it.Help), step.Expects(it)} {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// options are what a select or a picker offers; the items of a picker are
// read once.
func (f *Filler) options(ctx context.Context, it *forms.Item) ([]tui.Option[string], error) {
	loc := f.Env.Locale
	if it.Type == forms.TypeSelect {
		options := make([]tui.Option[string], len(it.Options))
		for i, o := range it.Options {
			name := botforms.Say(loc, o.Label)
			if about := botforms.Say(loc, o.Description); about != "" {
				name += " · " + about
			}
			options[i] = tui.Option[string]{Label: name, Value: o.ID}
		}
		return options, nil
	}
	name := listKey(it)
	if list, read := f.lists[name]; read {
		return list, nil
	}
	read := make(chan []tui.Option[string], 1)
	err := tui.RunTask(ctx, f.Env, loc.Get("Reading what you can choose…"),
		func(ctx context.Context, _ func(done, total int64)) error {
			list, err := f.items(ctx, it)
			if err == nil {
				read <- list
			}
			return err
		})
	if err != nil {
		return nil, err //nolint:wrapcheck // Says what it is about.
	}
	if f.lists == nil {
		f.lists = map[string][]tui.Option[string]{}
	}
	f.lists[name] = <-read
	return f.lists[name], nil
}

func listKey(it *forms.Item) string { return string(it.Type) + " " + it.Project }

// items are the items of BusyPeople the person sees, for a picker.
func (f *Filler) items(ctx context.Context, it *forms.Item) ([]tui.Option[string], error) {
	switch it.Type { //nolint:exhaustive // Pickers only.
	case forms.TypeMember:
		return f.members(ctx)
	case forms.TypeChat:
		return f.chats(ctx)
	case forms.TypeProject:
		return f.projects(ctx)
	case forms.TypeLabel:
		return f.labels(ctx, it.Project)
	case forms.TypePage:
		return f.pages(ctx)
	}
	return nil, nil
}

func item(id uuid.UUID, name string) tui.Option[string] {
	return tui.Option[string]{Label: conversation.Clean(name), Value: id.String()}
}

func (f *Filler) members(ctx context.Context) ([]tui.Option[string], error) {
	people, err := f.Forms.R.People(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	list := make([]tui.Option[string], len(people))
	for i, m := range people {
		name := m.Name
		if m.Email != "" && m.Email != name {
			name += " <" + m.Email + ">"
		}
		list[i] = item(m.ID, name)
	}
	return list, nil
}

func (f *Filler) projects(ctx context.Context) ([]tui.Option[string], error) {
	r := f.Forms.R
	var list []tui.Option[string]
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectOutput], error) {
			res, err := r.Client().ProjectsGetWithResponse(ctx,
				&api.ProjectsGetParams{XBusypeopleWorkspace: r.Workspace(), Range: &rng})
			if err != nil {
				return paging.Page[api.ProjectsProjectOutput]{}, r.APIError(err)
			}
			return paging.Page[api.ProjectsProjectOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		}, func(p api.ProjectsProjectOutput) error {
			list = append(list, item(p.Id, p.Name))
			return nil
		})
	return list, err //nolint:wrapcheck // The API's error, or none.
}

func (f *Filler) labels(ctx context.Context, ref string) ([]tui.Option[string], error) {
	r := f.Forms.R
	project, err := uuid.Parse(ref)
	if err != nil {
		return nil, fmt.Errorf("failed to read the project of the labels: %w", err)
	}
	res, err := r.Client().ProjectsIdLabelsGetWithResponse(ctx, project,
		&api.ProjectsIdLabelsGetParams{XBusypeopleWorkspace: r.Workspace()})
	if err != nil {
		return nil, r.APIError(err)
	}
	var list []tui.Option[string]
	for _, c := range res.JSON200.List {
		if c.Values == nil {
			continue
		}
		for _, v := range *c.Values {
			list = append(list, item(v.Id, c.Name+"::"+v.Name))
		}
	}
	return list, nil
}

func (f *Filler) pages(ctx context.Context) ([]tui.Option[string], error) {
	entries, err := f.Forms.R.Walk(ctx, nil, -1)
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	var list []tui.Option[string]
	for _, e := range entries {
		if e.Page != nil {
			list = append(list, item(e.Page.Id, e.Path))
		}
	}
	return list, nil
}

// chats are the chats a bot may be given: those end-to-end encrypted are
// left out, which no bot reads.
func (f *Filler) chats(ctx context.Context) ([]tui.Option[string], error) {
	r := f.Forms.R
	mine, err := r.Chats(ctx, api.ChatsGetParams{WithHidden: new(true)})
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	mine = slices.DeleteFunc(mine, func(c api.ChatsChatOutput) bool { return private.Is(&c) })
	names := r.ChatNames(ctx, mine...)
	list := make([]tui.Option[string], 0, len(mine))
	for _, c := range mine {
		list = append(list, item(c.Id, names[c.Id]))
	}
	public, err := r.Directory(ctx, paging.Options{All: true}, api.ChatsDirectoryGetParams{})
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	for _, c := range public {
		if !c.IsMember && c.Name != nil {
			list = append(list, item(c.Id, "#"+*c.Name))
		}
	}
	return list, nil
}
