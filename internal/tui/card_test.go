package tui_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/tui"
)

func TestCard(t *testing.T) {
	t.Parallel()
	out := tui.Card(tui.NewTheme(false), "#12 Write the notes", []tui.Field{
		{Label: "Status", Value: "In progress"},
		{Label: "Assignees", Value: "Ada\nGrace"},
	}, "Some text.\n")
	want := "#12 Write the notes\n\nStatus     In progress\nAssignees  Ada\n           Grace\n\nSome text.\n"
	assert.Equal(t, want, ansi.Strip(out))
	assert.Equal(t, "Value\n", ansi.Strip(tui.Card(tui.NewTheme(true), "", nil, "Value")))
}
