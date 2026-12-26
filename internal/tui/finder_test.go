package tui_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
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

func TestFilter(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	env.Height = 12
	names, on, header := []string{}, true, "[x] on"
	for i := range 50 {
		names = append(names, fmt.Sprintf("item %02d", i))
	}
	items := func(query string) []tui.FinderItem {
		var found []tui.FinderItem
		for _, name := range names {
			if on && strings.Contains(name, query) {
				found = append(found, tui.FinderItem{ID: name, Title: name})
			}
		}
		return found
	}
	ctrl := func(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c, Mod: tea.ModCtrl} }
	finder := tui.NewFilter(env, "Items", tui.Filter{
		Items: items, Placeholder: "name",
		Header: func(int) string { return header },
		Count:  func(n int) string { return fmt.Sprintf("%d items", n) },
		Empty:  func() string { return "nothing here" },
		Actions: []tui.Action{{
			Key: key.NewBinding(key.WithKeys("ctrl+x")), Always: true,
			Run: func(int) tea.Cmd {
				on = !on
				return nil
			},
		}},
		Load: func() tea.Msg {
			return tui.RefreshMsg{Apply: func() { names = append([]string{"first"}, names...) }}
		},
	})
	selected := func() string {
		i, ok := finder.Selected()
		require.True(t, ok)
		return finder.Items()[i].Title
	}
	assert.Len(t, finder.Items(), 50, "every item without a query")
	assert.Contains(t, view(finder), "50 items")
	assert.LessOrEqual(t, strings.Count(view(finder), "\n"), 11)

	names = append([]string{"a new one"}, names...)
	finder.Update(tui.RefreshMsg{})
	assert.Equal(t, "a new one", selected(), "not moved: still at the top")
	names = names[1:]
	finder.Update(tui.RefreshMsg{})
	finder.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	finder.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	was := selected()
	assert.Contains(t, view(finder), "› "+was)
	finder.Update(finder.Init()())
	assert.Len(t, finder.Items(), 51)
	assert.Equal(t, was, selected(), "the selected item stays so")
	header = "[x] on\nand\nmore"
	finder.Update(tui.RefreshMsg{})
	assert.Contains(t, view(finder), "› "+was, "a taller header leaves it on the screen")
	assert.LessOrEqual(t, strings.Count(view(finder), "\n"), 11)
	for range 20 {
		finder.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
	}
	assert.Equal(t, "first", selected())

	send(finder, "4", "2")
	assert.Equal(t, "item 42", selected(), "at once")
	finder.Update(ctrl('x'))
	assert.Empty(t, finder.Items())
	assert.Contains(t, view(finder), "nothing here")
	finder.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	finder.Update(ctrl('x'))
	assert.Equal(t, "item 42", selected())
	finder.Update(ctrl('u'))
	finder.Update(tea.PasteMsg{Content: "first"})
	assert.Len(t, finder.Items(), 1, "a pasted query too")
	assert.Len(t, tui.NewFilter(env, "", tui.Filter{Items: items}).Query("item 4").Items(), 10)
}
