package tui_test

import (
	"context"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func TestTableOpensInView(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	var mu sync.Mutex
	var opened []int
	table := tui.NewTable(env, []string{"ID", "NAME", "STATUS"}, tasks).OnOpen(func(row int) tea.Cmd {
		mu.Lock()
		opened = append(opened, row)
		mu.Unlock()
		cmd := tui.ExecView(context.Background(), env, func() tea.Model {
			return tui.NewPager(env, tasks[row][1], "The sprint's plan.")
		})
		assert.NotNil(t, cmd)
		return nil // teatest runs no terminal to hand over.
	})
	tm := teatest.NewTestModel(t, table, teatest.WithInitialTermSize(80, 24))
	tm.Send(press("down"))
	tm.Send(press("enter"))
	tm.Send(press("q"))
	final, ok := finish(t, tm).(*tui.Table)
	require.True(t, ok)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []int{1}, opened)
	_, chosen := final.Chosen()
	assert.False(t, chosen, "Enter opened the row rather than picking it")
}

func TestExecAndSetRows(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	assert.NotNil(t, tui.Exec(context.Background(), env, func(context.Context, tui.Env) error { return nil }, nil))

	table := tui.NewTable(env, []string{"ID", "NAME", "STATUS"}, tasks)
	send(table, "down", "down")
	table.SetRows(tasks[:2])
	got := view(table)
	assert.Contains(t, got, "2 of 2")
	row, ok := table.Selected()
	require.True(t, ok)
	assert.Equal(t, 1, row, "the cursor stays on the last row when there are fewer")
}
