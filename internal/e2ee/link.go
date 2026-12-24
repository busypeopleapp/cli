package e2ee

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
)

var (
	// ErrLinkCode is a text that is not a link code.
	ErrLinkCode = errors.New("not a link code")
	// ErrLinkOver is a link that expired, or was used.
	ErrLinkOver = errors.New("the link expired, or was used")
	// ErrLinkKey is a server showing another key than the new device's.
	ErrLinkKey = errors.New("the key of the link is not the one of its code")
	// ErrPastKeys is a machine linked, whose read keys of the past messages
	// couldn't be read from the backup: BackUp tries again.
	ErrPastKeys = errors.New("linked, without the keys of the past messages")
)

// LinkPoll is how often a new device asks whether it was approved.
const LinkPoll = 2 * time.Second

// Link is this machine asking to be a device of the identity: another
// device reads Code, both show Fingerprint.
type Link struct {
	Code        string
	Fingerprint string
	ExpiresAt   time.Time

	d   *Device
	id  uuid.UUID
	key *ecdh.PrivateKey
}

// LinkRequest is another device asking, read from its code.
type LinkRequest struct {
	Fingerprint string

	d   *Device
	id  uuid.UUID
	key *ecdh.PublicKey
}

// linkPayload is what a device sends to a new one, as the apps write it.
type linkPayload struct {
	// Backup is the key of the backup, when the sender has it.
	Backup    *linkBackup `json:"backup,omitempty"`
	SecretKey []byte      `json:"secret_key"`
	V         int         `json:"v"`
	Version   int64       `json:"version"`
}

type linkBackup struct {
	Key     []byte `json:"key"`
	Version int64  `json:"version"`
}

// StartLink asks to make this machine a device of the user's identity.
func (d *Device) StartLink(ctx context.Context) (*Link, error) {
	if err := d.joinable(ctx); err != nil {
		return nil, err
	}
	key, err := ecdh.X25519().GenerateKey(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to make a key: %w", err)
	}
	res, err := d.Client.E2eeLinksPostWithResponse(ctx, api.E2eePostLinkInput{PublicKey: key.PublicKey().Bytes()})
	if err != nil {
		return nil, err //nolint:wrapcheck // Told by the command, as every API error.
	}
	return &Link{
		Code:        e2ee.LinkCode(res.JSON201.Id, key.PublicKey()),
		Fingerprint: digits(e2ee.Fingerprint(key.PublicKey()), 4),
		ExpiresAt:   res.JSON201.ExpiresAt,
		d:           d, id: res.JSON201.Id, key: key,
	}, nil
}

// Wait waits for another device to approve, asking every every, then makes
// this machine a device named name. With the key of the backup, which comes
// along, the read keys of the past messages are restored too (ErrPastKeys
// when only that fails).
func (l *Link) Wait(ctx context.Context, name string, every time.Duration) error {
	payload, err := l.payload(ctx, every)
	if err != nil {
		return err
	}
	return l.d.Store.Exclusive(ctx, func() error {
		res, errGet := l.d.Client.E2eeIdentityGetWithResponse(ctx)
		if errGet != nil {
			return errGet //nolint:wrapcheck // As above.
		}
		id, errID := identityOf(payload.SecretKey, res.JSON200)
		if errID != nil {
			return errID
		}
		if err = l.d.register(ctx, id, name); err != nil || payload.Backup == nil {
			return err
		}
		b := &backupRecord{Key: payload.Backup.Key, Version: payload.Backup.Version}
		if err = l.d.Store.Save(recordBackup, b); err != nil {
			return err
		}
		if _, err = l.d.pull(ctx, b); err != nil {
			return fmt.Errorf("%w: %w", ErrPastKeys, err)
		}
		return nil
	})
}

// ReadLink reads the code another device shows.
func (d *Device) ReadLink(ctx context.Context, code string) (*LinkRequest, error) {
	id, key, err := e2ee.ParseLinkCode(strings.TrimRight(strings.TrimSpace(code), "="))
	if err != nil {
		return nil, ErrLinkCode
	}
	if _, err = d.ready(ctx); err != nil {
		return nil, err
	}
	res, err := d.Client.E2eeLinksIdGetWithResponse(ctx, id)
	if errors.Is(err, api.ErrNotFound) {
		return nil, ErrLinkOver
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // As above.
	}
	switch {
	case !bytes.Equal(res.JSON200.PublicKey, key.Bytes()):
		return nil, ErrLinkKey
	case res.JSON200.Answered:
		return nil, ErrLinkOver
	}
	return &LinkRequest{Fingerprint: digits(e2ee.Fingerprint(key), 4), d: d, id: id, key: key}, nil
}

// Approve sends the identity to the device that asks, sealed to its key:
// only once the user compared the fingerprints.
func (r *LinkRequest) Approve(ctx context.Context) error {
	s, err := r.d.ready(ctx)
	if err != nil {
		return err
	}
	payload := linkPayload{SecretKey: s.Identity.Seed, V: 1, Version: s.Identity.Version}
	b, err := r.d.backupKept()
	if err != nil {
		return err
	}
	if b != nil {
		payload.Backup = &linkBackup{Key: b.Key, Version: b.Version}
	}
	text, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to encode the identity: %w", err)
	}
	sealed, err := e2ee.SealLink(r.key, text)
	if err != nil {
		return fmt.Errorf("failed to encrypt the identity: %w", err)
	}
	_, err = r.d.Client.E2eeLinksIdPutWithResponse(ctx, r.id, api.E2eePutLinkInput{Payload: sealed})
	if errors.Is(err, api.ErrNotFound) {
		return ErrLinkOver
	}
	return err //nolint:wrapcheck // As above.
}

// payload waits for the answer, and opens it.
func (l *Link) payload(ctx context.Context, every time.Duration) (*linkPayload, error) {
	over := func(err error) error {
		if errors.Is(err, api.ErrNotFound) {
			return ErrLinkOver
		}
		return err
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		res, err := l.d.Client.E2eeLinksIdGetWithResponse(ctx, l.id)
		if err != nil {
			return nil, over(err)
		}
		if res.JSON200.Answered {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err() //nolint:wrapcheck // The user stopped waiting.
		case <-tick.C:
		}
	}
	res, err := l.d.Client.E2eeLinksIdConsumePostWithResponse(ctx, l.id)
	if err != nil {
		return nil, over(err)
	}
	text, err := e2ee.OpenLink(l.key, res.JSON200.Payload)
	if err != nil {
		return nil, fmt.Errorf("failed to open what the other device sent: %w", err)
	}
	var p linkPayload
	if err = json.Unmarshal(text, &p); err != nil {
		return nil, fmt.Errorf("failed to read what the other device sent: %w", err)
	}
	return &p, nil
}

// joinable is nil when this machine may become a device of an identity.
func (d *Device) joinable(ctx context.Context) error {
	st, err := d.State(ctx)
	switch {
	case err != nil:
		return err
	case st.Standing == NoIdentity:
		return ErrNoIdentity
	case st.Standing == Ready:
		return ErrAlreadyDevice
	}
	return nil
}

// digits writes text in groups of size, easier to compare.
func digits(text string, size int) string {
	var groups []string
	for len(text) > size {
		groups, text = append(groups, text[:size]), text[size:]
	}
	return strings.Join(append(groups, text), " ")
}
