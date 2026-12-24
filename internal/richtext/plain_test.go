package richtext_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/richtext"
)

func TestPlainText(t *testing.T) {
	t.Parallel()
	var doc map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"type": "doc", "content": [
		{"type": "paragraph", "content": [
			{"type": "text", "text": "Ask "},
			{"type": "mention", "attrs": {"id": "u1", "label": "Ada"}},
			{"type": "text", "text": " about it,", "marks": [{"type": "bold"}]},
			{"type": "hard_break"},
			{"type": "text", "text": "then:"}
		]},
		{"type": "bullet_list", "content": [
			{"type": "list_item", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "one"}]}]},
			{"type": "list_item", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "two"}]}]}
		]},
		{"type": "blockquote", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "quoted"}]}]}
	]}`), &doc))
	assert.Equal(t, "Ask @Ada about it,\nthen:\n- one\n- two\n> quoted", richtext.PlainText(doc))
	assert.Empty(t, richtext.PlainText(nil))
}
