package tui_test

import (
	"fmt"
	"image"
	"iter"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func splitLines(s string) iter.Seq[string] {
	return strings.SplitSeq(strings.TrimRight(s, "\n"), "\n")
}

func newPager(t *testing.T) *tui.Pager {
	t.Helper()
	lines := make([]string, 0, 100)
	for i := 1; i <= 100; i++ {
		lines = append(lines, fmt.Sprintf("line %03d", i))
	}
	env := testhelpers.TUIEnv(t)
	env.Height = 12
	return tui.NewPager(env, "Page", strings.Join(lines, "\n"))
}

func TestPagerScroll(t *testing.T) {
	t.Parallel()
	pager := newPager(t)
	assert.Contains(t, view(pager), "line 010")
	assert.NotContains(t, view(pager), "line 011")
	assert.Contains(t, view(pager), "0%")
	send(pager, "G")
	assert.Contains(t, view(pager), "line 100")
	assert.Contains(t, view(pager), "100%")
	send(pager, "g")
	assert.Contains(t, view(pager), "line 001")
	send(pager, "down")
	assert.NotContains(t, view(pager), "line 001")
}

func TestPagerWrap(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("word ", 30) + "last"
	assert.NotContains(t, view(tui.NewPager(testhelpers.TUIEnv(t), "", text)), "last")
	assert.Contains(t, view(tui.NewPager(testhelpers.TUIEnv(t), "", text).Wrap()), "last")
}

func TestPagerPictures(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	pager := newPager(t).Pictures(
		tui.Picture{Image: img, Row: 2, Col: 2, Cols: 10, Rows: 4},
		tui.Picture{Image: img, Row: 90, Col: 2, Cols: 10, Rows: 4},
	)
	imgs := pager.View().Images
	require.Len(t, imgs, 1, "the second one is below the screen")
	assert.Equal(t, []int{2, 3, 10, 4}, []int{imgs[0].X, imgs[0].Y, imgs[0].Width, imgs[0].Height}, "under the title")
	assert.Equal(t, image.Rect(0, 1, 80, 11), *imgs[0].Clip, "neither over the title nor over the help")

	for range 4 {
		send(pager, "down")
	}
	imgs = pager.View().Images
	require.Len(t, imgs, 1)
	assert.Equal(t, -1, imgs[0].Y, "it moves with the text, its top cut")

	for range 2 {
		send(pager, "down")
	}
	assert.Empty(t, pager.View().Images, "scrolled away")
	send(pager, "G")
	assert.Len(t, pager.View().Images, 1)
}

func TestPagerQuit(t *testing.T) {
	t.Parallel()
	tm := teatest.NewTestModel(t, newPager(t), teatest.WithInitialTermSize(80, 12))
	tm.Send(press("G"))
	tm.Send(press("q"))
	pager, ok := finish(t, tm).(*tui.Pager)
	require.True(t, ok)
	assert.Contains(t, view(pager), "line 100")
}

func TestPagerActions(t *testing.T) {
	t.Parallel()
	ran := []int{}
	action := func(k string, enabled bool) tui.Action {
		return tui.Action{
			Key: key.NewBinding(key.WithKeys(k), key.WithHelp(k, "act "+k)),
			Run: func(row int) tea.Cmd {
				ran = append(ran, row)
				return nil
			},
			Enabled: func(int) bool { return enabled },
		}
	}
	pager := newPager(t).QuitHelp("back").Actions(action("d", true), action("x", false))
	assert.Contains(t, view(pager), "q back • d act d")
	assert.NotContains(t, view(pager), "act x")
	send(pager, "d", "x")
	assert.Equal(t, []int{-1}, ran)
	assert.Contains(t, view(pager), "line 001", "d no longer scrolls")

	pager.Update(tui.StatusMsg{Text: "Marked done", Level: tui.StatusGood})
	assert.Contains(t, view(pager), "Marked done")
	send(pager, "down")
	assert.NotContains(t, view(pager), "Marked done")
}
