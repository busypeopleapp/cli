package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/tui"
)

const (
	pathPlans = "/plans"
	pathPlan  = "/plans/id"

	keyName        = "name"
	keySettings    = "settings"
	keyDescription = "description"
	keyFeatures    = "features"
	keyLimits      = "limits"

	// takenAway is the value of a limit the server takes away.
	takenAway = json.Number("-1")
)

// readOnly are the fields of a plan nobody gives: a file may have them, as
// show --json writes it.
var readOnly = []string{"id", "managed", cmdWorkspaces, "created_at", "updated_at"}

// planBody is a plan as the API's JSON has it: its limits are [json.Number],
// nil when there is none.
type planBody map[string]any

// bodyOf is the body of p.
func bodyOf(st *app.State, p plan) planBody {
	body := planBody{keyName: p.Name, keyDescription: deref(p.Description)}
	for _, a := range allowances(st) {
		body[a.key] = nil
		if n := a.of(p); n != nil {
			body[a.key] = number(*n)
		}
	}
	limits := map[string]any{}
	for key, n := range p.Limits {
		limits[key] = number(n)
	}
	body[keyLimits], body[keyFeatures] = limits, list(p.Features)
	return body
}

func number(n int64) json.Number { return json.Number(strconv.FormatInt(n, 10)) }

func list(texts []string) []any {
	items := make([]any, len(texts))
	for i, text := range texts {
		items[i] = text
	}
	return items
}

// texts are the strings of a list.
func texts(v any) []string {
	items, _ := v.([]any)
	var list []string
	for _, item := range items {
		if text, ok := item.(string); ok {
			list = append(list, text)
		}
	}
	return list
}

// planBody is what --file and the flags of cmd give of a plan: p, when it
// exists. method is that of the request it is for.
func (o *opened) planBody(ctx context.Context, cmd *cli.Command, p *plan, method string) (planBody, error) {
	body, err := o.planFile(cmd, method)
	if err != nil {
		return nil, err
	}
	for _, flag := range []string{keyName, keyDescription} {
		if cmd.IsSet(flag) {
			body[flag] = strings.TrimSpace(cmd.String(flag))
		}
	}
	for _, a := range allowances(o.st) {
		if !cmd.IsSet(a.flag) {
			continue
		}
		n, errRead := a.read(o.st, cmd.String(a.flag))
		if errRead != nil {
			return nil, app.UsageError{Err: o.st.Locale.Errorf("--%s: %v", a.flag, errRead)}
		}
		body[a.key] = n
	}
	if err = o.limitFlags(ctx, cmd, body); err != nil {
		return nil, err
	}
	return body, o.featureFlags(ctx, cmd, p, body)
}

// planFile is the plan --file gives, without what nobody gives; empty
// without the flag.
func (o *opened) planFile(cmd *cli.Command, method string) (planBody, error) {
	loc := o.st.Locale
	if !cmd.IsSet(flagFile) {
		return planBody{}, nil
	}
	text, err := o.st.ReadText(cmd.String(flagFile))
	if err != nil {
		return nil, err //nolint:wrapcheck // It says what failed.
	}
	var body planBody
	_, problems, empty := apicmd.ParseBody(text, func(value any) []string {
		given, ok := value.(map[string]any)
		if !ok {
			return []string{loc.Get("it is not a JSON object")}
		}
		for _, key := range readOnly {
			delete(given, key)
		}
		body = given
		if cmd.Args().Present() && method == http.MethodPost {
			body[keyName] = cmd.Args().First()
		}
		return nil
	})
	if empty {
		return nil, app.UsageError{Err: loc.Errorf("%s is empty", cmd.String(flagFile))}
	}
	if len(problems) > 0 {
		return nil, o.wrongPlan(problems)
	}
	// Its shape is checked before anything is read from it.
	return body, o.checkPlan(method, body)
}

func (o *opened) wrongPlan(problems []string) error {
	return app.UsageError{Err: o.st.Locale.Errorf("this plan can't be sent: %s", strings.Join(problems, "; "))}
}

// checkPlan refuses what the API's document doesn't take.
func (o *opened) checkPlan(method string, body planBody) error {
	path := pathPlans
	if method == http.MethodPatch {
		path = pathPlan
	}
	spec, schema, err := apicmd.BodySchema(method, path)
	if err != nil {
		return err //nolint:wrapcheck // The embedded document's own error.
	}
	if problems := spec.Validate(o.st.Locale, schema, map[string]any(body)); len(problems) > 0 {
		return o.wrongPlan(problems)
	}
	return nil
}

// checkedPlan is body in JSON, once checked.
func (o *opened) checkedPlan(method string, body planBody) ([]byte, error) {
	if err := o.checkPlan(method, body); err != nil {
		return nil, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, o.st.Locale.Errorf("can't write the request: %v", err)
	}
	return data, nil
}

// read is a limit a user gives, nil for none.
func (a allowance) read(st *app.State, text string) (any, error) {
	loc := st.Locale
	text = strings.TrimSpace(text)
	if text == unlimited {
		return nil, nil //nolint:nilnil // No limit.
	}
	if a.size {
		if n, ok := blocks.ParseSize(text); ok {
			return number(n), nil
		}
		return nil, loc.Errorf("%q is not a size: give one such as 500MB or 10GB, or unlimited", text)
	}
	return readNumber(st, text)
}

func readNumber(st *app.State, text string) (any, error) {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 {
		return nil, st.Locale.Errorf("%q is not a whole number, nor unlimited", text)
	}
	return number(n), nil
}

// limitFlags sets the limits --limit gives in body.
func (o *opened) limitFlags(ctx context.Context, cmd *cli.Command, body planBody) error {
	if !cmd.IsSet(flagLimit) {
		return nil
	}
	loc := o.st.Locale
	known, err := o.limits(ctx)
	if err != nil {
		return err
	}
	keys := keysOf(known)
	limits, _ := body[keyLimits].(map[string]any)
	if limits == nil {
		limits = map[string]any{}
	}
	for _, given := range cmd.StringSlice(flagLimit) {
		key, text, ok := strings.Cut(given, "=")
		if !ok {
			return app.UsageError{Err: loc.Errorf("--limit takes a key and a number, as key=10, not %q", given)}
		}
		if key = strings.TrimSpace(key); !slices.Contains(keys, key) {
			return app.UsageError{Err: loc.Errorf("no limit %s: there are %s", key, strings.Join(keys, ", "))}
		}
		n, errRead := o.readLimit(strings.TrimSpace(text))
		if errRead != nil {
			return app.UsageError{Err: loc.Errorf("--%s: %v", flagLimit, errRead)}
		}
		limits[key] = n
	}
	body[keyLimits] = limits
	return nil
}

// readLimit is a limit on a setting a user gives, nil for none.
func (o *opened) readLimit(text string) (any, error) {
	if text == unlimited {
		return nil, nil //nolint:nilnil // No limit.
	}
	return readNumber(o.st, text)
}

func keysOf(entries []planEntry) []string {
	keys := make([]string, len(entries))
	for i, e := range entries {
		keys[i] = e.Key
	}
	return keys
}

// featureFlags sets the features --feature, --add-feature and
// --remove-feature give in body, from those of the file, else of p.
func (o *opened) featureFlags(ctx context.Context, cmd *cli.Command, p *plan, body planBody) error {
	added := slices.Concat(cmd.StringSlice(flagFeature), cmd.StringSlice(flagAddFeature))
	removed := cmd.StringSlice(flagRemoveFeature)
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	known, err := o.features(ctx)
	if err != nil {
		return err
	}
	keys := keysOf(known)
	features := texts(body[keyFeatures])
	if _, given := body[keyFeatures]; !given && p != nil {
		features = slices.Clone(p.Features)
	}
	for i, key := range slices.Concat(added, removed) {
		named := []string{key}
		if key == allFeatures {
			named = keys
		} else if !slices.Contains(keys, key) {
			return app.UsageError{Err: o.st.Locale.Errorf("no feature %s: there are %s", key, strings.Join(keys, ", "))}
		}
		features = slices.DeleteFunc(features, func(f string) bool { return slices.Contains(named, f) })
		if i < len(added) {
			features = append(features, named...)
		}
	}
	body[keyFeatures] = list(features)
	return nil
}

// planChanges are the fields of body that differ from p, as a change
// takes them: a limit taken away is negative, and only the limits on
// settings that change are there.
func planChanges(st *app.State, p plan, body planBody) planBody {
	now, changes := bodyOf(st, p), planBody{}
	for key, value := range body {
		if changed, ok := planChange(key, value, now[key]); ok {
			changes[key] = changed
		}
	}
	return changes
}

// planChange is what a change takes for the value of the field key, unless
// it is what was there.
func planChange(key string, value, was any) (any, bool) {
	switch key {
	case keyName:
		return value, value != nil && value != was
	case keyDescription:
		if value == nil {
			value = ""
		}
		return value, value != was
	case keyFeatures:
		given, before := texts(value), texts(was)
		slices.Sort(given)
		slices.Sort(before)
		return value, value != nil && !slices.Equal(slices.Compact(given), before)
	case keyLimits:
		given, _ := value.(map[string]any)
		before, _ := was.(map[string]any)
		limits := map[string]any{}
		for name, n := range given {
			if changed, ok := limitChange(n, before[name]); ok {
				limits[name] = changed
			}
		}
		return limits, len(limits) > 0
	default:
		return limitChange(value, was)
	}
}

// limitChange is what a change takes for a limit, unless it is what was
// there: takenAway for none.
func limitChange(n, was any) (any, bool) {
	if n == takenAway {
		n = nil
	}
	if n == nil {
		return takenAway, was != nil
	}
	return n, n != was
}

// askPlan asks for everything in a plan, starting from what body has: its
// limits, its features, then its limits on the settings of the
// workspaces.
func (o *opened) askPlan(ctx context.Context, env tui.Env, body planBody) (planBody, error) {
	loc := o.st.Locale
	features, err := o.features(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := o.limits(ctx)
	if err != nil {
		return nil, err
	}
	name, _ := body[keyName].(string)
	description, _ := body[keyDescription].(string)
	limited := allowances(o.st)
	answers := make([]string, len(limited))
	fields := []tui.FormField{
		{Title: loc.Get("Name"), Value: &name, Required: true},
		{Title: loc.Get("Description (optional)"), Value: &description},
	}
	for i, a := range limited {
		if n, ok := body[a.key].(json.Number); ok {
			answers[i] = n.String()
			if bytes, errBytes := n.Int64(); a.size && errBytes == nil {
				answers[i] = blocks.ExactSize(bytes)
			}
		}
		field := tui.FormField{
			Title: loc.Get("%s (optional)", a.title), Value: &answers[i], Check: optional(func(text string) error {
				_, errRead := a.read(o.st, text)
				return errRead
			}),
		}
		if i == 0 {
			field.Description = loc.Get("Leave a limit empty for none.")
		}
		fields = append(fields, field)
	}
	if err = tui.Form(ctx, env, fields); err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	asked := planBody{keyName: strings.TrimSpace(name), keyDescription: strings.TrimSpace(description)}
	for i, a := range limited {
		if asked[a.key], err = answered(
			answers[i],
			func(text string) (any, error) { return a.read(o.st, text) },
		); err != nil {
			return nil, err
		}
	}
	if len(features) > 0 {
		options := make([]tui.Option[string], len(features))
		for i, f := range features {
			options[i] = tui.Option[string]{Label: f.Title, Value: f.Key}
		}
		chosen, errPick := tui.PickMany(ctx, env, loc.Get("Features it includes"), options, texts(body[keyFeatures]))
		if errPick != nil {
			return nil, errPick //nolint:wrapcheck // An aborted form, as is.
		}
		asked[keyFeatures] = list(chosen)
	}
	was, _ := body[keyLimits].(map[string]any)
	asked[keyLimits], err = o.askLimits(ctx, env, settings, was)
	return asked, err
}

// askLimits asks for the limits on settings, starting from was. One taken
// away is nil, and one never set isn't there.
func (o *opened) askLimits(
	ctx context.Context, env tui.Env, settings []planEntry, was map[string]any,
) (map[string]any, error) {
	limits := map[string]any{}
	if len(settings) == 0 {
		return limits, nil
	}
	answers, fields := make([]string, len(settings)), make([]tui.FormField, len(settings))
	for i, s := range settings {
		if n, ok := was[s.Key].(json.Number); ok {
			answers[i] = n.String()
		}
		fields[i] = tui.FormField{
			Title: o.st.Locale.Get("%s (optional)", s.Title), Description: deref(s.Description), Value: &answers[i],
			Check: optional(func(text string) error {
				_, err := o.readLimit(text)
				return err
			}),
		}
	}
	if err := tui.Form(ctx, env, fields); err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	for i, s := range settings {
		n, err := answered(answers[i], o.readLimit)
		if err != nil {
			return nil, err
		}
		if n != nil || was[s.Key] != nil {
			limits[s.Key] = n
		}
	}
	return limits, nil
}

// optional is check for an answer that may be left empty.
func optional(check func(text string) error) func(text string) error {
	return func(text string) error {
		if text = strings.TrimSpace(text); text == "" {
			return nil
		}
		return check(text)
	}
}

// answered is the limit read finds in an answer, nil for an empty one.
func answered(text string, read func(text string) (any, error)) (any, error) {
	if text = strings.TrimSpace(text); text == "" {
		return nil, nil //nolint:nilnil // No limit.
	}
	return read(text)
}

// plansView opens the interactive list of plans, read again with list
// after a change.
func (o *opened) plansView(
	ctx context.Context, env tui.Env, found []plan, list func(ctx context.Context) ([]plan, error),
) error {
	loc := o.st.Locale
	ours := func(p plan) bool { return !p.Managed }
	return tui.Records[plan]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Plans"), Columns: planColumns(o.st), List: list,
		Row: func(p plan) []string { return planRow(o.st, p) },
		Open: func(p plan) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, p.Name, func(ctx context.Context) (string, error) {
				fields, err := o.planFields(ctx, p)
				return output.FieldsMarkdown(fields), err
			}, nil, nil)
		},
		Actions: []tui.RecordAction[plan]{
			{
				Key: "n", Help: loc.Get("new"), Always: true,
				Run: func(ctx context.Context, env tui.Env, _ plan) (string, error) {
					body, err := o.askPlan(ctx, env, planBody{})
					if err != nil {
						return "", err
					}
					p, err := o.postPlan(ctx, body)
					if err != nil {
						return "", err
					}
					return loc.Get("plan %s created", p.Name), nil
				},
			},
			{
				Key: "e", Help: loc.Get("edit"), Enabled: ours,
				Run: func(ctx context.Context, env tui.Env, p plan) (string, error) {
					body, err := o.askPlan(ctx, env, bodyOf(o.st, p))
					if err != nil {
						return "", err
					}
					now, err := o.patchPlan(ctx, p, body)
					if err != nil {
						return "", err
					}
					if now == nil {
						return "", tui.ErrAborted
					}
					return loc.Get("%s changed", now.Name), nil
				},
			},
			{
				Key: "d", Help: loc.Get("delete"), Enabled: ours,
				Run: func(ctx context.Context, env tui.Env, p plan) (string, error) {
					if err := o.st.ConfirmIn(ctx, env, o.deletePlanQuestion(p)); err != nil {
						return "", err //nolint:wrapcheck // An aborted form, as is.
					}
					_, status, err := o.deletePlan(ctx, p)
					return status, err
				},
			},
		},
	}.Show(ctx, env, found)
}
