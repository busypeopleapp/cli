package chatview_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/chats"
	"busypeople.tech/cli/internal/commands/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// A private chat is read and written as the others, and those the user is
// let in are joined while the view is open.
func TestPrivateChat(t *testing.T) {
	t.Parallel()
	var p *testhelpers.PrivateChats
	var peer *testhelpers.Peer
	f := testhelpers.SignIn(t, e2ee.Command, chats.Command, probe(t, "", func(u *user) {
		c := p.Chats[0]
		assert.Regexp(t, `Bob Martin.*  end-to-end encrypted `, u.screen())
		assert.Contains(t, u.screen(), "Hello Ada")
		assert.Contains(t, u.screen(), "🎉 1", "the reaction is on its message")
		u.press([]rune("Hi")...)
		u.press(tea.KeyEnter)
		assert.Contains(t, u.screen(), "Hi")
		m := &c.Messages[len(c.Messages)-1]
		assert.Equal(t, "Hi", peer.Read(c, m)["body"])

		// The last text changed.
		u.press(tea.KeyUp, 'e', '!', tea.KeyEnter)
		m = &c.Messages[len(c.Messages)-1]
		assert.Equal(t, "Hi!", peer.Read(c, m)["body"])
		assert.Contains(t, u.screen(), "Hi!")
	}))
	p = f.Instance.PrivateChats(f.Instance.E2EE())
	peer = p.Peer(uuid.MustParse(testhelpers.BobID))
	f.Sys.Stdin = "four words nobody guesses\n"
	run := func(args ...string) {
		code, _, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	run("e2ee", "setup", "--name", "laptop", "--stdin")
	run("ch", "dm", "bob@example.com")
	c := p.Chats[0]
	peer.Follow(c)
	hello := peer.Say(c, `{"body":"Hello Ada"}`)
	peer.Say(c, `{"body":"","reaction":{"emoji":"🎉","message":"`+hello.String()+`","on":true}}`)
	invited := p.Add("group", "Lunch", peer.User, uuid.MustParse(testhelpers.UserID))
	peer.Start(invited)
	require.Len(t, p.Welcomes, 1)
	run("probe")
	assert.Empty(t, p.Welcomes, "joined")
}
