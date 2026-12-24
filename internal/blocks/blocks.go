// Package blocks turns the rich Markdown of BusyPeople (pages, task
// descriptions, comments) into Markdown a terminal renderer shows well:
// its x-busypeople: links become names, its widgets text tables, counts,
// progress bars and cards, and the syntax Glamour doesn't know (callouts,
// details, [TOC], linked to-dos, highlight, underline, <br> in tables)
// its closest Markdown, a formula in a line its Unicode text. Diagrams,
// math blocks and custom emoji keep their source; pictures are left to output.Printer.MarkdownPictures.
package blocks

import (
	"context"
	"regexp"
	"strings"
	"time"

	"busypeople.tech/cli/internal/i18n"
)

// The kinds of x-busypeople: links.
const (
	KindFile    = "file"
	KindMember  = "member"
	KindGroup   = "group"
	KindPage    = "page"
	KindTask    = "task"
	KindProject = "project"
	KindMessage = "message"
	KindEvent   = "event"
)

// Scheme starts the links of BusyPeople's Markdown:
// x-busypeople:<kind>:<domain>:<workspace>:<id>.
const Scheme = "x-busypeople:"

// Source looks up what the links of a text name. A lookup that fails
// returns false, or an error, and the text shows its alternative.
type Source interface {
	// Target reads a link of the workspace: its kind and id; false for
	// any other link, of another workspace or instance included.
	Target(link string) (kind, id string, ok bool)
	// Prefetch reads what refs name at once, before the lookups below,
	// which then answer from what it read.
	Prefetch(ctx context.Context, refs []Ref)
	// Name is the name of a member, group, page or project.
	Name(ctx context.Context, kind, id string) (string, bool)
	// Task is a task, by id.
	Task(ctx context.Context, id string) (Task, bool)
	// Project is a project, by id.
	Project(ctx context.Context, id string) (Project, bool)
	// File is an attached file, by id.
	File(ctx context.Context, id string) (File, bool)
	// Event is an event, by id, an occurrence's time after a / when set.
	Event(ctx context.Context, id string) (Event, bool)
	// Message is a message of a chat, by id.
	Message(ctx context.Context, id string) (Message, bool)
	// Tasks lists the tasks of a project, or the sub-tasks of a task,
	// filtered as a widget's settings say.
	Tasks(ctx context.Context, q Query) ([]Task, error)
	// Milestones lists the milestones of a project.
	Milestones(ctx context.Context, project string) ([]Milestone, error)
	// Settings are the settings of the widgets of markdown, in order, when
	// known: a widget's settings are in its page's content, not in its
	// Markdown.
	Settings(markdown string) []map[string]any
}

// Ref is what a link names: its kind and id.
type Ref struct {
	Kind, ID string
}

// Message is a message of a chat.
type Message struct {
	Author, Chat, Body string
	At                 time.Time
	// Private is a message of an end-to-end encrypted chat, which pages
	// never quote: nothing else of it is known.
	Private bool
}

// Task is a task, its references resolved to names.
type Task struct {
	ID        string
	Number    int64
	Name      string
	Status    string
	Assignee  string
	Milestone string
	Labels    []string
	Due       *time.Time
	Done      bool
	// SubTasks and SubTasksDone count its sub-tasks.
	SubTasks, SubTasksDone int64
}

// Project is a project.
type Project struct {
	Name, Slug, Description string
	OpenTasks, Members      int64
}

// File is an attached file.
type File struct {
	Name string
	Size int64
}

// Event is an event of a calendar.
type Event struct {
	Title, Location string
	Start, End      time.Time
	AllDay          bool
}

// Milestone is a milestone of a project.
type Milestone struct {
	Name string
	Done bool
}

// Query is what a task widget lists: the tasks of Project, or the
// sub-tasks of Parent, filtered by Settings (the widget's settings, as
// GET /projects/{id}/tasks reads them); All lists every task, done ones
// included, up to a bound, for counts and progress.
type Query struct {
	Project, Parent string
	Settings        map[string]any
	All             bool
}

// Render rewrites markdown for the terminal, its texts in loc's language.
func Render(ctx context.Context, src Source, loc i18n.Locale, markdown string) string {
	if src == nil || !needsRender(markdown) {
		return markdown
	}
	r := &renderer{ctx: ctx, src: src, loc: loc, settings: src.Settings(markdown)}
	src.Prefetch(ctx, r.refs(markdown))
	return r.render(markdown)
}

// refs are the targets of the links of markdown, each once.
func (r *renderer) refs(markdown string) []Ref {
	var refs []Ref
	seen := map[Ref]bool{}
	for _, m := range linkInline.FindAllStringSubmatch(markdown, -1) {
		kind, id, ok := r.src.Target(m[3])
		ref := Ref{Kind: kind, ID: id}
		if ok && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	for _, m := range todoRef.FindAllStringSubmatch(markdown, -1) {
		ref := Ref{Kind: KindTask, ID: m[1]}
		if !strings.HasPrefix(m[1], "#") && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	return refs
}

// needsRender tells whether markdown holds anything Render changes.
func needsRender(markdown string) bool {
	for _, s := range []string{Scheme, "[!", "<details", "<summary", "[TOC]", "{task=", "==", "<u>", "<br>", "$"} {
		if strings.Contains(markdown, s) {
			return true
		}
	}
	return false
}

// renderer rewrites one text.
type renderer struct {
	ctx      context.Context //nolint:containedctx // One render, its lookups under ctx.
	src      Source
	loc      i18n.Locale
	settings []map[string]any
	// widgets counts the widgets met, to match them with settings.
	widgets int
}

var (
	// widgetLine is a widget alone on its line: [project.taskList](link).
	widgetLine = regexp.MustCompile(`^\[((?:project|task)\.[A-Za-z]+)\]\((` + Scheme + `[^)\s]+)\)$`)
	// cardLine is a message or event card alone on its line.
	cardLine = regexp.MustCompile(`^\[(message|event)\]\((` + Scheme + `[^)\s]+)\)$`)
	// pageLinkLine is a page link block alone on its line.
	pageLinkLine = regexp.MustCompile(`^\[#page\]\((` + Scheme + `[^)\s]+)\)$`)
	// calloutHead is the first line of a callout: > [!INFO] and an emoji.
	calloutHead = regexp.MustCompile(`^(\s*>\s*)\[!([A-Za-z]+)\]\s*(.*)$`)
	// summaryLine is the summary of a details element.
	summaryLine = regexp.MustCompile(`^\s*<summary>(.*)</summary>\s*$`)
	// todoLine is a to-do linked to a task: - [ ] text {task=<id or #n>};
	// \{task=...} is plain text.
	todoLine = regexp.MustCompile(`^(\s*[-*+] )\[([ xX])\] (.*?)\s*(\\?)\{task=([^{}\s]+)\}(\s*)$`)
	// todoRef is the task a to-do links to.
	todoRef = regexp.MustCompile(`[^\\]\{task=([^{}\s]+)\}`)
	// headingLine is an ATX heading.
	headingLine = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
)

// render rewrites markdown line by line, code and math blocks left as they
// are.
func (r *renderer) render(markdown string) string {
	var b strings.Builder
	fence := ""
	headings := tocEntries(markdown)
	rest := markdown
	for line := range strings.Lines(markdown) {
		body := strings.TrimRight(line, "\r\n")
		end := line[len(body):]
		trimmed := strings.TrimSpace(body)
		rest = rest[len(line):]
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			b.WriteString(line)
			continue
		case trimmed == mathFence && mathCloses.MatchString(rest):
			fence = mathFence
			b.WriteString(line)
			continue
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
			b.WriteString(line)
			continue
		}
		out, done := r.block(body, trimmed, headings)
		if !done {
			out = r.inline(body)
		}
		b.WriteString(out)
		b.WriteString(end)
	}
	return b.String()
}

// block rewrites a line that is a block of its own; done is false for
// any other line.
func (r *renderer) block(body, trimmed string, headings []tocEntry) (string, bool) {
	indent := body[:len(body)-len(strings.TrimLeft(body, " \t"))]
	switch trimmed {
	case "[TOC]":
		return r.toc(headings), true
	case "<details>", "</details>":
		return "", true
	}
	if m := summaryLine.FindStringSubmatch(body); m != nil {
		return "**▸ " + r.inline(strings.TrimSpace(m[1])) + "**\n", true
	}
	if m := calloutHead.FindStringSubmatch(body); m != nil {
		return r.callout(m[1], m[2], m[3]), true
	}
	if m := widgetLine.FindStringSubmatch(trimmed); m != nil {
		return indentLines(r.widget(m[1], m[2]), indent), true
	}
	if m := cardLine.FindStringSubmatch(trimmed); m != nil {
		return indentLines(r.card(m[1], m[2]), indent), true
	}
	if m := pageLinkLine.FindStringSubmatch(trimmed); m != nil {
		return indent + "📄 " + r.inline("[#page]("+m[1]+")"), true
	}
	if m := todoLine.FindStringSubmatch(body); m != nil && m[4] == "" {
		return r.todo(m[1], m[2], m[3], m[5]) + m[6], true
	}
	return "", false
}

// indentLines indents every line of text but empty ones.
func indentLines(text, indent string) string {
	if indent == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = indent + line
		}
	}
	return strings.Join(lines, "\n")
}

// calloutIcons are the icons of the callout variants, GitHub's included.
var calloutIcons = map[string]string{
	"INFO": "ℹ️", "NOTE": "ℹ️", "TIP": "💡", "WARNING": "⚠️", "DANGER": "⛔", "CAUTION": "⛔",
	"IMPORTANT": "❗", "SUCCESS": "✅", "NEUTRAL": "💬",
}

// callout is the first line of a callout: its icon, or the emoji it was
// given, and its name in bold.
func (r *renderer) callout(quote, variant, emoji string) string {
	variant = strings.ToUpper(variant)
	icon, known := calloutIcons[variant]
	if !known {
		return quote + "[!" + variant + "] " + emoji
	}
	if strings.TrimSpace(emoji) != "" {
		icon = strings.TrimSpace(emoji)
	}
	// Many terminals draw an emoji written with a variation selector
	// (ℹ️, ⚠️) one cell wide: a second space keeps the name off it.
	space := " "
	if strings.ContainsRune(icon, '\uFE0F') {
		space = "  "
	}
	return quote + icon + space + "**" + r.calloutName(variant) + "**"
}

// calloutName is the name of a callout variant.
func (r *renderer) calloutName(variant string) string {
	switch variant {
	case "TIP":
		return r.loc.Get("Tip")
	case "WARNING":
		return r.loc.Get("Warning")
	case "DANGER":
		return r.loc.Get("Danger")
	case "CAUTION":
		return r.loc.Get("Caution")
	case "IMPORTANT":
		return r.loc.Get("Important")
	case "SUCCESS":
		return r.loc.Get("Success")
	case "NOTE":
		return r.loc.Get("Note")
	case "NEUTRAL":
		return r.loc.Get("Note")
	}
	return r.loc.Get("Info")
}

// tocEntry is a heading of the text, for [TOC].
type tocEntry struct {
	level int
	text  string
}

// tocEntries are the headings of markdown, outside code blocks.
func tocEntries(markdown string) []tocEntry {
	var entries []tocEntry
	fence := ""
	for line := range strings.Lines(markdown) {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		default:
			if m := headingLine.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
				entries = append(entries, tocEntry{level: len(m[1]), text: m[2]})
			}
		}
	}
	return entries
}

// toc is the list of headings, indented by level.
func (r *renderer) toc(headings []tocEntry) string {
	if len(headings) == 0 {
		return ""
	}
	top := headings[0].level
	for _, h := range headings {
		top = min(top, h.level)
	}
	var b strings.Builder
	for i, h := range headings {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(strings.Repeat("  ", h.level-top))
		b.WriteString("- ")
		b.WriteString(r.inline(h.text))
	}
	return b.String()
}

// todo is a to-do linked to a task: done when the task is, its number
// after its text.
func (r *renderer) todo(marker, checked, text, ref string) string {
	box := "[ ]"
	if checked != " " {
		box = "[x]"
	}
	text = r.inline(text)
	id := strings.TrimPrefix(ref, "#")
	if t, ok := r.src.Task(r.ctx, id); ok {
		if t.Done {
			box = "[x]"
		} else {
			box = "[ ]"
		}
		text += " (#" + itoa(t.Number) + ")"
	} else if strings.HasPrefix(ref, "#") {
		text += " (" + ref + ")"
	}
	return marker + box + " " + text
}
