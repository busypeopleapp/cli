package blocks_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/blocks"
)

func TestExcerpts(t *testing.T) {
	t.Parallel()
	const (
		ada  = "01a25b43-cd25-71e6-a539-6ee1e96f0b45"
		bob  = "0199b000-0000-7000-8000-000000000602"
		gone = "0199b000-0000-7000-8000-000000000699"
		task = "0199e000-0000-7000-8000-000000000001"
		page = "0199e000-0000-7000-8000-000000000002"
	)
	src := &source{
		names: map[string]string{
			"member:" + ada: "Ada Lovelace",
			"member:" + bob: "Bob Martin",
			"page:" + page:  "Plan",
		},
		tasks: map[string]blocks.Task{task: {Number: 124, Name: "Ship the cart"}},
	}
	// { and } stand for the marks around the words found. The cuts are those
	// PostgreSQL's ts_headline makes.
	marks := strings.NewReplacer("{", "\u0002", "}", "\u0003")
	cases := [][2]string{
		{"", ""},
		{"the {cart} (new) [draft] ships", "the {cart} (new) [draft] ships"},
		{"Ask [@member](member:" + ada + ") for the {cart}", "Ask @Ada Lovelace for the {cart}"},
		{"[$task](task:" + task + ") in [#page](page:" + page + ")", "#124 Ship the cart in Plan"},
		{"see [the plan](page:" + page + ")", "see the plan (Plan)"},
		{"[@member](member:" + gone + ") left", "@member left"},
		{"read [report.pdf](file:" + page + ")", "read report.pdf"},
		// Cut at the start.
		{"member](member:" + ada + ") and [@member](member:" + bob + ") ship", "@Ada Lovelace and @Bob Martin ship"},
		{"member:" + ada + ") ships", "@Ada Lovelace ships"},
		{"cd25-71e6-a539-6ee1e96f0b45) and the {cart}", "… and the {cart}"},
		// Cut at the end.
		{"the {cart}, [@member](member:" + ada, "the {cart}, @Ada Lovelace"},
		{"the {cart}, [@member](member:01a25b43", "the {cart}, @…"},
		{"the {cart}, [$task](task", "the {cart}, $…"},
		{"the {cart}, [@member", "the {cart}, @…"},
		{"the {cart}, [report.pdf](file:0199", "the {cart}, report.pdf"},
		// The words found are in the references themselves.
		{"{member}]({member}:" + ada + ") and [@{member}]({member}:" + bob + ")", "@Ada Lovelace and @Bob Martin"},
		{"[@member](member:{0199b000}-0000-7000-8000-000000000602) [$task](task:{0199e000}", "@Bob Martin $…"},
	}
	in, want := make([]string, len(cases)), make([]string, len(cases))
	for i, c := range cases {
		in[i], want[i] = marks.Replace(c[0]), marks.Replace(c[1])
	}
	assert.Equal(t, want, blocks.Excerpts(t.Context(), src, in))
	assert.ElementsMatch(t, []blocks.Ref{
		{Kind: blocks.KindMember, ID: ada}, {Kind: blocks.KindMember, ID: bob}, {Kind: blocks.KindMember, ID: gone},
		{Kind: blocks.KindTask, ID: task}, {Kind: blocks.KindPage, ID: page},
	}, src.prefetched, "each once, all at once")
	assert.Equal(t, "the cart", blocks.Unmarked(marks.Replace("the {cart}")))
}
