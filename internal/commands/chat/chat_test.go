package chat_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/commands/chat"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// The client is full screen: chatview tests it. Without a terminal, bp
// says what to use instead, and asks the server nothing.
func TestNeedsATerminal(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, chat.Command)
	for want, args := range map[string][]string{
		"use bp messages ls": {"c", "general"},
		"expected arguments": {"chat", "general", "design"},
	} {
		code, stdout, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, want)
	}
	assert.Empty(t, f.Calls())
}
