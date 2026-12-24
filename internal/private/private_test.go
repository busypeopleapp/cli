package private_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/chats"
	"busypeople.tech/cli/internal/commands/e2ee"
	"busypeople.tech/cli/internal/commands/files"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const master = "four words nobody guesses"

var (
	ada = uuid.MustParse(testhelpers.UserID)
	bob = uuid.MustParse(testhelpers.BobID)
)

// world is Ada's bp, not one of her devices yet, on an instance with
// private chats, and Bob, whose app is written apart from bp.
type world struct {
	*testhelpers.PrivateChats

	bp  *testhelpers.SignedIn
	bob *testhelpers.Peer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	f := testhelpers.SignIn(t, messages.Command, chats.Command, files.Command, e2ee.Command)
	f.Env["TZ"] = "UTC"
	p := f.Instance.PrivateChats(f.Instance.E2EE())
	return &world{PrivateChats: p, bp: f, bob: p.Peer(bob)}
}

// ready is newWorld, bp being Ada's first device.
func ready(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.bp.Sys.Stdin = master + "\n"
	ok(t, w.bp, "e2ee", "setup", "--name", "laptop", "--stdin")
	w.bp.Sys.Stdin = ""
	return w
}

// second is another machine of Ada's, added from the key backup.
func second(t *testing.T, w *world) *testhelpers.SignedIn {
	t.Helper()
	f := w.bp.OtherMachine(t)
	f.Env["TZ"] = "UTC"
	f.Sys.Stdin = master + "\n"
	ok(t, f, "e2ee", "restore", "--name", "desk", "--stdin")
	f.Sys.Stdin = ""
	return f
}

// ok runs bp, which must work, and returns its stdout and stderr.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) (string, string) {
	t.Helper()
	code, stdout, stderr := f.Run(t, args...)
	require.Equal(t, exitcode.OK, code, "%v: %s", args, stderr)
	return stdout, stderr
}

// fails runs bp, which must not work, and returns its stderr.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) string {
	t.Helper()
	got, _, stderr := f.Run(t, args...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	return stderr
}

// dm is the direct chat of Ada with Bob, made by bp, Bob in it.
func (w *world) dm(t *testing.T) *testhelpers.PrivateChat {
	t.Helper()
	ok(t, w.bp, "ch", "dm", "bob@example.com")
	c := w.Chats[len(w.Chats)-1]
	w.bob.Follow(c)
	return c
}

// read is what Bob reads in the message number n of c, from 1.
func (w *world) read(c *testhelpers.PrivateChat, n int) map[string]any {
	return w.bob.Read(c, &c.Messages[n-1])
}

func body(text string) string {
	data, _ := json.Marshal(map[string]any{"body": text}) //nolint:errchkjson // A string.
	return string(data)
}

func TestDirectChat(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	assert.Equal(t, "direct", c.Kind)
	assert.EqualValues(t, 1, c.Epoch)
	assert.Empty(t, c.Pending, "both are let in")
	assert.Equal(t, 2, w.bob.Devices(c))

	ok(t, w.bp, "msg", "send", "bob@example.com", "Hello *Bob*")
	assert.Equal(t, "Hello *Bob*", w.read(c, 1)["body"])
	assert.NotContains(t, string(*c.Messages[0].Ciphertext), "Hello")
	id := w.bob.Say(c, body("Hi Ada"))
	w.bob.Say(c, body("In the thread"), id)
	stdout, stderr := ok(t, w.bp, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "Hello *Bob*")
	assert.Contains(t, stdout, "Hi Ada")
	assert.NotContains(t, stdout, "In the thread")
	assert.Empty(t, stderr)
	stdout, _ = ok(t, w.bp, "msg", "ls", "bob@example.com", "--thread", "2")
	assert.Contains(t, stdout, "In the thread")

	stdout, _ = ok(t, w.bp, "--json", "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, `"Hi Ada"`)
	assert.NotContains(t, stdout, "ciphertext")

	// Opened again, the chat there is.
	ok(t, w.bp, "ch", "dm", "bob@example.com")
	assert.Len(t, w.Chats, 1)
	assert.EqualValues(t, 1, c.Epoch, "nothing to change")
}

func TestReactAndEdit(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	hello := w.bob.Say(c, body("Hello"))
	reply := w.bob.Say(c, body("A reply"), hello)
	ok(t, w.bp, "msg", "react", "bob@example.com", "1", "🎉")
	assert.Equal(t, map[string]any{"emoji": "🎉", "message": hello.String(), "on": true}, w.read(c, 3)["reaction"])
	assert.Nil(t, c.Messages[2].ThreadRoot)
	ok(t, w.bp, "msg", "react", "bob@example.com", "2", "👍")
	assert.Equal(t, map[string]any{"emoji": "👍", "message": reply.String(), "on": true}, w.read(c, 4)["reaction"])
	assert.Equal(t, hello, *c.Messages[3].ThreadRoot, "in the thread of the reply")
	w.bob.Say(c, `{"body":"","reaction":{"emoji":"🎉","message":"`+hello.String()+`","on":true}}`)

	reactions := func() []any {
		stdout, _ := ok(t, w.bp, "--json", "msg", "ls", "bob@example.com")
		var list []map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &list), stdout)
		require.Len(t, list, 1, "the reactions are no messages")
		found, _ := list[0]["reactions"].([]any)
		return found
	}
	assert.Equal(t, []any{map[string]any{
		"emoji": "🎉", "users": []any{testhelpers.UserID, testhelpers.BobID},
	}}, reactions())
	ok(t, w.bp, "msg", "unreact", "bob@example.com", hello.String(), "🎉")
	assert.Equal(t, []any{map[string]any{"emoji": "🎉", "users": []any{testhelpers.BobID}}}, reactions())
	assert.Contains(t, fails(t, w.bp, exitcode.Usage, "msg", "react", "bob@example.com", "1", "party"), "not an emoji")
	fails(t, w.bp, exitcode.NotFound, "msg", "react", "bob@example.com", "3", "👍")

	ok(t, w.bp, "msg", "send", "bob@example.com", "Frist")
	n := len(c.Messages)
	ok(t, w.bp, "msg", "edit", "bob@example.com", strconv.Itoa(n), "First")
	assert.Equal(t, "First", w.read(c, n)["body"])
	stdout, _ := ok(t, w.bp, "msg", "history", "bob@example.com", strconv.Itoa(n))
	assert.Contains(t, stdout, "Frist")
}

func TestFiles(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	path := filepath.Join(t.TempDir(), "salaries.txt")
	require.NoError(t, os.WriteFile(path, []byte("a lot"), 0o600))
	ok(t, w.bp, "msg", "send", "bob@example.com", "See", "--attach", path)
	require.Len(t, w.Files, 1)
	for id, f := range w.Files {
		assert.Equal(t, "encrypted", f.Name)
		assert.Equal(t, "application/octet-stream", f.Mime)
		assert.NotContains(t, string(f.Content), "a lot")
		about, _ := w.read(c, 1)["files"].([]any)
		require.Len(t, about, 1)
		file, _ := about[0].(map[string]any)
		assert.Equal(t, "salaries.txt", file["name"])
		assert.Equal(t, id.String(), file["id"])

		// An edit keeps them.
		ok(t, w.bp, "msg", "edit", "bob@example.com", "1", "Look")
		assert.Equal(t, about, w.read(c, 1)["files"])

		// The other machine has the key of the file once it read the message.
		desk := second(t, w)
		ok(t, w.bp, "ch", "dm", "bob@example.com")
		stdout, _ := ok(t, desk, "f", "ls", "--chat", "bob@example.com")
		assert.Contains(t, stdout, "salaries.txt")
		to := t.TempDir()
		ok(t, desk, "f", "download", id.String(), "-o", filepath.Join(to, "got.txt"))
		data, err := os.ReadFile(filepath.Join(to, "got.txt"))
		require.NoError(t, err)
		assert.Equal(t, "a lot", string(data))
	}
}

// Two machines of Ada's, added one after the other, both write.
func TestTwoMachines(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	ok(t, w.bp, "msg", "send", "bob@example.com", "Before")
	desk := second(t, w)
	// From the backup: what was said before is read, but nothing written.
	stdout, _ := ok(t, desk, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "Before")
	assert.Contains(t, fails(t, desk, exitcode.Conflict, "msg", "send", "bob@example.com", "Too soon"),
		"not in the encryption of this chat yet")
	_, stderr := ok(t, desk, "e2ee", "sync")
	assert.Contains(t, stderr, "1 private chat waits")

	ok(t, w.bp, "e2ee", "sync")
	assert.EqualValues(t, 2, c.Epoch, "the first machine lets the second in")
	ok(t, desk, "msg", "send", "bob@example.com", "From the desk")
	stdout, _ = ok(t, w.bp, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "From the desk")
	w.bob.Follow(c)
	assert.Equal(t, 3, w.bob.Devices(c))
	assert.Equal(t, "From the desk", w.read(c, 2)["body"])

	// Up to date, a sync changes nothing and asks for no device.
	claims := w.Counts["POST /e2ee/key-packages/claim"]
	ok(t, w.bp, "e2ee", "sync")
	ok(t, desk, "e2ee", "sync")
	assert.EqualValues(t, 2, c.Epoch)
	assert.Equal(t, claims, w.Counts["POST /e2ee/key-packages/claim"])

	// Revoked, the second is taken out, and reads nothing new.
	ok(t, w.bp, "--yes", "e2ee", "devices", "remove", "desk")
	ok(t, w.bp, "msg", "send", "bob@example.com", "Without the desk")
	w.bob.Follow(c)
	assert.Equal(t, 2, w.bob.Devices(c))
	stdout, stderr = ok(t, desk, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "From the desk")
	assert.NotContains(t, stdout, "Without the desk")
	assert.Contains(t, stderr, "not one of my devices")
}

// Another member's app that has not heard yet of a new device takes it out:
// the next sync lets it in again, though the devices of the chat are those
// bp last matched.
func TestTakenOutByMistake(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	desk := second(t, w)
	ok(t, w.bp, "e2ee", "sync")
	w.bob.Follow(c)
	require.Equal(t, 3, w.bob.Devices(c))

	devices := w.E2EE.Identity.Devices
	w.E2EE.Identity.Devices = devices[:1]
	w.bob.Match(c)
	w.E2EE.Identity.Devices = devices
	require.Equal(t, 2, w.bob.Devices(c))

	ok(t, w.bp, "e2ee", "sync")
	w.bob.Follow(c)
	assert.Equal(t, 3, w.bob.Devices(c))
	ok(t, desk, "msg", "send", "bob@example.com", "Back at the desk")
}

// Followed live, the messages are opened as they come, those of a group
// that changed meanwhile too.
func TestFollow(t *testing.T) {
	t.Parallel()
	w := ready(t)
	w.bp.Answer("POST /realtime/tickets", 501, map[string]any{"type": "NoRealtime", "message": "none"})
	c := w.dm(t)
	w.bob.Say(c, body("Before"))
	const events = "GET /chats/{chat}/events"
	w.Before[events] = func() {
		w.Before[events] = func() { c.Members = []uuid.UUID{bob} } // The end.
		w.bob.Say(c, body("Live"))
		w.bob.Match(c)
		id := w.bob.Say(c, body("With a new key"))
		w.bob.Say(c, `{"body":"","reaction":{"emoji":"🎉","message":"`+id.String()+`","on":true}}`)
	}
	code, stdout, stderr := w.bp.Run(t, "--jsonl", "msg", "ls", "bob@example.com", "--follow")
	assert.Equal(t, exitcode.NotFound, code, stderr)
	var got []any
	for line := range strings.Lines(stdout) {
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m))
		got = append(got, m["body"])
	}
	assert.Equal(t, []any{"Before", "Live", "With a new key"}, got)
}

func TestGroup(t *testing.T) {
	t.Parallel()
	w := ready(t)
	ok(t, w.bp, "ch", "group", "bob@example.com", "--name", "Lunch")
	c := w.Chats[0]
	assert.Equal(t, "Lunch", c.Name)
	w.bob.Follow(c)
	sam := w.Peer(uuid.MustParse(testhelpers.SamOneID))
	ok(t, w.bp, "ch", "m", "add", c.ID.String(), testhelpers.SamOneID)
	sam.Follow(c)
	assert.Equal(t, 3, sam.Devices(c), "let in by the command that added them")
	ok(t, w.bp, "msg", "send", c.ID.String(), "Pizza?")
	assert.Equal(t, "Pizza?", sam.Read(c, &c.Messages[0])["body"])

	ok(t, w.bp, "ch", "m", "rm", c.ID.String(), testhelpers.SamOneID)
	w.bob.Follow(c)
	assert.Equal(t, 2, w.bob.Devices(c))
	ok(t, w.bp, "msg", "send", c.ID.String(), "Without Sam")
	assert.Equal(t, "Without Sam", w.read(c, 2)["body"])
	assert.Nil(t, sam.Read(c, &c.Messages[1]))
}

func TestPrivateChannel(t *testing.T) {
	t.Parallel()
	w := ready(t)
	ok(t, w.bp, "ch", "create", "secret", "--visibility", "private", "--member", "bob@example.com")
	c := w.Chats[0]
	assert.Equal(t, "channel", c.Kind)
	w.bob.Follow(c)
	ok(t, w.bp, "msg", "send", "secret", "Hush")
	assert.Equal(t, "Hush", w.read(c, 1)["body"])
}

// A chat Bob made: bp joins it, and reads what came after it was let in.
func TestInvited(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.Add("group", "Lunch", bob, ada)
	assert.Contains(t, fails(t, w.bp, exitcode.Conflict, "msg", "send", c.ID.String(), "Hi"), "not in the encryption")
	assert.Zero(t, c.Epoch, "its creator starts it")
	w.bob.Start(c)
	w.bob.Say(c, body("Welcome"))
	stdout, _ := ok(t, w.bp, "msg", "ls", c.ID.String())
	assert.Contains(t, stdout, "Welcome")
	assert.Empty(t, w.Welcomes, "taken")
	ok(t, w.bp, "msg", "send", c.ID.String(), "Thanks")
	assert.Equal(t, "Thanks", w.read(c, 2)["body"])
}

// The changes of others first: bp catches up, then does its own.
func TestConflict(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	sam := w.Peer(uuid.MustParse(testhelpers.SamOneID))
	c.Members = append(c.Members, sam.User)
	w.Before["POST /chats/{chat}/mls/commits"] = func() { w.bob.Match(c) }
	ok(t, w.bp, "msg", "send", "bob@example.com", "Hello")
	assert.EqualValues(t, 2, c.Epoch, "Bob's change did it")
	assert.Equal(t, "Hello", w.read(c, 1)["body"])

	c.Members = c.Members[:2]
	w.Before["POST /chats/{chat}/mls/commits"] = func() { w.bob.Match(c) }
	ok(t, w.bp, "msg", "send", "bob@example.com", "Again")
	assert.EqualValues(t, 3, c.Epoch)
	assert.Equal(t, 2, w.bob.Devices(c))
}

// The answer of a change is lost: bp knows it as its own later.
func TestLostAnswer(t *testing.T) {
	t.Parallel()
	w := ready(t)
	w.Lose["POST /chats/{chat}/mls/commits"] = true
	_, stderr := ok(t, w.bp, "ch", "dm", "bob@example.com")
	assert.Contains(t, stderr, "could not be started")
	c := w.Chats[0]
	assert.EqualValues(t, 1, c.Epoch, "it was")
	ok(t, w.bp, "msg", "send", "bob@example.com", "Hello")
	assert.EqualValues(t, 1, c.Epoch)
	w.bob.Follow(c)
	assert.Equal(t, "Hello", w.read(c, 1)["body"])

	sam := w.Peer(uuid.MustParse(testhelpers.SamOneID))
	c.Members = append(c.Members, sam.User)
	w.Lose["POST /chats/{chat}/mls/commits"] = true
	ok(t, w.bp, "msg", "send", "bob@example.com", "One")
	ok(t, w.bp, "msg", "send", "bob@example.com", "Two")
	assert.EqualValues(t, 2, c.Epoch)
	sam.Follow(c)
	assert.Equal(t, "Two", sam.Read(c, &c.Messages[2])["body"])
}

// The encryption starts over between the sealing of a message and its
// post: it is sealed again.
func TestStartedOver(t *testing.T) {
	t.Parallel()
	w := ready(t)
	c := w.dm(t)
	ok(t, w.bp, "msg", "send", "bob@example.com", "Old")
	w.Before["POST /chats/{chat}/messages"] = c.Restart
	ok(t, w.bp, "msg", "send", "bob@example.com", "New")
	require.Len(t, c.Messages, 2)
	assert.EqualValues(t, 1, *c.Messages[1].Generation)
	w.bob.Follow(c)
	assert.Equal(t, "New", w.read(c, 2)["body"])
	stdout, _ := ok(t, w.bp, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "Old", "its key stays")
	assert.Contains(t, stdout, "New")

	// Bob comes first.
	w.Before["POST /chats/{chat}/messages"] = func() {
		c.Restart()
		w.bob.Start(c)
	}
	ok(t, w.bp, "msg", "send", "bob@example.com", "Newer")
	assert.Equal(t, "Newer", w.read(c, 3)["body"])
}

// What the server could try: a welcome given as another chat's, a message
// given as someone else's, another chat's, or altered.
func TestTampered(t *testing.T) {
	t.Parallel()
	w := ready(t)
	one, two := w.Add("group", "One", bob, ada), w.Add("group", "Two", bob, ada)
	w.bob.Start(one)
	w.bob.Start(two)
	w.Welcomes = w.Welcomes[:1]
	w.Welcomes[0].Chat = two.ID
	assert.Contains(t, fails(t, w.bp, exitcode.Conflict, "msg", "send", two.ID.String(), "Hi"), "not in the encryption")

	c := w.dm(t)
	w.bob.Say(c, body("As Ada"))
	c.Messages[0].Author = &ada
	w.bob.Say(c, body("Moved"))
	c.Messages[1].Id = uuid.New()
	w.bob.Say(c, body("Altered"))
	(*c.Messages[2].Ciphertext)[40] ^= 1
	stdout, _ := ok(t, w.bp, "msg", "ls", c.ID.String())
	for _, text := range []string{"As Ada", "Moved", "Altered"} {
		assert.NotContains(t, stdout, text)
	}
	assert.Equal(t, 3, strings.Count(stdout, "doesn't open"))
}

// A device the server adds to Bob, that his identity didn't sign, is not
// let in.
func TestUntrustedDevice(t *testing.T) {
	t.Parallel()
	w := ready(t)
	eve := w.Peer(uuid.MustParse(testhelpers.SamOneID))
	added := w.E2EE.Peers[eve.User].Devices[0]
	w.E2EE.Peers[bob].Devices = append(w.E2EE.Peers[bob].Devices, added)
	c := w.dm(t)
	assert.Equal(t, 2, w.bob.Devices(c))
	for _, one := range w.Welcomes {
		assert.NotEqual(t, eve.Device, one.Device)
	}
}

// Without being one of her devices, bp says why it reads nothing, and
// writes nothing.
func TestNoDevice(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.Add("direct", "", bob, ada)
	w.bob.Start(c)
	w.bob.Say(c, body("Hello"))
	stdout, stderr := ok(t, w.bp, "msg", "ls", "bob@example.com")
	assert.Contains(t, stdout, "an encrypted message, which this machine can't read")
	assert.Contains(t, stderr, "bp e2ee setup")
	fails(t, w.bp, exitcode.NotFound, "msg", "send", "bob@example.com", "Hi")
	fails(t, w.bp, exitcode.NotFound, "ch", "group", "bob@example.com")
	assert.Len(t, w.Chats, 1, "nothing is made")
}
