package blocks

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/cli/internal/i18n"
)

const (
	// barWidth is the width of a progress bar, in cells.
	barWidth = 20
	// percent turns a ratio into a percentage.
	percent = 100
	// defaultListLimit is the most tasks a task list shows without a limit
	// in its settings.
	defaultListLimit = 20
	// kibi is a kibibyte.
	kibi = 1024
)

// The settings of widgets, as the server checks them.
const (
	settingFilter    = "filter"
	settingGroupBy   = "groupBy"
	settingBy        = "by"
	settingLimit     = "limit"
	settingColumns   = "columns"
	columnStatus     = "status"
	columnAssignee   = "assignee"
	columnDue        = "due"
	columnLabels     = "labels"
	columnMilestone  = "milestone"
	byMilestones     = "milestones"
	widgetTaskList   = "taskList"
	widgetTaskCounts = "taskCounts"
	widgetProgress   = "progress"
	widgetCard       = "card"
)

// widget renders the widget kind (project.taskList...) of link, its
// settings the next of r.settings.
func (r *renderer) widget(kind, link string) string {
	var settings map[string]any
	if r.widgets < len(r.settings) {
		settings = r.settings[r.widgets]
	}
	r.widgets++
	scheme, name, _ := strings.Cut(kind, ".")
	target, id, ok := r.src.Target(link)
	if !ok || target != scheme {
		return "[" + kind + "](" + link + ")"
	}
	var out string
	switch name {
	case widgetTaskList:
		out, ok = r.taskList(scheme, id, settings)
	case widgetTaskCounts:
		out, ok = r.taskCounts(id, settings)
	case widgetProgress:
		out, ok = r.progress(scheme, id, settings)
	case widgetCard:
		out, ok = r.cardOf(scheme, id)
	default:
		ok = false
	}
	if !ok {
		return r.widgetAlternative(scheme, id)
	}
	return out
}

// widgetAlternative is the text of a widget whose data can't be read:
// what it shows, in italics.
func (r *renderer) widgetAlternative(scheme, id string) string {
	if scheme == KindTask {
		if t, ok := r.src.Task(r.ctx, id); ok {
			return "*#" + itoa(t.Number) + " " + t.Name + "*"
		}
		return "*" + r.loc.Get("[task]") + "*"
	}
	if name, ok := r.src.Name(r.ctx, KindProject, id); ok {
		return "*" + name + "*"
	}
	return "*" + r.loc.Get("[project]") + "*"
}

// query is the query of a task widget on the project or task id.
func (r *renderer) query(scheme, id string, settings map[string]any) (Query, bool) {
	if scheme == KindProject {
		return Query{Project: id, Settings: settings}, true
	}
	t, ok := r.src.Task(r.ctx, id)
	if !ok {
		return Query{}, false
	}
	return Query{Parent: t.ID, Settings: settings}, true
}

// taskList is a table of the tasks the widget lists.
func (r *renderer) taskList(scheme, id string, settings map[string]any) (string, bool) {
	q, ok := r.query(scheme, id, settings)
	if !ok {
		return "", false
	}
	tasks, err := r.src.Tasks(r.ctx, q)
	if err != nil {
		return "", false
	}
	limit := defaultListLimit
	if n, isNumber := settings[settingLimit].(float64); isNumber && n > 0 {
		limit = int(n)
	}
	more := len(tasks) - limit
	tasks = tasks[:min(len(tasks), limit)]
	if len(tasks) == 0 {
		return "*" + r.loc.Get("No task.") + "*", true
	}
	columns := listColumns(settings)
	header := []string{"#", r.loc.Get("NAME")}
	for _, c := range columns {
		header = append(header, r.columnName(c))
	}
	var b strings.Builder
	writeRow(&b, header)
	b.WriteString("|")
	b.WriteString(strings.Repeat(" --- |", len(header)))
	b.WriteString("\n")
	for _, t := range tasks {
		name := t.Name
		if t.Done {
			name = "~~" + name + "~~"
		}
		row := []string{itoa(t.Number), name}
		for _, c := range columns {
			row = append(row, r.column(t, c))
		}
		writeRow(&b, row)
	}
	if more > 0 {
		b.WriteString("\n*")
		b.WriteString(r.loc.GetN("and %d more task", "and %d more tasks", more, more))
		b.WriteString("*\n")
	}
	return strings.TrimSuffix(b.String(), "\n"), true
}

// listColumns are the columns a task list shows besides the number and
// the name: those of its settings, or status, assignee and due date.
func listColumns(settings map[string]any) []string {
	list, ok := settings[settingColumns].([]any)
	if !ok {
		return []string{columnStatus, columnAssignee, columnDue}
	}
	var columns []string
	for _, item := range list {
		c, _ := item.(string)
		switch c {
		case columnStatus, columnAssignee, columnDue, columnMilestone:
			columns = append(columns, c)
		case columnLabels, "tags":
			if !slices.Contains(columns, columnLabels) {
				columns = append(columns, columnLabels)
			}
		}
	}
	return columns
}

// columnName is the header of a column.
func (r *renderer) columnName(column string) string {
	switch column {
	case columnStatus:
		return r.loc.Get("STATUS")
	case columnAssignee:
		return r.loc.Get("ASSIGNEE")
	case columnDue:
		return r.loc.Get("DUE")
	case columnMilestone:
		return r.loc.Get("MILESTONE")
	}
	return r.loc.Get("LABELS")
}

// column is the cell of t in a column.
func (r *renderer) column(t Task, column string) string {
	switch column {
	case columnStatus:
		return t.Status
	case columnAssignee:
		return t.Assignee
	case columnDue:
		if t.Due == nil {
			return ""
		}
		return t.Due.Format(time.DateOnly)
	case columnMilestone:
		return t.Milestone
	}
	return strings.Join(t.Labels, ", ")
}

// writeRow writes a table row, | escaped in its cells.
func writeRow(b *strings.Builder, cells []string) {
	b.WriteString("|")
	for _, c := range cells {
		b.WriteString(" ")
		b.WriteString(strings.ReplaceAll(c, "|", `\|`))
		b.WriteString(" |")
	}
	b.WriteString("\n")
}

// taskCounts is a table of the project's tasks counted by status,
// assignee or milestone.
func (r *renderer) taskCounts(project string, settings map[string]any) (string, bool) {
	tasks, err := r.src.Tasks(r.ctx, Query{Project: project, Settings: settings, All: true})
	if err != nil {
		return "", false
	}
	by, _ := settings[settingGroupBy].(string)
	if by == "" {
		by = columnStatus
	}
	var groups []string
	counts := map[string]int{}
	for _, t := range tasks {
		group := r.column(t, by)
		if group == "" {
			group = r.loc.Get("(none)")
		}
		if counts[group] == 0 {
			groups = append(groups, group)
		}
		counts[group]++
	}
	if len(groups) == 0 {
		return "*" + r.loc.Get("No task.") + "*", true
	}
	var b strings.Builder
	writeRow(&b, []string{r.columnName(by), r.loc.Get("TASKS")})
	b.WriteString("| --- | --- |\n")
	for _, g := range groups {
		writeRow(&b, []string{g, strconv.Itoa(counts[g])})
	}
	return strings.TrimSuffix(b.String(), "\n"), true
}

// progress is a bar of the done tasks of a project or the done sub-tasks
// of a task, or of a project's done milestones.
func (r *renderer) progress(scheme, id string, settings map[string]any) (string, bool) {
	if scheme == KindTask {
		t, ok := r.src.Task(r.ctx, id)
		if !ok {
			return "", false
		}
		return bar(t.SubTasksDone, t.SubTasks, r.loc.GetN(
			"%d/%d sub-task done", "%d/%d sub-tasks done", int(t.SubTasks), t.SubTasksDone, t.SubTasks)), true
	}
	if settings[settingBy] == byMilestones {
		milestones, err := r.src.Milestones(r.ctx, id)
		if err != nil {
			return "", false
		}
		var done int64
		for _, m := range milestones {
			if m.Done {
				done++
			}
		}
		total := int64(len(milestones))
		return bar(done, total, r.loc.GetN(
			"%d/%d milestone done", "%d/%d milestones done", int(total), done, total)), true
	}
	tasks, err := r.src.Tasks(r.ctx, Query{Project: id, Settings: withDone(settings), All: true})
	if err != nil {
		return "", false
	}
	var done int64
	for _, t := range tasks {
		if t.Done {
			done++
		}
	}
	total := int64(len(tasks))
	return bar(done, total, r.loc.GetN("%d/%d task done", "%d/%d tasks done", int(total), done, total)), true
}

// withDone are settings whose filter lists done tasks too, for progress.
func withDone(settings map[string]any) map[string]any {
	filter := map[string]any{}
	if f, ok := settings[settingFilter].(map[string]any); ok {
		maps.Copy(filter, f)
	}
	filter["completed"] = "show"
	out := maps.Clone(settings)
	if out == nil {
		out = map[string]any{}
	}
	out[settingFilter] = filter
	return out
}

// bar is a progress bar of done out of total, then label and the
// percentage.
func bar(done, total int64, label string) string {
	ratio := 0.0
	if total > 0 {
		ratio = float64(done) / float64(total)
	}
	full := int(ratio*barWidth + 0.5)
	return fmt.Sprintf("`%s%s` %s (%d %%)",
		strings.Repeat("█", full), strings.Repeat("░", barWidth-full), label, int(ratio*percent+0.5))
}

// cardOf is the card of a project or a task, as a quote.
func (r *renderer) cardOf(scheme, id string) (string, bool) {
	if scheme == KindTask {
		t, ok := r.src.Task(r.ctx, id)
		if !ok {
			return "", false
		}
		head := "> **#" + itoa(t.Number) + " " + t.Name + "**"
		if t.Done {
			head += " ✓"
		}
		return quote(head, dotted(t.Status, t.Assignee, dueText(r.loc, t.Due))), true
	}
	p, ok := r.src.Project(r.ctx, id)
	if !ok {
		return "", false
	}
	return quote("> **"+p.Name+"** ("+p.Slug+")", firstLine(p.Description), dotted(
		r.loc.GetN("%d open task", "%d open tasks", int(p.OpenTasks), p.OpenTasks),
		r.loc.GetN("%d member", "%d members", int(p.Members), p.Members),
	)), true
}

// card renders a message or event card.
func (r *renderer) card(kind, link string) string {
	k, id, ok := r.src.Target(link)
	if !ok || k != kind {
		return "[" + kind + "](" + link + ")"
	}
	if kind == KindMessage {
		m, found := r.src.Message(r.ctx, id)
		switch {
		case !found:
			return "> 💬 *" + r.loc.Get("A message of a chat") + "*"
		case m.Private:
			return "> 💬 *" + r.loc.Get("A message of a private chat") + "*"
		}
		head := "> 💬 **" + m.Author + "**"
		if m.Chat != "" {
			head += " " + r.loc.Get("in %s", m.Chat)
		}
		if !m.At.IsZero() {
			head += " · " + m.At.Local().Format("2006-01-02 15:04")
		}
		return quote(head, strings.Split(strings.TrimSpace(m.Body), "\n")...)
	}
	e, found := r.src.Event(r.ctx, id)
	if !found {
		return "> 📅 *" + r.loc.Get("An event") + "*"
	}
	return quote("> 📅 **"+e.Title+"**", dotted(eventTime(e), e.Location))
}

// eventTime is when e takes place.
func eventTime(e Event) string {
	if e.AllDay {
		start := e.Start.Format(time.DateOnly)
		// An all-day event ends the day after its last.
		last := e.End.AddDate(0, 0, -1).Format(time.DateOnly)
		if last <= start {
			return start
		}
		return start + " → " + last
	}
	start, end := e.Start.Local(), e.End.Local()
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return start.Format("2006-01-02 15:04") + "–" + end.Format("15:04")
	}
	return start.Format("2006-01-02 15:04") + " → " + end.Format("2006-01-02 15:04")
}

// quote is a quote of head and the lines that aren't empty.
func quote(head string, lines ...string) string {
	var b strings.Builder
	b.WriteString(head)
	for _, l := range lines {
		if l == "" {
			continue
		}
		b.WriteString("  \n> ")
		b.WriteString(l)
	}
	return b.String()
}

// dotted joins the parts that aren't empty with " · ".
func dotted(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

// dueText tells when a task is due; nothing without a due date.
func dueText(loc i18n.Locale, due *time.Time) string {
	if due == nil {
		return ""
	}
	return loc.Get("due %s", due.Format(time.DateOnly))
}

// firstLine is the first line of text.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

// itoa writes a number.
func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
