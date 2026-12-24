package app

import (
	"net/mail"
	"strings"
)

// Address is someone's email, with their name when it was given.
type Address struct{ Email, First, Last string }

// ParseAddress reads an email, with a name or not, as in a mail: "Ada
// Lovelace <ada@example.com>". The first word is the first name, the
// others the last one.
func (st *State) ParseAddress(text string) (Address, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(text))
	if err != nil {
		return Address{}, UsageError{Err: st.Locale.Errorf("%s is not an email", text)}
	}
	first, last, _ := strings.Cut(strings.TrimSpace(a.Name), " ")
	return Address{Email: a.Address, First: first, Last: strings.TrimSpace(last)}, nil
}
