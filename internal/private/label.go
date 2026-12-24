package private

import (
	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/i18n"
)

// Encrypted tells whether m is a message of a private chat that didn't
// open.
func Encrypted(m *api.ChatsMessageOutput) bool {
	return m.Ciphertext != nil || (m.Kind == api.ChatsMessageOutputKindEncrypted && ReactionOf(m) == nil)
}

// Label says what such a message is, and why it can't be read.
func Label(loc i18n.Locale, m *api.ChatsMessageOutput) string {
	switch Failure(m) {
	case NoDevice:
		return loc.Get("an encrypted message, which this machine can't read")
	case MissingKey:
		return loc.Get("an encrypted message, sent before this machine was let in the chat")
	case Invalid:
		return loc.Get("an encrypted message that doesn't open: altered, or not from who it says")
	default:
		return loc.Get("an encrypted message")
	}
}
