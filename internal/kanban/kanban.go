// Package kanban is the board of a project's tasks: its columns (Todo,
// statuses, Completed), the moves the status graph allows, the tasks each
// column shows, and the interactive view that moves cards with keys.
package kanban

import (
	"slices"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/paging"
)

// The columns that are not statuses. The others are named by their
// status's id.
const (
	// TodoColumn holds the open tasks without a status.
	TodoColumn = "todo"
	// CompletedColumn holds the completed tasks of every status, the most
	// recently completed first. Completion is a flag, not a status: a
	// completed task keeps its status.
	CompletedColumn = "completed"
)

// PageSize is how many tasks a column shows at first, and how many more
// each "more" adds.
const PageSize = 20

// Task is a card of the board.
type Task = api.ProjectsListedTaskOutput

// Status is a task status of the project.
type Status = api.StatusesrestTaskStatusOutput

// Column is a column of the board: TodoColumn, CompletedColumn or a
// status's id, and its name.
type Column struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Filters are which tasks a board shows, on top of its columns.
type Filters struct {
	Archived   bool
	Assignees  []uuid.UUID
	Milestones []uuid.UUID
	// Sprints are sprint numbers, or current.
	Sprints []string
	// Labels is a label filter (priority::high and not area::api), empty
	// for none.
	Labels string
}

// Move is a card moved: to another column, or to another place in its
// own. After is the task it lands right after, nil on top.
type Move struct {
	Task  Task
	From  string
	To    string
	After *uuid.UUID
	// WithSubTasks completes the task's open sub-tasks too, when To is
	// CompletedColumn.
	WithSubTasks bool
}

// OrderStatuses sorts statuses along the workflow: those reachable from
// Todo first, then those that follow them, and so on; statuses at the same
// depth, and the unreachable ones at the end, keep their order.
func OrderStatuses(statuses []Status) []Status {
	depth := map[uuid.UUID]int{}
	var queue []uuid.UUID
	for _, s := range statuses {
		if s.FromTodo {
			depth[s.Id] = 0
			queue = append(queue, s.Id)
		}
	}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		for _, s := range statuses {
			if _, seen := depth[s.Id]; !seen && slices.Contains(s.AfterStatuses, current) {
				depth[s.Id] = depth[current] + 1
				queue = append(queue, s.Id)
			}
		}
	}
	out := slices.Clone(statuses)
	slices.SortStableFunc(out, func(a, b Status) int {
		return depthOf(depth, a.Id) - depthOf(depth, b.Id)
	})
	return out
}

// Columns returns the columns of a board: Todo first when todo is set,
// then the statuses of board in its order (every status in workflow order
// when it names none still in the project), then Completed when completed
// is set.
func Columns(
	statuses []Status, board []uuid.UUID, todo, completed bool, todoName, completedName string,
) []Column {
	var cols []Column
	if todo {
		cols = append(cols, Column{ID: TodoColumn, Name: todoName})
	}
	for _, s := range boardStatuses(statuses, board) {
		cols = append(cols, Column{ID: s.Id.String(), Name: s.Name})
	}
	if completed {
		cols = append(cols, Column{ID: CompletedColumn, Name: completedName})
	}
	return cols
}

// CanMove tells whether a task in column from may move to column to.
// Todo and Completed take any task; a status column takes tasks from Todo
// when its status allows it (from_todo), and from the statuses it follows
// (after_statuses). A task out of Completed moves from its own status,
// current (StatusColumn), and may go back to it.
func CanMove(from, to string, statuses map[string]Status, current string) bool {
	if to == from {
		return false
	}
	if to == TodoColumn || to == CompletedColumn {
		return true
	}
	target, ok := statuses[to]
	if !ok {
		return false
	}
	origin := from
	if from == CompletedColumn {
		origin = current
	}
	if origin == to {
		return true
	}
	if origin == TodoColumn {
		return target.FromTodo
	}
	id, err := uuid.Parse(origin)
	return err == nil && slices.Contains(target.AfterStatuses, id)
}

// StatusColumn is the column of a task's status: its id, or TodoColumn.
func StatusColumn(t Task) string {
	if t.Status == nil {
		return TodoColumn
	}
	return t.Status.String()
}

// StatusesByID indexes statuses by id, for CanMove.
func StatusesByID(statuses []Status) map[string]Status {
	out := make(map[string]Status, len(statuses))
	for _, s := range statuses {
		out[s.Id.String()] = s
	}
	return out
}

// FiltersOf returns the filters of a board.
func FiltersOf(b *api.ProjectsBoardOutput) Filters {
	f := Filters{
		Archived:   b.IncludeArchived,
		Assignees:  b.Assignees,
		Milestones: b.Milestones,
		Labels:     b.Labels,
	}
	if b.CurrentSprint {
		f.Sprints = []string{"current"}
	} else {
		for _, n := range b.Sprints {
			f.Sprints = append(f.Sprints, strconv.FormatInt(n, 10))
		}
	}
	return f
}

// Params returns the query of the tasks of a column: its first limit
// tasks and one more, which tells whether there are more. A column shows
// open top-level tasks of its status, in manual order; Completed shows
// completed top-level tasks of every status, the most recently completed
// first. Boards never show closed tasks.
func (f Filters) Params(workspace uuid.UUID, column string, limit int) api.ProjectsIdTasksGetParams {
	p := api.ProjectsIdTasksGetParams{
		XBusypeopleWorkspace: workspace,
		Range:                new(paging.Range(0, limit+1)),
		TopLevelOnly:         new(true),
		ExcludeClosed:        new(true),
		Order:                new(api.ProjectsIdTasksGetParamsOrderPosition),
	}
	if f.Archived {
		p.Archived = new(true)
	}
	if len(f.Assignees) > 0 {
		p.Assignee = new(f.Assignees)
	}
	if len(f.Milestones) > 0 {
		p.Milestone = new(f.Milestones)
	}
	if len(f.Sprints) > 0 {
		p.Sprint = new(f.Sprints)
	}
	if f.Labels != "" {
		p.Labels = new(f.Labels)
	}
	switch column {
	case CompletedColumn:
		p.CompletedOnly = new(true)
		p.Order = new(api.ProjectsIdTasksGetParamsOrderDoneAt)
	case TodoColumn:
		p.WithStatus = new(false)
	default:
		if id, err := uuid.Parse(column); err == nil {
			p.Status = new([]uuid.UUID{id})
		}
	}
	return p
}

// PositionBody returns the body of PUT /projects/{id}/tasks/{task_id}/position
// for a move to a column other than Completed: the task it comes after
// (null on top), the target status when it changes column (null for
// Todo), and reopen when it leaves Completed. Fields the move keeps are
// left out: the generated body would send them as null, which the route
// reads as "no status" and "no parent".
func PositionBody(m Move) map[string]any {
	body := map[string]any{"after": nil}
	if m.After != nil {
		body["after"] = m.After.String()
	}
	if m.From != m.To || m.From == CompletedColumn {
		body["status"] = nil
		if m.To != TodoColumn {
			body["status"] = m.To
		}
	}
	if m.From == CompletedColumn {
		body["reopen"] = true
	}
	return body
}

// LabelName names a task's label: category::value, with the category's
// short name when it has one.
func LabelName(l api.LabelsrestLabelOutput) string {
	category := l.Category.Name
	if l.Category.Short != nil && *l.Category.Short != "" {
		category = *l.Category.Short
	}
	return category + "::" + l.Value.Name
}

// OpenSubTasks is how many open sub-tasks a task has.
func OpenSubTasks(t Task) int64 {
	return deref(t.SubTasksCount) - deref(t.SubTasksDoneCount)
}

// boardStatuses returns the statuses of a board's columns: those it names
// still in the project, in its order, else every status in workflow order.
func boardStatuses(statuses []Status, board []uuid.UUID) []Status {
	var picked []Status
	for _, id := range board {
		if i := slices.IndexFunc(statuses, func(s Status) bool { return s.Id == id }); i >= 0 {
			picked = append(picked, statuses[i])
		}
	}
	if len(picked) > 0 {
		return picked
	}
	return OrderStatuses(statuses)
}

func depthOf(depth map[uuid.UUID]int, id uuid.UUID) int {
	if d, ok := depth[id]; ok {
		return d
	}
	return len(depth) + 1
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
