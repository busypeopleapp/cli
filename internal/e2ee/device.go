package e2ee

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
)

var (
	// ErrNoIdentity is a user who set encryption up on no device yet.
	ErrNoIdentity = errors.New("no encryption identity yet")
	// ErrSetUpElsewhere is a user whose identity is on other devices: this
	// machine is linked to it, or restored from the backup.
	ErrSetUpElsewhere = errors.New("encryption is set up on other devices")
	// ErrNotDevice is this machine not being a device of the identity.
	ErrNotDevice = errors.New("this machine is not a device of the encryption identity")
	// ErrAlreadyDevice is this machine being one already.
	ErrAlreadyDevice = errors.New("this machine is a device of the encryption identity already")
	// ErrOtherIdentity is a key received that is not the user's identity as
	// the server shows it.
	ErrOtherIdentity = errors.New("the key received is another identity's")
)

const (
	// packagesTarget is how many one-time key packages the server is given,
	// packagesLow under how many it is given more, as the apps do.
	packagesTarget = 100
	packagesLow    = 30
	// packagesKept is how many this machine keeps at most: the server has
	// 200 of a device at most.
	packagesKept = 300
)

// The records of the store.
const (
	recordDevice  = "device"
	recordPending = "identity:pending"
	recordBackup  = "backup"
	recordChats   = "chats"
	prefixChat    = "chat:"
	prefixFile    = "file:"
)

// Standing is where this machine stands with the user's identity.
type Standing string

// The standings.
const (
	// NoIdentity is encryption set up nowhere.
	NoIdentity Standing = "none"
	// Elsewhere is an identity this machine doesn't have the key of.
	Elsewhere Standing = "elsewhere"
	// Revoked is an identity this machine has the key of, without being
	// one of its devices, or not any more.
	Revoked Standing = "revoked"
	// Ready is this machine being a device.
	Ready Standing = "ready"
)

// Device is this machine as a device of the user, on an instance.
type Device struct {
	Client *api.ClientWithResponses
	// Store keeps the secrets; nil when there is none yet, for reading only.
	Store *Store
	User  uuid.UUID
}

// State is where this machine stands, as the server and its secrets say.
type State struct {
	Standing Standing
	// Identity is the user's identity as the server shows it, nil without.
	Identity *api.E2eeIdentityOutput
	// ID and Name are this device's, once Ready.
	ID   uuid.UUID
	Name string
}

// secrets are what a device keeps, never sent but its identity, sealed to
// another device of the user or to the backup.
type secrets struct {
	Identity identity `json:"identity"`
	// ID is the device's, uuid.Nil until it is registered.
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Key is the seed of the device's MLS key.
	Key      []byte        `json:"key"`
	Packages []keptPackage `json:"packages"`
}

// identity is the user's signing key: its seed, and which version of the
// identity it is.
type identity struct {
	Seed    []byte `json:"seed"`
	Version int64  `json:"version"`
}

// keptPackage is a key package uploaded, with its private part: a welcome
// made for it opens with it.
type keptPackage struct {
	Encoded    []byte `json:"encoded"`
	Init       []byte `json:"init"`
	Encryption []byte `json:"encryption"`
	// LastResort is the one the server hands out again when no other is
	// left: it is never forgotten.
	LastResort bool `json:"last_resort,omitempty"`
}

// State reads where this machine stands.
func (d *Device) State(ctx context.Context) (State, error) {
	_, st, err := d.load(ctx)
	return st, err
}

// SetUp makes the user's identity, and this machine its first device, named
// name. One that has the key of the identity without being a device of it is
// registered again.
func (d *Device) SetUp(ctx context.Context, name string) error {
	return d.Store.Exclusive(ctx, func() error {
		s, st, err := d.load(ctx)
		if err != nil {
			return err
		}
		switch st.Standing {
		case NoIdentity:
			return d.newIdentity(ctx, name)
		case Revoked:
			return d.register(ctx, s.Identity, name)
		case Elsewhere:
			return ErrSetUpElsewhere
		case Ready:
		}
		return ErrAlreadyDevice
	})
}

// Reset makes a new identity, whose only device is this machine: the
// others are revoked, and the people who verified the user are told.
func (d *Device) Reset(ctx context.Context, name string) error {
	return d.Store.Exclusive(ctx, func() error { return d.newIdentity(ctx, name) })
}

// Revoke takes a device out of the identity.
func (d *Device) Revoke(ctx context.Context, id uuid.UUID) error {
	_, err := d.Client.E2eeDevicesIdDeleteWithResponse(ctx, id)
	return err //nolint:wrapcheck // Told by the command, as every API error.
}

// TopUp gives the server new key packages when few are left, and returns
// how many: others use one each time they add this device to a chat.
func (d *Device) TopUp(ctx context.Context) (int, error) {
	added := 0
	err := d.Store.Exclusive(ctx, func() error {
		s, err := d.ready(ctx)
		if err != nil {
			return err
		}
		res, err := d.Client.E2eeDevicesIdKeyPackagesGetWithResponse(ctx, s.ID)
		if err != nil {
			return err //nolint:wrapcheck // As above.
		}
		if left := int(res.JSON200.Count); left < packagesLow {
			added = packagesTarget - left
			return d.upload(ctx, s, added, false)
		}
		return nil
	})
	return added, err
}

// Trusted tells whether a device the server lists is really the user's of
// signingKey: signed with it. Others are ignored: that is what stops the
// server from slipping one in.
func Trusted(signingKey []byte, user uuid.UUID, device *api.E2eeDeviceOutput) bool {
	_, err := e2ee.VerifyCredential(signingKey, user, device.Credential, device.Signature)
	return err == nil
}

// load reads this machine's secrets, nil without, and where it stands.
func (d *Device) load(ctx context.Context) (*secrets, State, error) {
	res, err := d.Client.E2eeIdentityGetWithResponse(ctx)
	if errors.Is(err, api.ErrNotFound) {
		return nil, State{Standing: NoIdentity}, nil
	}
	if err != nil {
		return nil, State{}, err //nolint:wrapcheck // As above.
	}
	st := State{Standing: Elsewhere, Identity: res.JSON200}
	if d.Store == nil {
		return nil, st, nil
	}
	var s secrets
	err = d.Store.Load(recordDevice, &s)
	if err != nil && !errors.Is(err, ErrNoRecord) {
		return nil, State{}, err
	}
	if !s.Identity.is(st.Identity.SigningKey) {
		// A bp stopped right after it made the identity left its key here.
		var pending identity
		err = d.Store.Load(recordPending, &pending)
		if err != nil && !errors.Is(err, ErrNoRecord) {
			return nil, State{}, err
		}
		if !pending.is(st.Identity.SigningKey) {
			return nil, st, nil
		}
		s = secrets{Identity: identity{Seed: pending.Seed, Version: st.Identity.Version}}
	}
	st.Standing = Revoked
	if s.ID != uuid.Nil &&
		slices.ContainsFunc(st.Identity.Devices, func(o api.E2eeDeviceOutput) bool { return o.Id == s.ID }) {
		st.Standing, st.ID, st.Name = Ready, s.ID, s.Name
	}
	return &s, st, nil
}

// ready is load for what only a device does.
func (d *Device) ready(ctx context.Context) (*secrets, error) {
	s, st, err := d.load(ctx)
	switch {
	case err != nil:
		return nil, err
	case st.Standing == NoIdentity:
		return nil, ErrNoIdentity
	case st.Standing != Ready:
		return nil, ErrNotDevice
	}
	return s, nil
}

// newIdentity makes an identity, and this machine its device. Its key is
// kept before the server knows it: lost, every device would be to do again.
func (d *Device) newIdentity(ctx context.Context, name string) error {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return fmt.Errorf("failed to make a key: %w", err)
	}
	made := identity{Seed: private.Seed()}
	if err = d.Store.Save(recordPending, made); err != nil {
		return err
	}
	res, err := d.Client.E2eeIdentityPutWithResponse(ctx, api.E2eePutIdentityInput{SigningKey: public})
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	made.Version = res.JSON200.Version
	return d.register(ctx, made, name)
}

// register makes this machine a device of id: its own key, signed by the
// identity, and its key packages.
func (d *Device) register(ctx context.Context, id identity, name string) error {
	device := e2ee.NewDevice(d.User)
	credential := device.Credential()
	res, err := d.Client.E2eeDevicesPostWithResponse(ctx, api.E2eePostDeviceInput{
		Credential: credential, Name: name, Signature: e2ee.SignCredential(id.key(), credential),
	})
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	s := &secrets{Identity: id, ID: res.JSON201.Id, Name: name, Key: device.Key.Seed()}
	if err = d.Store.Save(recordDevice, s); err != nil {
		return err
	}
	if err = d.Store.Remove(recordPending); err != nil {
		return err
	}
	return d.upload(ctx, s, packagesTarget, true)
}

// upload makes count one-time key packages, and a last resort one if asked,
// and gives them to the server once their private parts are kept.
func (d *Device) upload(ctx context.Context, s *secrets, count int, lastResort bool) error {
	device := e2ee.Device{User: d.User, Key: ed25519.NewKeyFromSeed(s.Key)}
	fresh := make([]keptPackage, 0, count)
	encoded := make([][]byte, 0, count)
	for range count {
		p, err := newPackage(device)
		if err != nil {
			return err
		}
		fresh = append(fresh, p)
		encoded = append(encoded, p.Encoded)
	}
	in := api.E2eePostKeyPackagesInput{KeyPackages: &encoded}
	var last, oneTime []keptPackage
	for _, p := range s.Packages {
		if p.LastResort {
			last = append(last, p)
		} else {
			oneTime = append(oneTime, p)
		}
	}
	if lastResort {
		p, err := newPackage(device)
		if err != nil {
			return err
		}
		p.LastResort = true
		in.LastResort = &p.Encoded
		last = append(last, p)
	}
	oneTime = append(oneTime, fresh...)
	oneTime = oneTime[max(0, len(oneTime)-packagesKept):] // The oldest go first.
	s.Packages = slices.Concat(last, oneTime)
	if err := d.Store.Save(recordDevice, s); err != nil {
		return err
	}
	_, err := d.Client.E2eeDevicesIdKeyPackagesPostWithResponse(ctx, s.ID, in)
	return err //nolint:wrapcheck // As above.
}

func newPackage(device e2ee.Device) (keptPackage, error) {
	p, err := e2ee.NewKeyPackage(device)
	if err != nil {
		return keptPackage{}, fmt.Errorf("failed to make a key package: %w", err)
	}
	return keptPackage{Encoded: p.Encoded, Init: p.Private.InitKey, Encryption: p.Private.EncryptionKey}, nil
}

// identityOf is the identity of a seed received, ErrOtherIdentity unless it
// is the one the server shows: neither may pass another's for the user's.
func identityOf(seed []byte, shown *api.E2eeIdentityOutput) (identity, error) {
	id := identity{Seed: seed, Version: shown.Version}
	if !id.is(shown.SigningKey) {
		return identity{}, ErrOtherIdentity
	}
	return id, nil
}

// key is the signing key.
func (id identity) key() ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(id.Seed)
}

// is tells whether the identity's public key is signingKey.
func (id identity) is(signingKey []byte) bool {
	if len(id.Seed) != ed25519.SeedSize {
		return false
	}
	public, ok := id.key().Public().(ed25519.PublicKey)
	return ok && bytes.Equal(public, signingKey)
}
