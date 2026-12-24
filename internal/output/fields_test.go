package output_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/output"
)

func TestFieldsMarkdown(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "- **Name:** `*Ada*`\n- **Teams:**\n  - `a`\n  - `b'c`\n", output.FieldsMarkdown([]output.Field{
		{Label: "Name", Value: "*Ada*"}, {Label: "Nickname"}, {Label: "Teams", Value: "a\nb`c"},
	}))
}
