package blocks

import (
	"regexp"
	"strings"
)

var (
	// linkInline is a Markdown link (or picture, ! before it) to a
	// BusyPeople target; its text may hold one level of brackets.
	linkInline = regexp.MustCompile(`(!?)\[((?:[^\[\]]|\[[^\[\]]*\])*)\]\((` + Scheme + `[^)\s]+)\)`)
	// highlight is ==text==.
	highlight = regexp.MustCompile(`==([^=\n]+)==`)
	// underline is <u>text</u>.
	underline = regexp.MustCompile(`</?u>`)
	// lineBreak is a <br> in a table cell.
	lineBreak = regexp.MustCompile(`<br\s*/?>`)
)

// genericTexts are the texts the server gives mentions: the kind after
// its trigger.
var genericTexts = map[string]bool{
	"@" + KindMember: true, "@" + KindGroup: true, "#" + KindPage: true, "$" + KindTask: true,
	"%" + KindProject: true, KindFile: true, KindMessage: true, KindEvent: true,
}

// inline rewrites the inline syntax of a line, code spans left as they
// are.
func (r *renderer) inline(line string) string {
	if !strings.ContainsAny(line, "[=<$") {
		return line
	}
	parts := strings.Split(line, "`")
	for i := 0; i < len(parts); i += 2 {
		// Without a closing backtick, the last part is no code span.
		parts[i] = r.text(parts[i], strings.HasPrefix(strings.TrimSpace(line), "|"))
	}
	return strings.Join(parts, "`")
}

// text rewrites a piece of a line outside code spans; in a table row,
// its <br>s become " / ".
func (r *renderer) text(s string, tableRow bool) string {
	s = inlineMath(s)
	s = linkInline.ReplaceAllStringFunc(s, func(link string) string {
		m := linkInline.FindStringSubmatch(link)
		if m[1] == "!" {
			// Pictures are drawn by the printer.
			return link
		}
		return r.link(m[2], m[3])
	})
	s = highlight.ReplaceAllString(s, "$1")
	s = underline.ReplaceAllString(s, "")
	if tableRow {
		s = lineBreak.ReplaceAllString(s, " / ")
	}
	return s
}

// link is the text of a link to target: the name of what it names, the
// link's own text kept when the author wrote one. A link of another
// workspace or instance stays a link.
func (r *renderer) link(text, target string) string {
	kind, id, ok := r.src.Target(target)
	if !ok {
		return "[" + text + "](" + target + ")"
	}
	if kind == KindFile {
		// An attachment: its text is the file's name.
		if f, found := r.src.File(r.ctx, id); found {
			return "📎 " + text + " (" + Size(r.loc, f.Size) + ")"
		}
		return "📎 " + text
	}
	generic := genericTexts[text]
	name, found := r.linkName(kind, id)
	switch {
	case !found && generic:
		return "**" + text + "**"
	case !found:
		return text
	case !generic:
		return text + " (" + name + ")"
	}
	return "**" + name + "**"
}

// linkName is the name shown for a link of kind to id.
func (r *renderer) linkName(kind, id string) (string, bool) {
	switch kind {
	case KindMember, KindGroup:
		name, ok := r.src.Name(r.ctx, kind, id)
		return "@" + name, ok
	case KindPage, KindProject:
		return r.src.Name(r.ctx, kind, id)
	case KindTask:
		t, ok := r.src.Task(r.ctx, id)
		return "#" + itoa(t.Number) + " " + t.Name, ok
	case KindEvent:
		e, ok := r.src.Event(r.ctx, id)
		return "📅 " + e.Title, ok
	}
	return "", false
}
