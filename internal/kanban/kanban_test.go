package kanban_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/kanban"
	"busypeople.tech/cli/internal/testhelpers"
)

var (
	todoID   = uuid.MustParse(testhelpers.TodoID)
	doingID  = uuid.MustParse(testhelpers.DoingID)
	reviewID = uuid.MustParse(testhelpers.ReviewID)
	adaID    = uuid.MustParse("0199a000-0000-7000-8000-0000000000aa")
)

// statuses: To do from Todo, Doing after To do, Review after Doing, in
// the API's order Review, Doing, To do.
var statuses = []kanban.Status{
	{Id: reviewID, Name: "Review", AfterStatuses: []uuid.UUID{doingID}},
	{Id: doingID, Name: "Doing", AfterStatuses: []uuid.UUID{todoID}},
	{Id: todoID, Name: "To do", FromTodo: true},
}

func TestColumns(t *testing.T) {
	t.Parallel()
	names := func(cols []kanban.Column) []string {
		out := make([]string, len(cols))
		for i, c := range cols {
			out[i] = c.Name
		}
		return out
	}
	assert.Equal(t, []string{"Todo", "To do", "Doing", "Review", "Completed"},
		names(kanban.Columns(statuses, nil, true, true, "Todo", "Completed")))
	assert.Equal(t, []string{"Review", "To do"},
		names(kanban.Columns(statuses, []uuid.UUID{reviewID, uuid.New(), todoID}, false, false, "Todo", "Completed")))
	// None of the board's statuses is left: every status.
	assert.Equal(t, []string{"To do", "Doing", "Review"},
		names(kanban.Columns(statuses, []uuid.UUID{uuid.New()}, false, false, "Todo", "Completed")))
}

func TestCanMove(t *testing.T) {
	t.Parallel()
	byID := kanban.StatusesByID(statuses)
	todo, doing, review := todoID.String(), doingID.String(), reviewID.String()
	for _, c := range []struct {
		from, to, current string
		ok                bool
	}{
		{kanban.TodoColumn, todo, "", true},
		{kanban.TodoColumn, doing, "", false},
		{todo, doing, "", true},
		{doing, review, "", true},
		{review, todo, "", false},
		{review, kanban.TodoColumn, "", true},
		{doing, kanban.CompletedColumn, "", true},
		{doing, doing, "", false},
		{doing, uuid.NewString(), "", false},
		// Out of Completed: from the task's own status, which it may go back to.
		{kanban.CompletedColumn, review, doing, true},
		{kanban.CompletedColumn, doing, doing, true},
		{kanban.CompletedColumn, todo, review, false},
	} {
		assert.Equal(t, c.ok, kanban.CanMove(c.from, c.to, byID, c.current), "%s → %s", c.from, c.to)
	}
}

func TestPositionBody(t *testing.T) {
	t.Parallel()
	after := uuid.New()
	doing := doingID.String()
	assert.Equal(t, map[string]any{"after": nil},
		kanban.PositionBody(kanban.Move{From: doing, To: doing}))
	assert.Equal(t, map[string]any{"after": after.String(), "status": doing},
		kanban.PositionBody(kanban.Move{From: kanban.TodoColumn, To: doing, After: &after}))
	assert.Equal(t, map[string]any{"after": nil, "status": nil},
		kanban.PositionBody(kanban.Move{From: doing, To: kanban.TodoColumn}))
	assert.Equal(t, map[string]any{"after": nil, "status": doing, "reopen": true},
		kanban.PositionBody(kanban.Move{From: kanban.CompletedColumn, To: doing}))
}

func TestParams(t *testing.T) {
	t.Parallel()
	ws := uuid.New()
	board := api.ProjectsBoardOutput{
		Assignees: []uuid.UUID{adaID}, Sprints: []int64{2, 3}, Labels: "priority::high", IncludeArchived: true,
	}
	f := kanban.FiltersOf(&board)
	p := f.Params(ws, doingID.String(), 20)
	assert.Equal(t, "items=0-20", *p.Range)
	assert.Equal(t, []uuid.UUID{doingID}, *p.Status)
	assert.Equal(t, []string{"2", "3"}, *p.Sprint)
	assert.Equal(t, []uuid.UUID{adaID}, *p.Assignee)
	assert.True(t, *p.Archived && *p.TopLevelOnly && *p.ExcludeClosed)
	assert.Equal(t, api.ProjectsIdTasksGetParamsOrderPosition, *p.Order)

	board = api.ProjectsBoardOutput{CurrentSprint: true, Sprints: []int64{2}}
	p = kanban.FiltersOf(&board).Params(ws, kanban.TodoColumn, 5)
	assert.Equal(t, []string{"current"}, *p.Sprint)
	assert.False(t, *p.WithStatus)
	assert.Nil(t, p.Status)
	assert.Nil(t, p.Archived)

	p = kanban.Filters{}.Params(ws, kanban.CompletedColumn, 5)
	assert.True(t, *p.CompletedOnly)
	assert.Equal(t, api.ProjectsIdTasksGetParamsOrderDoneAt, *p.Order)
}

// store is a Store of tasks in memory, by column, that records the moves
// and refuses them while fail is set.
type store struct {
	mu    sync.Mutex
	tasks map[string][]kanban.Task
	moves []kanban.Move
	fail  bool
}

func (s *store) Load(_ context.Context, column string, limit int) ([]kanban.Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tasks := s.tasks[column]
	return tasks[:min(limit, len(tasks))], len(tasks) > limit, nil
}

func (s *store) Move(_ context.Context, m kanban.Move) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("refused")
	}
	s.moves = append(s.moves, m)
	return nil
}

func task(n int64, name string, status *uuid.UUID) kanban.Task {
	return kanban.Task{Id: uuid.New(), Number: n, Name: name, Status: status}
}

func newView(t *testing.T) (*kanban.View, *store) {
	t.Helper()
	parent := task(4, "Ship the cart", &doingID)
	parent.SubTasksCount, parent.SubTasksDoneCount = new(int64(3)), new(int64(1))
	notes := task(1, "Write the notes", nil)
	notes.Assignee = &adaID
	s := &store{tasks: map[string][]kanban.Task{
		kanban.TodoColumn:      {notes, task(2, "Pick a logo", nil)},
		todoID.String():        {task(3, "Set up the shop", &todoID)},
		doingID.String():       {parent},
		reviewID.String():      nil,
		kanban.CompletedColumn: {task(5, "Open the shop", &reviewID)},
	}}
	v := kanban.New(t.Context(), testhelpers.TUIEnv(t), s, kanban.Options{
		Title:    "Store: every task",
		Columns:  kanban.Columns(statuses, nil, true, true, "Todo", "Completed"),
		Statuses: statuses,
		People:   map[uuid.UUID]string{adaID: "Ada Lovelace"},
	})
	run(v, v.Init())
	return v, s
}

// run runs cmd and the commands it leads to, giving their messages to m.
func run(m tea.Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			run(m, c)
		}
	case nil:
	default:
		_, next := m.Update(msg)
		run(m, next)
	}
}

// press sends keys to v one after the other: a name (right, enter, esc,
// shift+right) or one character.
func press(v *kanban.View, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "shift+right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		default:
			msg = tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		}
		_, cmd := v.Update(msg)
		run(v, cmd)
	}
}

func numbers(tasks []kanban.Task) []int64 {
	out := make([]int64, len(tasks))
	for i, t := range tasks {
		out[i] = t.Number
	}
	return out
}

func TestViewDraws(t *testing.T) {
	t.Parallel()
	v, _ := newView(t)
	screen := ansi.Strip(v.View().Content)
	assert.Contains(t, screen, "Store: every task")
	// 80 columns: two columns of the board at a time.
	assert.Contains(t, screen, "1 Todo (2)")
	assert.Contains(t, screen, "2 To do (1)")
	assert.NotContains(t, screen, "Doing")
	assert.Contains(t, screen, "#1 Write the notes")
	assert.Contains(t, screen, "Ada Lovelace")

	press(v, "right", "right", "right")
	screen = ansi.Strip(v.View().Content)
	assert.Contains(t, screen, "4 Review (0)")
	assert.NotContains(t, screen, "1 Todo")

	press(v, "enter")
	assert.NotContains(t, ansi.Strip(v.View().Content), "Sub-tasks", "no card selected: no details")
	press(v, "h", "enter") // Doing
	screen = ansi.Strip(v.View().Content)
	assert.Contains(t, screen, "#4 Ship the cart")
	assert.Contains(t, screen, "Sub-tasks  1/3")
	press(v, "esc")
	assert.Contains(t, ansi.Strip(v.View().Content), "3 Doing (1)")
}

func TestViewMoves(t *testing.T) {
	t.Parallel()
	v, s := newView(t)
	// #1 down its column, then to To do.
	press(v, "J")
	tasks := v.Tasks()
	assert.Equal(t, []int64{2, 1}, numbers(tasks[kanban.TodoColumn]))
	logo := tasks[kanban.TodoColumn][0].Id
	press(v, "shift+right")
	tasks = v.Tasks()
	assert.Equal(t, []int64{2}, numbers(tasks[kanban.TodoColumn]))
	assert.Equal(t, []int64{3, 1}, numbers(tasks[todoID.String()]))
	assert.Equal(t, &todoID, tasks[todoID.String()][1].Status)
	require.Len(t, s.moves, 2)
	assert.Equal(t, kanban.TodoColumn, s.moves[0].To)
	assert.Equal(t, logo, *s.moves[0].After)
	assert.Equal(t, todoID.String(), s.moves[1].To)
	assert.Equal(t, tasks[todoID.String()][0].Id, *s.moves[1].After)

	// To do → Review breaks the workflow.
	press(v, "4")
	assert.Equal(t, "#1 can't go from To do to Review", v.Message())
	assert.Len(t, s.moves, 2)
}

func TestViewCompletes(t *testing.T) {
	t.Parallel()
	v, s := newView(t)
	press(v, "l", "l") // Doing: #4, with 2 open sub-tasks
	press(v, "5")
	assert.Contains(t, ansi.Strip(v.View().Content), "#4 has 2 open sub-tasks: complete them too?")
	press(v, "esc")
	assert.Empty(t, s.moves)
	press(v, "5", "y")
	require.Len(t, s.moves, 1)
	assert.True(t, s.moves[0].WithSubTasks)
	tasks := v.Tasks()
	assert.Equal(t, []int64{4, 5}, numbers(tasks[kanban.CompletedColumn]))
	assert.NotNil(t, tasks[kanban.CompletedColumn][0].CompletedAt)
	column, row := v.Selected()
	assert.Equal(t, kanban.CompletedColumn, column)
	assert.Equal(t, 0, row)

	// Back out of Completed to its status: reopened.
	press(v, "3")
	require.Len(t, s.moves, 2)
	assert.Equal(t, kanban.CompletedColumn, s.moves[1].From)
	assert.Nil(t, v.Tasks()[doingID.String()][0].CompletedAt)
}

func TestViewUndoesRefusedMoves(t *testing.T) {
	t.Parallel()
	v, s := newView(t)
	s.fail = true
	press(v, "L")
	assert.Equal(t, "#1 not moved: refused", v.Message())
	assert.Equal(t, []int64{1, 2}, numbers(v.Tasks()[kanban.TodoColumn]))
	assert.Equal(t, []int64{3}, numbers(v.Tasks()[todoID.String()]))
}

func TestViewMore(t *testing.T) {
	t.Parallel()
	many := make([]kanban.Task, kanban.PageSize+5)
	for i := range many {
		many[i] = task(int64(100+i), "Task", nil)
	}
	s := &store{tasks: map[string][]kanban.Task{kanban.TodoColumn: many}}
	v := kanban.New(t.Context(), testhelpers.TUIEnv(t), s, kanban.Options{
		Columns: []kanban.Column{{ID: kanban.TodoColumn, Name: "Todo"}},
	})
	run(v, v.Init())
	assert.Len(t, v.Tasks()[kanban.TodoColumn], kanban.PageSize)
	assert.Contains(t, ansi.Strip(v.View().Content), "Todo (20+)")
	press(v, "m")
	assert.Len(t, v.Tasks()[kanban.TodoColumn], kanban.PageSize+5)
}
