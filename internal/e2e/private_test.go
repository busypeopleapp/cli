package e2e_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What bp e2ee link shows: the code to approve, and the digits the other
// device must show too.
var (
	linkCode   = regexp.MustCompile(`Code: (\S+)`)
	linkDigits = regexp.MustCompile(`these digits: (.+)`)
)

// TestPrivateChat has a member who uses bp and one who uses the web app
// talk in an end-to-end encrypted chat, then gives each of them the other
// app too.
func TestPrivateChat(t *testing.T) {
	t.Parallel()
	if os.Getenv("BP_E2E") == "" {
		t.Skip("needs Docker: make e2e")
	}
	s := startStack(t, "Alice", "Bob")
	s.openBrowser(t)
	bobWeb := s.openWeb(t, "Bob")
	bobWeb.setUpEncryption(t)
	// Alice's browser only signs her bp in: it has no key yet.
	aliceWeb := s.openWeb(t, "Alice")
	alice := s.newMachine(t, aliceWeb)
	alice.runWith(t, masterPassword+"\n", "e2ee", "setup", "--name", "Terminal", "--stdin")
	t.Log("Bob's browser and Alice's bp are devices")

	var made struct {
		ID string `json:"id"`
	}
	out := alice.run(t, "--json", "chats", "dm", address("Bob"))
	require.NoError(t, json.Unmarshal([]byte(out), &made), out)
	chat := made.ID
	alice.run(t, "messages", "send", chat, "Hello from the terminal")
	bobWeb.openChat(t, chat)
	bobWeb.sees(t, "Hello from the terminal")
	bobWeb.send(t, "Hello from the browser")
	hello := alice.sees(t, chat, "Hello from the browser", nil)
	t.Log("messages go both ways")

	alice.run(t, "messages", "react", chat, hello.ID, "🎉")
	bobWeb.seesReaction(t, "Hello from the browser", "🎉")
	bobWeb.react(t, "Hello from the terminal", "👍")
	mine := alice.sees(t, chat, "Hello from the terminal", func(m chatMessage) bool {
		return slices.ContainsFunc(m.Reactions, func(r reaction) bool { return r.Emoji == "👍" })
	})
	t.Log("reactions go both ways")

	alice.run(t, "messages", "edit", chat, mine.ID, "Changed in the terminal")
	bobWeb.sees(t, "Changed in the terminal")
	bobWeb.edit(t, "Hello from the browser", "Changed in the browser")
	alice.sees(t, chat, "Changed in the browser", nil)
	t.Log("changes go both ways")

	testFiles(t, s, alice, bobWeb, chat)

	// Alice's browser becomes her second device, approved by bp. It reads
	// what is said from now on: the web app reads the key backup only when
	// it is opened with its password.
	code := aliceWeb.showLinkCode(t)
	forgetDevices()
	alice.run(t, "--yes", "e2ee", "approve", code)
	aliceWeb.seesEncryptionReady(t)
	alice.run(t, "e2ee", "sync")
	aliceWeb.openChat(t, chat)
	aliceWeb.send(t, "Hello from Alice's browser")
	alice.sees(t, chat, "Hello from Alice's browser", nil)
	bobWeb.sees(t, "Hello from Alice's browser")
	t.Log("bp added a browser")

	// Bob's bp becomes his second device, approved by the web app.
	bob := s.newMachine(t, bobWeb)
	link := bob.start(t, "e2ee", "link", "--name", "Terminal")
	code, digits := link.shows(t, linkCode), link.shows(t, linkDigits)
	forgetDevices()
	bobWeb.approve(t, code, digits)
	link.wait(t)
	bobWeb.openChat(t, chat)
	bobWeb.send(t, "Is my terminal here?")
	bob.sees(t, chat, "Is my terminal here?", nil)
	bob.run(t, "messages", "send", chat, "Hello from Bob's terminal")
	alice.sees(t, chat, "Hello from Bob's terminal", nil)
	aliceWeb.sees(t, "Hello from Bob's terminal")
	bobWeb.sees(t, "Hello from Bob's terminal")
	t.Log("the web app added a bp")
}

// forgetDevices waits for the web apps to forget the devices they know, to
// be called before a member adds one. They keep them for 10 seconds
// (IDENTITY_TTL_MS of the web app), and take out of a chat a device they
// don't know: one added meanwhile by another app would be out for a while.
func forgetDevices() { time.Sleep(11 * time.Second) }

// testFiles sends a file each way, and compares what the other one gets.
func testFiles(t *testing.T, s *stack, bp *machine, w *web, chat string) {
	t.Helper()
	// More than one encrypted chunk.
	fromBP, fromWeb := randomBytes(200_000), randomBytes(150_000)
	sent := filepath.Join(t.TempDir(), "terminal.bin")
	require.NoError(t, os.WriteFile(sent, fromBP, 0o600))
	bp.run(t, "messages", "send", chat, "--attach", sent)
	assert.True(t, bytes.Equal(fromBP, w.download(t, s, "terminal.bin")), "the web app got another file than bp sent")

	// The browser reads it as another user.
	require.NoError(t, os.WriteFile(filepath.Join(s.shared, "browser.bin"), fromWeb, 0o644))
	w.sendFile(t, "browser.bin")
	got := bp.sees(t, chat, "", func(m chatMessage) bool {
		return len(m.Files) == 1 && m.Files[0].Name == "browser.bin"
	})
	received := filepath.Join(t.TempDir(), "browser.bin")
	bp.run(t, "files", "download", got.Files[0].ID, "--output", received)
	data, err := os.ReadFile(received)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(fromWeb, data), "bp got another file than the web app sent")
	t.Log("files go both ways")
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}
