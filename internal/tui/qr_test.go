package tui_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/tui"
)

func TestQR(t *testing.T) {
	t.Parallel()
	drawn := tui.QR("https://team.example.com", 80)
	lines := strings.Split(strings.TrimSuffix(drawn, "\n"), "\n")
	width := ansi.StringWidth(lines[0])
	assert.Greater(t, width, 8)
	assert.Len(t, lines, (width+1)/2, "two modules a line")
	for _, line := range lines {
		assert.Equal(t, width, ansi.StringWidth(line))
	}
	assert.NotEmpty(t, tui.QR("https://team.example.com", width))
	assert.Empty(t, tui.QR("https://team.example.com", width-1), "never cut")
}
