package conversation

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
)

// Text writes the messages of chats for people: names for the ids of
// members, Markdown for the terminal. It calls no API: Names comes from
// refs.Resolver.MemberNames, for the ids People gives.
type Text struct {
	Locale i18n.Locale
	// Names are the names of the members, by id.
	Names map[uuid.UUID]string
	// Numbers are those of the messages written, by id, for the ones that
	// answer them; Markdown adds to it.
	Numbers map[uuid.UUID]int64
	// Thread is the first message of the thread shown, when only it is.
	Thread uuid.UUID
	// Voters names who chose each option of the polls.
	Voters bool
	// Admin is that the reader is an admin of the workspace, who has more
	// buttons.
	Admin bool
	// Bot tells whether a member is a bot (refs.Resolver.Bot): only bots dim
	// their messages. None is when nil.
	Bot func(id uuid.UUID) bool
	// Hint is said under the buttons of the message Hinted, when one works:
	// how to use them.
	Hint   string
	Hinted uuid.UUID
}

// NewText returns a Text knowing nobody yet.
func NewText(loc i18n.Locale) *Text {
	return &Text{Locale: loc, Names: map[uuid.UUID]string{}, Numbers: map[uuid.UUID]int64{}}
}

// People are the ids of the members messages show: who wrote them, who they
// name, and who used their buttons.
func People(messages ...api.ChatsMessageOutput) []uuid.UUID {
	var ids []uuid.UUID
	for i := range messages {
		m := &messages[i]
		if m.Author != nil {
			ids = append(ids, *m.Author)
		}
		ids = append(ids, refs.MentionedIDs(deref(m.Body))...)
		by, users := systemPeople(m)
		ids = append(append(append(ids, by...), users...), usedBy(m)...)
	}
	return ids
}

// Person is the name of a member, the id of one gone.
func (t *Text) Person(id uuid.UUID) string {
	if name := t.Names[id]; name != "" {
		return name
	}
	return id.String()
}

// Author is who wrote m, empty for the messages of the chat itself.
func (t *Text) Author(m *api.ChatsMessageOutput) string {
	if m.Author == nil {
		return ""
	}
	return t.Person(*m.Author)
}

// Body is the text of m with the names of the people it mentions, in
// Markdown; what m is when it has no text.
func (t *Text) Body(m *api.ChatsMessageOutput) string {
	loc := t.Locale
	switch {
	case m.DeletedAt != nil:
		return "*" + loc.Get("deleted") + "*"
	case private.Encrypted(m):
		return "*" + private.Label(loc, m) + "*"
	case m.Kind == api.ChatsMessageOutputKindSystem:
		return "*" + t.system(m) + "*"
	case m.Kind == api.ChatsMessageOutputKindCall:
		return "*" + loc.Get("a call") + "*"
	}
	return t.Mentions(deref(m.Body))
}

// Mentions writes the mentions of text as @ and a name.
func (t *Text) Mentions(text string) string {
	return refs.MentionNames(text, t.Names)
}

// Line is m on one line of most characters: its text, its poll's options,
// its files and its buttons.
func (t *Text) Line(m *api.ChatsMessageOutput, most int) string {
	text := t.Body(m)
	if m.Body == nil || *m.Body == "" {
		text = strings.Trim(text, "*") // What m is, not its Markdown.
	}
	parts := []string{text}
	if m.Poll != nil {
		for _, option := range m.Poll.Options {
			parts = append(parts, "["+option.Text+"]")
		}
	}
	for _, f := range deref(m.Files) {
		parts = append(parts, "["+f.Name+"]")
	}
	parts = append(parts, t.actionLines(m)...)
	return refs.MessageLine(strings.Join(parts, " "), most)
}

// Dimmed tells whether m is shown dimmed: its bot did it, once what it asks
// for is done.
func (t *Text) Dimmed(m *api.ChatsMessageOutput) bool {
	dimmed, _ := deref(m.Payload)["dimmed"].(bool)
	return dimmed && m.DeletedAt == nil && m.Author != nil && t.Bot != nil && t.Bot(*m.Author)
}

// Markdown writes messages for reading: who, when and the number of each,
// its text, files and reactions. head, when not nil, adds to who wrote it.
// Those dimmed are marked so (output.DimBlock). The numbers of the messages
// written are kept for those that answer them.
func (t *Text) Markdown(messages []api.ChatsMessageOutput, head func(i int) string) string {
	var b strings.Builder
	for i := range messages {
		m := &messages[i]
		t.Numbers[m.Id] = m.Seq
		if i > 0 {
			b.WriteString("\n")
		}
		title := []string{Moment(t.Locale, m.CreatedAt), number(m.Seq)}
		if author := t.Author(m); author != "" {
			title = slices.Insert(title, 0, "**"+Escape(author)+"**")
		}
		if head != nil {
			title = append(title, head(i))
		}
		blocks := append([]string{strings.Join(append(title, escaped(t.Marks(m))...), " · ")}, t.Blocks(m)...)
		text := strings.Join(blocks, "\n\n")
		if t.Dimmed(m) {
			text = output.DimBlock(text)
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	return b.String()
}

// Marks are what the title of m says after its number.
func (t *Text) Marks(m *api.ChatsMessageOutput) []string {
	loc := t.Locale
	var marks []string
	if m.ThreadRoot != nil && *m.ThreadRoot != t.Thread {
		if n, shown := t.Numbers[*m.ThreadRoot]; shown {
			marks = append(marks, loc.Get("in the thread of %d", n))
		} else {
			marks = append(marks, loc.Get("in a thread"))
		}
	}
	if m.ReplyTo != nil {
		if n, shown := t.Numbers[*m.ReplyTo]; shown {
			marks = append(marks, loc.Get("answers %d", n))
		} else {
			marks = append(marks, loc.Get("answers an earlier message"))
		}
	}
	if m.EditedAt != nil && m.DeletedAt == nil {
		marks = append(marks, loc.Get("edited"))
	}
	if deref(m.Pinned) {
		marks = append(marks, loc.Get("pinned"))
	}
	if m.ViaApp != nil {
		marks = append(marks, loc.Get("with %s", m.ViaApp.Name))
	}
	return marks
}

// Blocks are the paragraphs of m: its text, poll, files, buttons, reactions
// and how many replies its thread has.
func (t *Text) Blocks(m *api.ChatsMessageOutput) []string {
	loc := t.Locale
	var list []string
	if text := strings.TrimSpace(t.Body(m)); text != "" {
		list = append(list, text)
	}
	if m.Poll != nil {
		list = append(list, t.poll(m))
	}
	for _, f := range deref(m.Files) {
		if refs.IsPicture(f.MimeType) {
			list = append(list, "!["+Escape(f.Name)+"]("+refs.ShortFilePrefix+f.Id.String()+")")
			continue
		}
		list = append(list, "📎 "+Escape(f.Name)+" ("+blocks.Size(loc, f.Size)+", `"+f.Id.String()+"`)")
	}
	if buttons := t.actions(m); buttons != "" {
		list = append(list, buttons)
	}
	if reactions := deref(m.Reactions); len(reactions) > 0 {
		texts := make([]string, len(reactions))
		for i, r := range reactions {
			texts[i] = r.Emoji + " " + number(int64(len(r.Users)))
		}
		list = append(list, strings.Join(texts, " · "))
	}
	if n := deref(m.ThreadRepliesCount); n > 0 {
		list = append(list, "*"+loc.GetN("%d reply in its thread", "%d replies in its thread", int(n), n)+"*")
	}
	return list
}

// system says what a message of the chat itself tells.
func (t *Text) system(m *api.ChatsMessageOutput) string {
	loc := t.Locale
	payload := deref(m.Payload)
	event, _ := payload["event"].(string)
	name, _ := payload["name"].(string)
	by, people := systemPeople(m)
	who, users := "", t.people(people)
	if len(by) > 0 {
		who = t.Person(by[0])
	}
	switch event {
	case "members_added":
		return loc.Get("%s added %s", who, users)
	case "member_joined":
		return loc.Get("%s joined", users)
	case "member_left":
		return loc.Get("%s left", users)
	case "member_removed":
		return loc.Get("%s removed %s", who, users)
	case "chat_renamed":
		return loc.Get("%s renamed the chat: %s", who, name)
	case "chat_archived":
		return loc.Get("%s archived the chat", who)
	case "chat_unarchived":
		return loc.Get("%s reopened the chat", who)
	case "poll_closed":
		return loc.Get("%s closed a poll", who)
	case "message_pinned":
		return loc.Get("%s pinned a message", who)
	default:
		return strings.ReplaceAll(event, "_", " ")
	}
}

func (t *Text) people(ids []uuid.UUID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = t.Person(id)
	}
	return strings.Join(names, ", ")
}

// Moment is t in local time.
func Moment(loc i18n.Locale, t time.Time) string {
	return i18n.Moment(loc, t.Local()) //nolint:gosmopolitan // Shown to the user, in their time.
}

// Escape keeps the characters of a name Markdown would read as its own.
func Escape(text string) string {
	return strings.NewReplacer(
		`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, "#", `\#`,
	).Replace(text)
}

// systemPeople are the people a message of the chat itself names: who did
// it, and to whom.
func systemPeople(m *api.ChatsMessageOutput) ([]uuid.UUID, []uuid.UUID) {
	if m.Kind != api.ChatsMessageOutputKindSystem {
		return nil, nil
	}
	ids := func(values ...any) []uuid.UUID {
		var list []uuid.UUID
		for _, v := range values {
			text, _ := v.(string)
			if id, err := uuid.Parse(text); err == nil {
				list = append(list, id)
			}
		}
		return list
	}
	payload := deref(m.Payload)
	users, _ := payload["users"].([]any)
	return ids(payload["by"]), ids(users...)
}

func escaped(texts []string) []string {
	for i := range texts {
		texts[i] = Escape(texts[i])
	}
	return texts
}

func number(n int64) string {
	return strconv.FormatInt(n, 10)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
