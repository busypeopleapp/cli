package e2ee

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
)

// ErrPeerNoIdentity is somebody without an encryption identity.
var ErrPeerNoIdentity = errors.New("they have no encryption identity yet")

// Peer is somebody whose identity the user checks.
type Peer struct {
	User uuid.UUID
	// Version is which of their identities Code is about.
	Version int64
	// Code is the safety code: 60 digits, the same on both sides when
	// nobody stands between them.
	Code string
}

// Peer reads the identity of user, and the safety code with them.
func (d *Device) Peer(ctx context.Context, user uuid.UUID) (*Peer, error) {
	s, err := d.ready(ctx)
	if err != nil {
		return nil, err
	}
	res, err := d.Client.E2eeUsersUserIdIdentityGetWithResponse(ctx, user)
	if errors.Is(err, api.ErrNotFound) {
		return nil, ErrPeerNoIdentity
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // Told by the command, as every API error.
	}
	// The user's own key as this machine has it, not as the server says.
	mine := s.Identity.key()[len(s.Identity.Seed):]
	return &Peer{
		User: user, Version: res.JSON200.Version,
		Code: e2ee.SafetyCode(d.User, mine, user, res.JSON200.SigningKey),
	}, nil
}

// Verify marks p verified: only once the codes were compared.
func (d *Device) Verify(ctx context.Context, p *Peer) error {
	_, err := d.Client.E2eeVerificationsUserIdPutWithResponse(
		ctx,
		p.User,
		api.E2eePutVerificationInput{
			Version: int32(p.Version),
		},
	)
	return err //nolint:wrapcheck // As above.
}

// Same tells whether code, as typed or pasted, is the safety code.
func (p *Peer) Same(code string) bool {
	return p.Code == strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, code)
}

// Lines writes the safety code to read aloud: groups of 5 digits, 4 a line,
// as the apps show it.
func (p *Peer) Lines() []string {
	var lines []string
	for code := p.Code; code != ""; {
		n := min(20, len(code))
		lines, code = append(lines, digits(code[:n], 5)), code[n:]
	}
	return lines
}
