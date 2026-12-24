package tui_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func TestFinder(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	var (
		mu      sync.Mutex
		queries []string
		opened  []string
		printed []string
	)
	item := func(group, title string) tui.FinderItem {
		return tui.FinderItem{Group: group, Title: title, Detail: "store", Open: func() tea.Cmd {
			mu.Lock()
			opened = append(opened, title)
			mu.Unlock()
			return nil
		}, Preview: func() tea.Cmd {
			mu.Lock()
			printed = append(printed, title)
			mu.Unlock()
			return nil
		}}
	}
	search := func(_ context.Context, query string) ([]tui.FinderItem, error) {
		mu.Lock()
		queries = append(queries, query)
		mu.Unlock()
		if query == "boom" {
			return nil, errors.New("search failed")
		}
		return []tui.FinderItem{item("Tasks", "#124 Ship the cart"), item("Pages", "Cart design")}, nil
	}
	finder := tui.NewFinder(context.Background(), env, "Search", search)
	tm := teatest.NewTestModel(t, finder, teatest.WithInitialTermSize(80, 24))
	for _, k := range "cart" {
		tm.Send(press(string(k)))
	}
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool { return bytes.Contains(out, []byte("Cart design")) },
		teatest.WithDuration(5*time.Second))
	tm.Send(press("down"))
	tm.Send(press("enter"))
	tm.Send(press("ctrl+o"))
	tm.Send(press("esc"))
	final, ok := finish(t, tm).(*tui.Finder)
	require.True(t, ok)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"cart"}, queries, "one search once typing pauses")
	assert.Equal(t, []string{"Cart design"}, opened)
	assert.Equal(t, []string{"Cart design"}, printed, "ctrl+o opens it as a preview")
	assert.Len(t, final.Items(), 2)
	row, ok := final.Selected()
	assert.True(t, ok)
	assert.Equal(t, 1, row)
}

func TestFinderStartsWithQuery(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	finder := tui.NewFinder(context.Background(), env, "", func(_ context.Context, query string) ([]tui.FinderItem, error) {
		return nil, errors.New("search failed: " + query)
	}).
		Query("boom")
	tm := teatest.NewTestModel(t, finder, teatest.WithInitialTermSize(80, 24))
	// Drawn over "searching…", its letters may come in pieces.
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
		return strings.Contains(ansi.Strip(string(out)), "search failed: boom")
	},
		teatest.WithDuration(5*time.Second))
	tm.Send(press("esc"))
	finish(t, tm)
}
