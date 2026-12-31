package conversation

import (
	"context"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

// Target is what the button of an action does.
type Target string

// The targets bp knows.
const (
	TargetPage        Target = "page"
	TargetTask        Target = "task"
	TargetChat        Target = "chat"
	TargetEvent       Target = "event"
	TargetProject     Target = "project"
	TargetReminders   Target = "reminders"
	TargetURL         Target = "url"
	TargetSettings    Target = "settings"
	TargetIntegration Target = "integration"
	TargetCallback    Target = "callback"
	// TargetForm opens a form of the bot: package botforms does.
	TargetForm Target = "form"
)

// styleDanger is the style of a button that does something that can't be
// undone.
const styleDanger = "danger"

// Action is a button under the message of a bot.
type Action struct {
	// Number is its place among those of the message, from 1, whoever reads
	// it: the ones left out count.
	Number int
	// Name is what it shows, on one line, safe for a terminal.
	Name string
	// Target is empty for a Disabled button.
	Target Target
	// Disabled is that it only shows its name: it says what happened, in
	// place of a button that was used.
	Disabled bool
	// Danger is that what it does can't be undone.
	Danger bool
	// ID is the item it opens, and Calendar the one of an event.
	ID, Calendar uuid.UUID
	// Task is the number of the task it opens.
	Task int64
	// URL is the address it opens, all ASCII: what is shown is where it goes.
	URL string
	// Key names a callback or a form for its bot.
	Key string
	// ExpiresAt is when it stops working, never when nil.
	ExpiresAt *time.Time
	// Once is that a callback works for one person only, or a form until
	// someone completes it.
	Once bool
	// Used is who used it, nil when nobody did. It stays when the bot gives
	// the button again with the same key; another key makes it work again.
	Used *ActionUse
}

// ActionUse is who used an action, and when; zero for what the server
// doesn't say.
type ActionUse struct {
	By uuid.UUID
	At time.Time
}

// Actions are the buttons of m bp knows, their names in the language of loc
// or in English. One it doesn't know, or that lacks something, is left out.
func Actions(loc i18n.Locale, m *api.ChatsMessageOutput) []Action {
	if m.DeletedAt != nil {
		return nil
	}
	list, _ := deref(m.Payload)["actions"].([]any)
	var actions []Action
	for i, v := range list {
		if a, ok := readAction(loc, v); ok {
			a.Number = i + 1
			actions = append(actions, a)
		}
	}
	return actions
}

// ForAdmins tells whether one of messages has a button only the admins of
// the workspace see.
func ForAdmins(loc i18n.Locale, messages ...api.ChatsMessageOutput) bool {
	for i := range messages {
		for _, a := range Actions(loc, &messages[i]) {
			if a.ForAdmins() {
				return true
			}
		}
	}
	return false
}

// ForAdmins tells whether only the admins of the workspace see a.
func (a *Action) ForAdmins() bool {
	return a.Target == TargetSettings || a.Target == TargetIntegration
}

// Expired tells whether a stopped working.
func (a *Action) Expired() bool {
	return a.ExpiresAt != nil && !a.ExpiresAt.After(time.Now())
}

// Usable tells whether using a may work.
func (a *Action) Usable() bool {
	return !a.Disabled && !a.Expired() && a.Used == nil && (a.Target != TargetURL || a.secure())
}

// Used tells whether someone used a button of m that works once.
func Used(m *api.ChatsMessageOutput) bool {
	list, _ := deref(m.Payload)["actions"].([]any)
	return slices.ContainsFunc(list, func(v any) bool {
		action, _ := v.(map[string]any)
		return action["used"] != nil
	})
}

// Shown are the buttons of m the reader sees.
func (t *Text) Shown(m *api.ChatsMessageOutput) []Action {
	var shown []Action
	for _, a := range Actions(t.Locale, m) {
		if t.Admin || !a.ForAdmins() {
			shown = append(shown, a)
		}
	}
	return shown
}

// Action is the button number n of m, which must work for the user: the
// error says why it doesn't.
func (c Client) Action(ctx context.Context, m *api.ChatsMessageOutput, n int) (*Action, error) {
	loc := c.St.Locale
	list, _ := deref(m.Payload)["actions"].([]any)
	if m.DeletedAt != nil || n < 1 || n > len(list) {
		return nil, exitcode.New(exitcode.NotFound, loc.Errorf("no button %d under the message %d", n, m.Seq))
	}
	for _, a := range Actions(loc, m) {
		if a.Number != n {
			continue
		}
		if a.ForAdmins() {
			admin, err := c.R.Administers(ctx)
			if err != nil {
				return nil, err
			}
			if !admin {
				return nil, exitcode.New(exitcode.Forbidden,
					loc.Errorf("the button %d is for the admins of the workspace", n))
			}
		}
		switch {
		case a.Disabled:
			return nil, exitcode.New(exitcode.Conflict, loc.Errorf("the button %d is disabled", n))
		case a.Used != nil:
			return nil, exitcode.New(exitcode.Conflict, loc.Errorf("the button %d was already used", n))
		case a.Expired():
			return nil, exitcode.New(exitcode.Conflict,
				loc.Errorf("the button %d expired on %s", n, Moment(loc, *a.ExpiresAt)))
		case a.Target == TargetURL && !a.secure():
			return nil, loc.Errorf("the button %d leads to %s, which is not https: bp doesn't open it", n, a.URL)
		}
		return &a, nil
	}
	return nil, loc.Errorf("this bp doesn't know what the button %d does: update it, or use the web app", n)
}

// Opens is what the end of a form opens, target being as the one of a
// button; false when it lacks something, or is of a kind bp doesn't know.
func Opens(target map[string]any) (*Action, bool) {
	a := &Action{}
	if !a.readTarget(target) {
		return nil, false
	}
	switch a.Target {
	case TargetPage, TargetTask, TargetChat, TargetEvent, TargetProject:
		return a, true
	case TargetURL:
		return a, a.secure()
	case TargetReminders, TargetSettings, TargetIntegration, TargetCallback, TargetForm:
	}
	return nil, false
}

// Use does what a, a button of m, does with the server: it tells the bot,
// or makes the link to open. The link is nil for a callback. A form is not
// for it: package botforms opens one.
func (c Client) Use(ctx context.Context, m *api.ChatsMessageOutput, a *Action) (*refs.Link, error) {
	switch a.Target {
	case TargetCallback:
		_, err := c.R.Client().ChatsIdMessagesMessageIdActionsPostWithResponse(ctx, m.Chat, m.Id,
			&api.ChatsIdMessagesMessageIdActionsPostParams{XBusypeopleWorkspace: c.R.Workspace()},
			api.ChatsPostActionInput{Key: a.Key})
		if err != nil {
			return nil, c.St.APIError(c.WS, err)
		}
		return nil, nil //nolint:nilnil // Nothing to open.
	case TargetPage:
		return new(c.R.PageLink(a.ID)), nil
	case TargetTask:
		return new(c.R.TaskLink(a.Task)), nil
	case TargetChat:
		return new(c.R.ChatLink(a.ID)), nil
	case TargetEvent:
		return new(c.R.EventLink(a.ID, a.Calendar)), nil
	case TargetProject:
		return new(c.R.ProjectLink(a.ID.String())), nil
	case TargetReminders:
		return new(c.R.RemindersLink()), nil
	case TargetURL:
		return &refs.Link{Kind: refs.KindURL, URL: a.URL}, nil
	case TargetForm:
		return nil, c.St.Locale.Errorf("the button %d opens a form", a.Number)
	case TargetSettings, TargetIntegration:
	}
	bot, err := c.R.Profile(ctx, deref(m.Author))
	if err != nil {
		return nil, err
	}
	if bot.Integration == uuid.Nil {
		return nil, exitcode.New(exitcode.NotFound,
			c.St.Locale.Errorf("the integration that wrote the message %d is gone", m.Seq))
	}
	if a.Target == TargetIntegration {
		return new(c.R.IntegrationLink(bot.Integration)), nil
	}
	return c.R.IntegrationSettings(ctx, bot.Integration)
}

// Viewable tells whether bp shows what a leads to; only the browser opens
// the others.
func (a *Action) Viewable() bool {
	switch a.Target {
	case TargetPage, TargetTask, TargetChat, TargetEvent, TargetProject, TargetReminders, TargetIntegration:
		return true
	case TargetURL, TargetSettings, TargetCallback, TargetForm:
	}
	return false
}

// Places are the keys that answer where to open what a Viewable button leads
// to: in bp, then on the web.
func Places(loc i18n.Locale) []key.Binding {
	return []key.Binding{
		key.NewBinding(key.WithKeys("o"), key.WithHelp("o", loc.Get("open in bp"))),
		key.NewBinding(key.WithKeys("w"), key.WithHelp("w", loc.Get("open on the web"))),
	}
}

// Command is the command of bp, with its arguments, that shows link, the
// one Use made of a; nil when bp shows none (Viewable).
func (a *Action) Command(link *refs.Link) []string {
	const show = "show"
	switch a.Target {
	case TargetPage:
		return []string{"docs", show, link.ID}
	case TargetTask:
		return []string{"tasks", show, link.ID}
	case TargetChat:
		return []string{"chat", link.ID}
	case TargetEvent:
		return []string{"events", show, link.ID}
	case TargetProject:
		return []string{"projects", show, link.ID}
	case TargetReminders:
		return []string{"reminders"}
	case TargetIntegration:
		return []string{"integrations", show, link.ID}
	case TargetURL, TargetSettings, TargetCallback, TargetForm:
	}
	return nil
}

// Leads says where a leads, or what it does.
func (t *Text) Leads(a *Action) string {
	loc := t.Locale
	switch a.Target {
	case TargetPage:
		return loc.Get("a page")
	case TargetTask:
		return loc.Get("the task #%d", a.Task)
	case TargetChat:
		return loc.Get("a chat")
	case TargetEvent:
		return loc.Get("an event")
	case TargetProject:
		return loc.Get("a project")
	case TargetReminders:
		return loc.Get("my reminders")
	case TargetURL:
		return a.URL
	case TargetSettings:
		return loc.Get("the integration's own settings")
	case TargetIntegration:
		return loc.Get("the integration's page")
	case TargetCallback:
		return loc.Get("tells the bot")
	case TargetForm:
		return loc.Get("a form to fill in")
	}
	return ""
}

// Clean is text on one line, without what would act on the terminal or
// change the order its characters show in: for what a bot names.
func Clean(text string) string {
	return strings.Join(strings.Fields(visible(text)), " ")
}

// CleanLines is Clean for a text of several lines: they stay, with their
// spaces.
func CleanLines(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		// Line by line: a sequence left open hides no more than its line.
		lines[i] = strings.TrimRight(visible(line), " ")
	}
	return strings.Join(lines, "\n")
}

// visible is text without escape sequences, control characters (spaces
// instead) nor what reorders characters.
func visible(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r):
			return ' '
		case unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, ansi.Strip(text))
}

// state says what a says after where it leads: who used it, until when it
// works.
func (t *Text) state(a *Action) string {
	loc := t.Locale
	switch {
	case a.Used != nil && a.Used.By == uuid.Nil:
		return loc.Get("used")
	case a.Used != nil && a.Used.At.IsZero():
		return loc.Get("used by %s", Clean(t.Person(a.Used.By)))
	case a.Used != nil:
		return loc.Get("used by %s, %s", Clean(t.Person(a.Used.By)), Moment(loc, a.Used.At))
	case a.Expired():
		return loc.Get("expired on %s", Moment(loc, *a.ExpiresAt))
	case a.Target == TargetURL && !a.secure():
		return loc.Get("not https: bp doesn't open it")
	case a.ExpiresAt != nil:
		return loc.Get("until %s", Moment(loc, *a.ExpiresAt))
	case a.Once:
		return loc.Get("works once")
	}
	return ""
}

// actions are the lines of the buttons of m, in Markdown, empty without
// any. Their numbers are no list of Markdown's, which would count again.
func (t *Text) actions(m *api.ChatsMessageOutput) string {
	shown := t.Shown(m)
	lines := make([]string, len(shown))
	for i := range shown {
		a := &shown[i]
		number := `\[` + strconv.Itoa(a.Number) + `\] `
		if a.Disabled {
			lines[i] = number + output.Dim(Escape(a.Name), " "+Escape(t.Locale.Get("(disabled)")))
			continue
		}
		leads := Escape(t.Leads(a))
		if a.Target == TargetURL {
			leads = "`" + a.URL + "`"
		}
		name := "**" + Escape(a.Name) + "**"
		if a.Danger {
			name = "⚠ " + name
		}
		lines[i] = number + name + " → " + leads
		if state := t.state(a); state != "" {
			lines[i] += " · *" + Escape(state) + "*"
		}
	}
	hint := ""
	if t.Hint != "" && m.Id == t.Hinted &&
		slices.ContainsFunc(shown, func(a Action) bool { return a.Usable() }) {
		hint = "\n*" + Escape(t.Hint) + "*"
	}
	return strings.Join(lines, "\n") + hint
}

// actionLines are the buttons of m for Line, each in brackets.
func (t *Text) actionLines(m *api.ChatsMessageOutput) []string {
	shown := t.Shown(m)
	lines := make([]string, len(shown))
	for i := range shown {
		a := &shown[i]
		about := a.Name + " → " + t.Leads(a)
		if state := t.state(a); state != "" {
			about += ", " + state
		}
		if a.Disabled {
			about = a.Name + " " + t.Locale.Get("(disabled)")
		}
		lines[i] = "[" + strconv.Itoa(a.Number) + ". " + about + "]"
	}
	return lines
}

// secure tells whether the address of a is an https one that names its site
// only: a name before the site passes for it.
func (a *Action) secure() bool {
	u, err := url.Parse(a.URL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

// usedBy are who used the buttons of m.
func usedBy(m *api.ChatsMessageOutput) []uuid.UUID {
	list, _ := deref(m.Payload)["actions"].([]any)
	var ids []uuid.UUID
	for _, v := range list {
		action, _ := v.(map[string]any)
		if used := readUse(action["used"]); used != nil && used.By != uuid.Nil {
			ids = append(ids, used.By)
		}
	}
	return ids
}

// readAction reads a button, as the server gives it; false when it lacks
// something, such as a target when it isn't disabled, or has one bp doesn't
// know.
func readAction(loc i18n.Locale, v any) (Action, bool) {
	fields, _ := v.(map[string]any)
	names, _ := fields["name"].(map[string]any)
	target, _ := fields["target"].(map[string]any)
	a := Action{Name: Clean(textOf(names, loc.Code()))}
	if a.Name == "" {
		a.Name = Clean(textOf(names, i18n.SourceLocale))
	}
	// Whatever its target: it does nothing.
	if a.Disabled, _ = fields["disabled"].(bool); a.Disabled {
		return a, a.Name != ""
	}
	if a.Name == "" || !a.readTarget(target) {
		return Action{}, false
	}
	a.Danger = textOf(fields, "style") == styleDanger
	if limit := fields["expires_at"]; limit != nil {
		at, ok := moment(limit)
		if !ok {
			return Action{}, false // Not shown as if it had no limit.
		}
		a.ExpiresAt = &at
	}
	if a.Target == TargetCallback || a.Target == TargetForm {
		a.Once, _ = fields["once"].(bool)
		a.Used = readUse(fields["used"])
	}
	return a, true
}

// readTarget reads what a does; false when it lacks something.
func (a *Action) readTarget(target map[string]any) bool {
	a.Target = Target(textOf(target, "type"))
	a.ID, _ = uuid.Parse(textOf(target, "id"))
	switch a.Target {
	case TargetPage, TargetChat, TargetProject:
		return a.ID != uuid.Nil
	case TargetEvent:
		a.Calendar, _ = uuid.Parse(textOf(target, "calendar"))
		return a.ID != uuid.Nil && a.Calendar != uuid.Nil
	case TargetTask:
		n, _ := target["number"].(float64)
		a.Task = int64(n)
		return n >= 1 && n <= math.MaxInt32 && float64(a.Task) == n
	case TargetURL:
		a.URL = address(textOf(target, "url"))
		return a.URL != ""
	case TargetCallback, TargetForm:
		a.Key = textOf(target, "key")
		return a.Key != ""
	case TargetReminders, TargetSettings, TargetIntegration:
		return true
	}
	return false
}

// readUse reads who used a button, nil when nobody did.
func readUse(v any) *ActionUse {
	if v == nil {
		return nil
	}
	fields, _ := v.(map[string]any)
	used := &ActionUse{}
	used.By, _ = uuid.Parse(textOf(fields, "by"))
	used.At, _ = moment(fields["at"])
	return used
}

// address is raw in ASCII, the rest percent-encoded: letters that look like
// others show as what they are. Empty when it is no address.
func address(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return ""
	}
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(u.String()) {
		if c > ' ' && c < 0x7f && c != '`' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0xf])
	}
	return b.String()
}

func textOf(fields map[string]any, key string) string {
	s, _ := fields[key].(string)
	return s
}

func moment(v any) (time.Time, bool) {
	s, _ := v.(string)
	at, err := time.Parse(time.RFC3339, s)
	return at, err == nil
}
