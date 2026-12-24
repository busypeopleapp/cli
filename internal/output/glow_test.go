package output_test

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

// read is what a fake reader saw: the reading, the file's text and the
// other files beside it.
type read struct {
	reading output.Reading
	text    string
	files   []string
}

// fakeReader returns a reader recording what it is given in got.
func fakeReader(t *testing.T, got *[]read) output.Reader {
	t.Helper()
	return func(_ context.Context, r output.Reading) error {
		text, err := os.ReadFile(r.Path)
		require.NoError(t, err)
		entries, err := os.ReadDir(filepath.Dir(r.Path))
		require.NoError(t, err)
		var files []string
		for _, e := range entries {
			if e.Name() != filepath.Base(r.Path) {
				files = append(files, e.Name())
			}
		}
		*got = append(*got, read{reading: r, text: string(text), files: files})
		return nil
	}
}

func TestReaderShowsLongMarkdown(t *testing.T) {
	t.Parallel()
	var got []read
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 80, 5, true },
		Locale:   testhelpers.Locale(t, "en_US"),
		Stdin:    strings.NewReader(""),
		Reader:   fakeReader(t, &got),
	})
	require.NoError(t, err)

	require.NoError(t, p.Markdown(t.Context(), nil, "Short."))
	assert.Empty(t, got, "text that fits is printed")
	assert.Contains(t, out.String(), "Short.")

	long := "# Title\n\none\n\ntwo\n\nthree\n\nfour\n"
	require.NoError(t, p.Markdown(t.Context(), nil, long))
	require.Len(t, got, 1)
	assert.Equal(t, long, got[0].text)
	assert.Equal(t, "page.md", filepath.Base(got[0].reading.Path))
	assert.Equal(t, got[0].reading.Root, filepath.Dir(got[0].reading.Path), "shown by its name alone")
	assert.Equal(t, uint(120), got[0].reading.Width)
	assert.Empty(t, got[0].reading.Pictures)
	assert.NoDirExists(t, filepath.Dir(got[0].reading.Path), "the folder is removed afterwards")
}

func TestReaderEdit(t *testing.T) {
	t.Parallel()
	var got []string
	var editable []bool
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 80, 5, true },
		Locale:   testhelpers.Locale(t, "en_US"),
		Stdin:    strings.NewReader(""),
		Reader: func(ctx context.Context, r output.Reading) error {
			editable = append(editable, r.Edit != nil)
			if r.Edit == nil {
				return nil
			}
			for range 2 {
				require.NoError(t, r.Edit(ctx))
				text, errRead := os.ReadFile(r.Path)
				require.NoError(t, errRead)
				got = append(got, string(text))
			}
			return nil
		},
	})
	require.NoError(t, err)
	p.Rewrite(func(_ context.Context, md string) string { return strings.ReplaceAll(md, "#1", "Write the notes") })

	long := "# Title\n\none\n\ntwo\n\nthree\n\nfour\n"
	require.NoError(t, p.Markdown(t.Context(), nil, long))
	edits := 0
	edit := &output.Edit{
		Editor: func(_ context.Context, md string) (string, error) { return md + "\n- [x] #1\n", nil },
		Change: func(_ context.Context, change func(string) (string, error)) (output.Edited, error) {
			edits++
			if edits > 1 {
				return output.Edited{}, nil // left as it was
			}
			text, errChange := change(long)
			return output.Edited{Shown: text, Source: text}, errChange
		},
	}
	require.NoError(t, p.EditableMarkdown(t.Context(), nil, long, nil, nil, edit))
	assert.Equal(t, []bool{false, true}, editable, "e only with an edit")
	assert.Equal(t, []string{long + "\n- [x] Write the notes\n", long + "\n- [x] Write the notes\n"}, got,
		"the edited text, rewritten, then the same when nothing changed")
}

func TestReaderPictures(t *testing.T) {
	t.Parallel()
	prefixes := []string{"x-busypeople:file:"}
	pictures := func(context.Context, string, int) (image.Image, error) {
		return image.NewNRGBA(image.Rect(0, 0, 40, 20)), nil
	}
	run := func(protocol images.Protocol) []read {
		var got []read
		var out bytes.Buffer
		p, err := output.New(&out, output.Options{
			Terminal: true,
			Size:     func() (int, int, bool) { return 80, 5, true },
			Locale:   testhelpers.Locale(t, "en_US"),
			Stdin:    strings.NewReader(""),
			Reader:   fakeReader(t, &got),
			Images: func() (images.Support, error) {
				return images.Support{Protocol: protocol, CellWidth: 10, CellHeight: 20}, nil
			},
		})
		require.NoError(t, err)
		require.NoError(
			t,
			p.MarkdownPictures(t.Context(), nil, withPicture+"\nMore.\n\nAnd more.\n", prefixes, pictures),
		)
		return got
	}

	for _, protocol := range []images.Protocol{images.Kitty, images.ITerm, images.Sixel} {
		got := run(protocol)
		require.Len(t, got, 1)
		assert.Equal(t, protocol, got[0].reading.Pictures)
		assert.Equal(t, []string{"picture-1.png"}, got[0].files)
		assert.Contains(t, got[0].text, "![shot.png](picture-1.png)")
		assert.Contains(t, got[0].text, "![away](https://example.com/a.png)", "pictures of other sites stay")
	}

	got := run(images.Blocks)
	require.Len(t, got, 1, "tall text opens in the reader whatever the terminal draws")
	assert.Empty(t, got[0].reading.Pictures)
	assert.Empty(t, got[0].files)
	assert.Contains(t, got[0].text, "[image: shot.png]", "a picture the reader can't draw shows as text")
}

// blockPage is a page with the same diagram twice, one in a list, and a
// formula.
const blockPage = "# Plan\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\nThen.\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\n" +
	"$$\nx^2\n$$\n\n```go\nx := 1\n```\n"

// editBlocks opens blockPage in a reader that edits block n, keys typed in
// its text area, and returns the page saved, the text shown before and
// after, and the reading.
func editBlocks(t *testing.T, n int, keys ...string) (string, []string, output.Reading) {
	t.Helper()
	return editBlocksWith(t, nil, n, keys...)
}

// editBlocksWith is editBlocks with the user's editor, nil for none.
func editBlocksWith(
	t *testing.T,
	editor func(ctx context.Context, source, extension string) (string, error),
	n int,
	keys ...string,
) (string, []string, output.Reading) {
	t.Helper()
	latest := "A line added meanwhile.\n\n" + blockPage
	var saved string
	var shown []string
	var reading output.Reading
	p, err := output.New(&bytes.Buffer{}, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 80, 12, true },
		Locale:   testhelpers.Locale(t, "en_US"),
		Stdin:    testhelpers.Keys(keys...),
		Images: func() (images.Support, error) {
			return images.Support{Protocol: images.Kitty, CellWidth: 10, CellHeight: 20}, nil
		},
		Reader: func(ctx context.Context, r output.Reading) error {
			reading = r
			for i := range 2 {
				text, errRead := os.ReadFile(r.Path)
				require.NoError(t, errRead)
				shown = append(shown, string(text))
				if i == 0 {
					require.NoError(t, r.EditBlock(ctx, n))
				}
			}
			return nil
		},
	})
	require.NoError(t, err)
	pictures := func(_ context.Context, ref string, _ int) (image.Image, error) {
		if strings.Contains(ref, "bad") {
			return nil, output.ErrSource
		}
		return image.NewNRGBA(image.Rect(0, 0, 40, 20)), nil
	}
	edit := &output.Edit{
		Source:      blockPage,
		BlockEditor: editor,
		Change: func(_ context.Context, change func(string) (string, error)) (output.Edited, error) {
			text, errChange := change(latest)
			if errChange == nil {
				saved = text
			}
			return output.Edited{Shown: text, Source: text}, errChange
		},
	}
	prefixes := []string{output.DiagramPrefix, output.MathPrefix}
	require.NoError(t, p.EditableMarkdown(t.Context(), nil, blockPage, prefixes, pictures, edit))
	return saved, shown, reading
}

func TestReaderEditBlock(t *testing.T) {
	t.Parallel()
	const down, save = "\x1b[B", "\x13"
	saved, shown, reading := editBlocks(t, 1, down+down, "\x1b[F", " --> c", save)
	assert.Equal(t, "A line added meanwhile.\n\n# Plan\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\nThen.\n\n"+
		"```mermaid\nflowchart LR\n  a --> b --> c\n```\n\n$$\nx^2\n$$\n\n```go\nx := 1\n```\n", saved,
		"the second of two same diagrams changes, on the latest text, and nothing else")
	assert.Equal(t, 3, strings.Count(shown[0], output.BlockMark+"[ Edit ]"), "two diagrams and a formula, not the code")
	assert.Contains(t, shown[1], "A line added meanwhile.")
	assert.Equal(t, images.Kitty, reading.Pictures)

	saved, _, _ = editBlocks(t, 2, "2", save)
	assert.Contains(t, saved, "$$\n2x^2\n$$\n")
}

func TestReaderEditBlockRefused(t *testing.T) {
	t.Parallel()
	const save, esc = "\x13", "\x1b"
	saved, shown, _ := editBlocks(t, 0, "x", esc, esc)
	assert.Empty(t, saved, "esc twice leaves the block as it was")
	assert.Equal(t, shown[0], shown[1])

	saved, _, _ = editBlocks(t, 0, "bad ", save, esc, esc)
	assert.Empty(t, saved, "a source that can't be drawn isn't saved at once")

	saved, shown, _ = editBlocks(t, 0, "bad ", save, save)
	assert.Contains(t, saved, "```mermaid\nbad flowchart LR\n", "saved when asked again")
	assert.Contains(t, shown[1], "bad flowchart LR", "shown as its source")
	assert.Contains(t, shown[1], "This source can't be drawn")

	saved, _, _ = editBlocks(t, 0, "```\r", save, esc, esc)
	assert.Empty(t, saved, "a fence would end the block")
}

func TestReaderEditBlockEditor(t *testing.T) {
	t.Parallel()
	var opened []string
	editor := func(add string) func(context.Context, string, string) (string, error) {
		return func(_ context.Context, source, extension string) (string, error) {
			opened = append(opened, extension+": "+source)
			return source + add, nil
		}
	}
	saved, _, _ := editBlocksWith(t, editor("  b --> c\n"), 0)
	assert.Contains(
		t,
		saved,
		"```mermaid\nflowchart LR\n  a --> b\n  b --> c\n```\n\nThen.",
		"saved when the editor quits",
	)
	saved, _, _ = editBlocksWith(t, editor("+1\n"), 2)
	assert.Contains(t, saved, "$$\nx^2\n+1\n$$\n")
	assert.Equal(t, []string{"mmd: flowchart LR\n  a --> b\n", "tex: x^2\n"}, opened)

	saved, _, _ = editBlocksWith(t, editor(""), 0)
	assert.Empty(t, saved, "nothing changed")

	const down, enter = "\x1b[B", "\r"
	saved, _, _ = editBlocksWith(t, editor("  bad\n"), 0, down, enter)
	assert.Contains(t, saved, "  a --> b\n  bad\n```", "refused, saved anyway")
	saved, _, _ = editBlocksWith(t, editor("  bad\n"), 0, down+down, enter)
	assert.Empty(t, saved, "refused, left")

	opened = nil
	again := func(_ context.Context, source, _ string) (string, error) {
		opened = append(opened, source)
		if len(opened) == 1 {
			return source + "  bad\n", nil
		}
		return strings.Replace(source, "bad", "b --> c", 1), nil
	}
	saved, _, _ = editBlocksWith(t, again, 0, enter)
	assert.Equal(t, []string{"flowchart LR\n  a --> b\n", "flowchart LR\n  a --> b\n  bad\n"}, opened,
		"refused, the editor opens again on what it wrote")
	assert.Contains(t, saved, "  a --> b\n  b --> c\n```")
}
