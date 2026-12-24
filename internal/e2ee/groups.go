package e2ee

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/paging"
)

// ErrWaiting is a private chat whose group this device isn't in yet: a
// device of one of its members lets it in.
var ErrWaiting = errors.New("this device is not in the group of the chat yet")

const (
	// commitsPage and welcomesPage are the most the server gives at once,
	// usersPage the most users it takes.
	commitsPage  = 200
	welcomesPage = 200
	usersPage    = 100
	// commitTries is how often a change of a group is tried when other
	// devices change it first.
	commitTries = 3
)

// Groups are the groups of the private chats of a workspace, as this
// device holds them: each chat's is an MLS group of the devices of its
// members, which gives the keys its messages are encrypted with.
type Groups struct {
	// Device is this machine, whose Store must be there.
	Device    *Device
	Workspace uuid.UUID

	mu sync.Mutex
	// waited is where the chats waited for were when their welcomes were
	// last looked for: one comes with a change of the group.
	waited map[uuid.UUID][2]int64
}

// Sync brings the group of a chat up to date: joins it when this device
// was let in, follows the changes made by others, starts the group when it
// is this device's to start, then lets in the devices of the members that
// are missing and takes out those that are no longer theirs. digest is the
// server's of these devices (GET /chats/sync): nothing is compared when it
// is the one of the last time; empty when unknown. A chat this device still
// waits for is no error.
func (g *Groups) Sync(ctx context.Context, chat *api.ChatsChatOutput, digest string) error {
	return g.turn(ctx, func(t *turn) error { return t.sync(ctx, chat, digest, true) })
}

// SyncAll is Sync for the private chats among chats that changed since the
// last time, digests being the server's by chat. It starts no group: only
// the device a chat is opened on does. Nothing is asked to the server when
// nothing changed. A chat that fails doesn't keep the others from being
// brought up to date.
func (g *Groups) SyncAll(ctx context.Context, chats []api.ChatsChatOutput, digests map[uuid.UUID]string) error {
	var changed []*api.ChatsChatOutput
	for i := range chats {
		if chats[i].Visibility != api.ChatsChatOutputVisibilityPrivate {
			continue
		}
		kept, err := g.Chat(chats[i].Id)
		if err != nil {
			return err
		}
		if g.changed(&chats[i], kept, digests[chats[i].Id]) {
			changed = append(changed, &chats[i])
		}
	}
	if len(changed) == 0 {
		return nil
	}
	err := g.turn(ctx, func(t *turn) error {
		var errs []error
		for _, chat := range changed {
			if err := t.sync(ctx, chat, digests[chat.Id], false); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	})
	if err != nil {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.waited = nil // Looked for again the next time.
	}
	return err
}

// Seal encrypts content as the message id of a chat, with the latest key
// of its group: ErrWaiting when this device isn't in it.
func (g *Groups) Seal(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	id uuid.UUID,
	content *Content,
) (Sealed, error) {
	var sealed Sealed
	err := g.turn(ctx, func(t *turn) error {
		if err := t.sync(ctx, chat, "", true); err != nil {
			return err
		}
		e, err := t.load(chat.Id)
		if err != nil {
			return err
		}
		if e.group == nil {
			return ErrWaiting
		}
		text, err := json.Marshal(content)
		if err != nil {
			return fmt.Errorf("failed to encode a message: %w", err)
		}
		sealed.Generation, sealed.Epoch = e.Generation, e.Epoch
		sealed.Ciphertext, err = e2ee.SealMessage(
			e.Epochs[epochKey(e.Generation, e.Epoch)].Key,
			e2ee.MessageRef{Chat: chat.Id, Message: id, Epoch: e.group.Epoch()}, t.device(), text)
		if err != nil {
			return fmt.Errorf("failed to encrypt a message: %w", err)
		}
		return nil
	})
	return sealed, err
}

// changed tells whether a chat is to be brought up to date.
func (g *Groups) changed(chat *api.ChatsChatOutput, kept *Chat, digest string) bool {
	if len(kept.State) == 0 || value(chat.MlsGeneration) > kept.Generation {
		at := [2]int64{value(chat.MlsGeneration), value(chat.MlsEpoch)}
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.waited == nil {
			g.waited = map[uuid.UUID][2]int64{}
		}
		before, waited := g.waited[chat.Id]
		g.waited[chat.Id] = at
		return !waited || before != at
	}
	return kept.Behind(chat.MlsGeneration, chat.MlsEpoch) || (digest != "" && digest != kept.Devices)
}

// turn is one bp working on the groups, the store its own meanwhile.
type turn struct {
	*Groups

	s *secrets
	// joined is that the welcomes were read, used that one took a key
	// package, and learned that there are new read keys.
	joined, used, learned bool
	// welcomed are the chats joined.
	welcomed   map[uuid.UUID]bool
	identities map[uuid.UUID]*api.E2eeIdentityOutput
}

// entry is a chat being worked on, group being its State.
type entry struct {
	*Chat

	id    uuid.UUID
	group *e2ee.Group
}

// turn runs do on the groups, then gives the server new key packages when
// one was used, and the backup the new read keys.
func (g *Groups) turn(ctx context.Context, do func(t *turn) error) error {
	t := &turn{
		Groups: g, welcomed: map[uuid.UUID]bool{}, identities: map[uuid.UUID]*api.E2eeIdentityOutput{},
	}
	err := g.Device.Store.Exclusive(ctx, func() error {
		var err error
		if t.s, err = g.Device.ready(ctx); err != nil {
			return err
		}
		return do(t)
	})
	// These wait for the next time when they fail: nothing is lost.
	if t.used {
		_, _ = g.Device.TopUp(ctx)
	}
	if t.learned {
		_, _ = g.Device.BackUp(ctx)
	}
	return err
}

// device is this machine, as groups know it.
func (t *turn) device() e2ee.Device {
	return e2ee.Device{User: t.Device.User, Key: ed25519.NewKeyFromSeed(t.s.Key)}
}

// load reads what is kept of a chat. The group of another device, which
// this machine was before it was revoked or reset, is dropped.
func (t *turn) load(id uuid.UUID) (*entry, error) {
	c, err := t.Chat(id)
	if err != nil {
		return nil, err
	}
	e := &entry{Chat: c, id: id}
	if len(c.State) == 0 {
		return e, nil
	}
	if e.group, err = e2ee.UnmarshalGroup(c.State); err != nil || !t.in(e.group) {
		return e, t.leave(e)
	}
	return e, nil
}

// in tells whether this device is in group.
func (t *turn) in(group *e2ee.Group) bool {
	members, err := group.Members()
	own := t.device().PublicKey()
	return err == nil && slices.ContainsFunc(members, func(m e2ee.Member) bool {
		return m.User == t.Device.User && m.DeviceKey.Equal(own)
	})
}

// save keeps e, and its chat among those of the backup.
func (t *turn) save(e *entry) error {
	e.Workspace = t.Workspace
	if err := t.Device.Store.Save(prefixChat+e.id.String(), e.Chat); err != nil {
		return err
	}
	var known []uuid.UUID
	if err := t.Device.Store.Load(recordChats, &known); err != nil && !errors.Is(err, ErrNoRecord) {
		return err
	}
	if slices.Contains(known, e.id) {
		return nil
	}
	return t.Device.Store.Save(recordChats, append(known, e.id))
}

// leave is this device no longer in the group of e: its read keys stay.
func (t *turn) leave(e *entry) error {
	e.group, e.State, e.Pending, e.Epoch, e.Devices = nil, nil, nil, 0, ""
	return t.save(e)
}

// advance is group being the one of e from now on, and its read key
// learned; the caller saves e.
func (t *turn) advance(e *entry, group *e2ee.Group) error {
	members, err := group.Members()
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	key, err := group.ReadKey()
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	state, err := group.Marshal()
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	epoch := e2ee.BackupEpoch{Key: key, Members: make([]e2ee.BackupMember, len(members))}
	for i, m := range members {
		epoch.Members[i] = e2ee.BackupMember{DeviceKey: e2ee.Bytes(m.DeviceKey), UserID: m.User.String()}
	}
	e.group, e.State, e.Pending, e.Epoch = group, state, nil, epochOf(group)
	e.Epochs[epochKey(e.Generation, e.Epoch)] = epoch
	t.learned = true
	return nil
}

// sync is Groups.Sync, starting the group only with start.
func (t *turn) sync(ctx context.Context, chat *api.ChatsChatOutput, digest string, start bool) error {
	e, err := t.load(chat.Id)
	if err != nil {
		return err
	}
	pending := chat.Membership == nil || value(chat.Membership.Pending)
	if e.group == nil || pending || value(chat.MlsGeneration) > e.Generation {
		if e, err = t.join(ctx, chat.Id); err != nil {
			return err
		}
		pending = pending && !t.welcomed[chat.Id]
	}
	if generation := value(chat.MlsGeneration); generation > e.Generation {
		// Started over: the group kept is over.
		e.Generation = generation
		if err = t.leave(e); err != nil {
			return err
		}
	}
	if e.group == nil && start && t.starts(chat, pending) {
		if err = t.create(e); err != nil {
			return err
		}
	}
	if !pending {
		// Only its active members read the changes of a group.
		if e, err = t.catchUp(ctx, e); err != nil {
			return err
		}
	}
	switch {
	case e.group == nil:
		return nil
	case e.Epoch == 0:
		return t.found(ctx, e)
	case pending:
		return nil
	}
	return t.match(ctx, e, chat, digest)
}

// catchUp follows the changes of the group of e. Taken out of it, this
// device may have been let in again since.
func (t *turn) catchUp(ctx context.Context, e *entry) (*entry, error) {
	if e.group == nil {
		return e, nil
	}
	if err := t.follow(ctx, e); err != nil || e.group != nil || t.joined {
		return e, err
	}
	e, err := t.join(ctx, e.id)
	if err != nil {
		return nil, err
	}
	return e, t.follow(ctx, e)
}

// create makes the group of e, this device alone in it.
func (t *turn) create(e *entry) error {
	group, err := e2ee.CreateGroup(e.id, t.device())
	if err != nil {
		return fmt.Errorf("failed to make a group: %w", err)
	}
	return errors.Join(t.advance(e, group), t.save(e))
}

// starts tells whether the group of a chat without any is this device's to
// start: its creator's, or, once it started over, whoever's comes first.
func (t *turn) starts(chat *api.ChatsChatOutput, pending bool) bool {
	if chat.Membership == nil || value(chat.MlsEpoch) != 0 {
		return false
	}
	return value(chat.MlsGeneration) > 0 || (!pending && value(chat.CreatedBy) == t.Device.User)
}

// found makes the group of e, that this device started, the chat's: its
// first commit does. Refused, another came first, and lets this device in.
func (t *turn) found(ctx context.Context, e *entry) error {
	_, err := t.maintain(ctx, e, true)
	refusal, refused := errors.AsType[*api.APIError](err)
	if e.group != nil &&
		(e.Epoch > 0 || (err != nil && (!refused || refusal.Status >= http.StatusInternalServerError))) {
		return err // Started, or not known: tried again next time.
	}
	delete(e.Epochs, epochKey(e.Generation, 0)) // Never the chat's.
	return errors.Join(err, t.leave(e))
}

// match makes the group of e that of the devices of the chat, unless digest
// says it is.
func (t *turn) match(ctx context.Context, e *entry, chat *api.ChatsChatOutput, digest string) error {
	if digest == e.Devices && digest != "" {
		return nil
	}
	if digest != "" {
		matches, err := t.maintain(ctx, e, false)
		if err != nil || !matches {
			return err
		}
		e.Devices = digest
		return t.save(e)
	}
	// Unknown: only when the people are not those of the chat.
	members, err := e.group.Members()
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	users := map[uuid.UUID]bool{}
	for _, m := range members {
		users[m.User] = true
	}
	if int64(len(users)) != chat.MembersCount {
		// Those who lack are let in the next time when this fails.
		_, _ = t.maintain(ctx, e, false)
	}
	return nil
}

// join joins the groups this device was let in, once a turn, and returns
// what is kept of chat then.
func (t *turn) join(ctx context.Context, chat uuid.UUID) (*entry, error) {
	if !t.joined {
		if err := t.welcomes(ctx); err != nil {
			return nil, err
		}
		t.joined = true
	}
	return t.load(chat)
}

// welcomes joins the groups this device was let in.
func (t *turn) welcomes(ctx context.Context) error {
	res, err := t.Device.Client.ChatsMlsWelcomesGetWithResponse(ctx, &api.ChatsMlsWelcomesGetParams{
		Device: t.s.ID, Limit: new(int32(welcomesPage)), XBusypeopleWorkspace: t.Workspace,
	})
	if err != nil {
		return err //nolint:wrapcheck // Told by the command, as every API error.
	}
	for i := range res.JSON200.List {
		w := &res.JSON200.List[i]
		if err = t.welcome(w); err != nil {
			return err
		}
		_, err = t.Device.Client.ChatsMlsWelcomesWelcomeIdDeleteWithResponse(ctx, w.Id,
			&api.ChatsMlsWelcomesWelcomeIdDeleteParams{Device: t.s.ID, XBusypeopleWorkspace: t.Workspace})
		if err != nil && !errors.Is(err, api.ErrNotFound) {
			return err //nolint:wrapcheck // As above.
		}
	}
	return nil
}

// welcome joins the group of w. One that can't be, made for a key package
// used already or for a group that is over, never will: it is no error.
func (t *turn) welcome(w *api.ChatsWelcomeOutput) error {
	e, err := t.load(w.Chat)
	if err != nil {
		return err
	}
	if w.Generation < e.Generation {
		return nil
	}
	packages := make([]e2ee.KeyPackage, len(t.s.Packages))
	for i, p := range t.s.Packages {
		packages[i] = e2ee.KeyPackage{Encoded: p.Encoded, Private: e2ee.PrivateKeyPackage{
			InitKey: p.Init, EncryptionKey: p.Encryption, SignatureKey: t.s.Key,
		}}
	}
	group, used, err := e2ee.JoinGroup(w.Welcome, packages)
	// The server could give the welcome of a chat as another's.
	if err != nil || group.Chat() != w.Chat || !t.in(group) {
		return nil //nolint:nilerr // As above.
	}
	e.Generation, e.Devices = w.Generation, ""
	if err = errors.Join(t.advance(e, group), t.save(e)); err != nil {
		return err
	}
	t.used, t.welcomed[w.Chat] = true, true
	if t.s.Packages[used].LastResort {
		return nil
	}
	t.s.Packages = slices.Delete(t.s.Packages, used, used+1)
	return t.Device.Store.Save(recordDevice, t.s)
}

// follow applies the commits made since the epoch of e. One that doesn't
// apply took this device out, or is out of step: it waits to be let in
// again.
func (t *turn) follow(ctx context.Context, e *entry) error {
	for e.group != nil {
		from := e.Epoch
		res, err := t.Device.Client.ChatsIdMlsCommitsGetWithResponse(ctx, e.id, &api.ChatsIdMlsCommitsGetParams{
			From: &from, Limit: new(int32(commitsPage)), XBusypeopleWorkspace: t.Workspace,
		})
		if err != nil {
			return err //nolint:wrapcheck // As above.
		}
		for i := range res.JSON200.List {
			c := &res.JSON200.List[i]
			if c.Generation == e.Generation && c.Epoch != e.Epoch {
				continue
			}
			if c.Generation != e.Generation || t.apply(e, c.Commit) != nil {
				return t.leave(e)
			}
		}
		if e.Epoch == from {
			return nil
		}
		if err = t.save(e); err != nil || len(res.JSON200.List) < commitsPage {
			return err
		}
	}
	return nil
}

// apply applies a commit to the group of e.
func (t *turn) apply(e *entry, commit []byte) error {
	group := e.group
	if p := e.Pending; p != nil && bytes.Equal(p.Commit, commit) {
		// This device's own: it got in, though its answer never came.
		var err error
		if group, err = e2ee.UnmarshalGroup(p.State); err != nil {
			return fmt.Errorf("unreadable group: %w", err)
		}
	} else {
		if err := group.Apply(commit); err != nil {
			return fmt.Errorf("failed to follow a group: %w", err)
		}
		// Another device's: it may have taken out a device it did not know
		// yet, so the group is compared with the chat again.
		e.Devices = ""
	}
	if !t.in(group) {
		return ErrWaiting
	}
	return t.advance(e, group)
}

// maintain makes the group of e the devices of the members of its chat,
// trusted ones only, in one commit; even without any change with force. It
// tells whether it is so at the end.
func (t *turn) maintain(ctx context.Context, e *entry, force bool) (bool, error) {
	for range commitTries {
		if e.group == nil {
			return false, nil
		}
		wanted, err := t.wanted(ctx, e.id)
		if err != nil {
			return false, err
		}
		members, err := e.group.Members()
		if err != nil {
			return false, fmt.Errorf("unreadable group: %w", err)
		}
		if !slices.ContainsFunc(wanted, func(w wantedDevice) bool { return w.id == t.s.ID }) {
			return false, nil // Not a member any more: others take it out.
		}
		missing, extra := plan(members, wanted)
		added, packages, err := t.claim(ctx, missing)
		if err != nil {
			return false, err
		}
		if len(added) == 0 && len(extra) == 0 && !force {
			return true, nil
		}
		err = t.commit(ctx, e, added, packages, extra)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, api.ErrConflict) {
			return false, err
		}
		if err = t.conflict(ctx, e); err != nil {
			return false, err
		}
	}
	return false, nil
}

// commit lets the devices added in the group of e, and takes the leaves
// extra out.
func (t *turn) commit(ctx context.Context, e *entry, added []uuid.UUID, packages [][]byte, extra []int) error {
	next, err := e2ee.UnmarshalGroup(e.State)
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	made, err := next.Commit(t.device(), packages, extra)
	if err != nil {
		return fmt.Errorf("failed to change a group: %w", err)
	}
	state, err := next.Marshal()
	if err != nil {
		return fmt.Errorf("unreadable group: %w", err)
	}
	e.Pending = &pendingCommit{Commit: made.Commit, State: state}
	if err = t.save(e); err != nil {
		return err
	}
	welcomes := make([]api.ChatsWelcomeInput, len(added))
	for i, id := range added {
		welcomes[i] = api.ChatsWelcomeInput{Device: id, Welcome: made.Welcome}
	}
	_, err = t.Device.Client.ChatsIdMlsCommitsPostWithResponse(ctx, e.id,
		&api.ChatsIdMlsCommitsPostParams{XBusypeopleWorkspace: t.Workspace}, api.ChatsPostCommitInput{
			Commit: made.Commit, Device: t.s.ID, Epoch: e.Epoch, Generation: &e.Generation, Welcomes: &welcomes,
		})
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	return errors.Join(t.advance(e, next), t.save(e))
}

// conflict catches up with who changed the group of e first, or started it
// over.
func (t *turn) conflict(ctx context.Context, e *entry) error {
	res, err := t.Device.Client.ChatsIdGetWithResponse(ctx, e.id,
		&api.ChatsIdGetParams{XBusypeopleWorkspace: t.Workspace})
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	chat := res.JSON200
	if generation := value(chat.MlsGeneration); generation > e.Generation {
		e.Generation = generation
		return t.leave(e)
	}
	if chat.Membership == nil || value(chat.Membership.Pending) {
		if e.Epoch == 0 && value(chat.MlsEpoch) > 0 {
			return t.leave(e) // Another device started it.
		}
		return nil
	}
	return t.follow(ctx, e)
}

// wantedDevice is a device that belongs in a group.
type wantedDevice struct {
	id, user uuid.UUID
	key      ed25519.PublicKey
}

// is tells whether m is the device.
func (w wantedDevice) is(m e2ee.Member) bool {
	return w.user == m.User && w.key.Equal(m.DeviceKey)
}

// plan is what a group lacks of the devices wanted, and its leaves that
// are of no device wanted.
func plan(members []e2ee.Member, wanted []wantedDevice) ([]wantedDevice, []int) {
	missing := slices.DeleteFunc(slices.Clone(wanted), func(w wantedDevice) bool {
		return slices.ContainsFunc(members, w.is)
	})
	var extra []int
	for _, m := range members {
		if !slices.ContainsFunc(wanted, func(w wantedDevice) bool { return w.is(m) }) {
			extra = append(extra, m.Leaf)
		}
	}
	return missing, extra
}

// wanted are the devices that belong in the group of a chat: those of its
// members, pending ones too, that their identity signed.
func (t *turn) wanted(ctx context.Context, chat uuid.UUID) ([]wantedDevice, error) {
	var users []uuid.UUID
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.ChatsMemberOutput], error) {
			res, err := t.Device.Client.ChatsIdMembersGetWithResponse(ctx, chat,
				&api.ChatsIdMembersGetParams{Range: &rng, XBusypeopleWorkspace: t.Workspace})
			if err != nil {
				return paging.Page[api.ChatsMemberOutput]{}, err //nolint:wrapcheck // As above.
			}
			return paging.Page[api.ChatsMemberOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		}, func(m api.ChatsMemberOutput) error {
			users = append(users, m.User)
			return nil
		})
	if err != nil {
		return nil, err //nolint:wrapcheck // As above.
	}
	if err = t.identify(ctx, users); err != nil {
		return nil, err
	}
	var wanted []wantedDevice
	for _, user := range users {
		identity := t.identities[user]
		if identity == nil {
			continue // Let in once they set encryption up.
		}
		for i := range identity.Devices {
			d := &identity.Devices[i]
			key, errDevice := e2ee.VerifyCredential(identity.SigningKey, user, d.Credential, d.Signature)
			if errDevice == nil {
				wanted = append(wanted, wantedDevice{id: d.Id, user: user, key: key})
			}
		}
	}
	return wanted, nil
}

// identify reads the identities of users not read this turn, nil for those
// who have none. One that can't be read is an error: taken for none, it
// would take their devices out.
func (t *turn) identify(ctx context.Context, users []uuid.UUID) error {
	unknown := slices.DeleteFunc(slices.Clone(users), func(user uuid.UUID) bool {
		_, known := t.identities[user]
		return known
	})
	for page := range slices.Chunk(unknown, usersPage) {
		res, err := t.Device.Client.E2eeUsersIdentitiesGetWithResponse(ctx,
			&api.E2eeUsersIdentitiesGetParams{UserId: &page})
		if err != nil {
			return err //nolint:wrapcheck // As above.
		}
		for _, user := range page {
			t.identities[user] = nil
		}
		for i := range res.JSON200.List {
			t.identities[res.JSON200.List[i].User] = &res.JSON200.List[i]
		}
	}
	return nil
}

// claim takes a key package of each device, and returns the devices that
// had one. Each must be of that very device: the server could give another.
func (t *turn) claim(ctx context.Context, devices []wantedDevice) ([]uuid.UUID, [][]byte, error) {
	var users []uuid.UUID
	for _, d := range devices {
		if !slices.Contains(users, d.user) {
			users = append(users, d.user)
		}
	}
	offers := map[uuid.UUID][]byte{}
	for page := range slices.Chunk(users, usersPage) {
		res, err := t.Device.Client.E2eeKeyPackagesClaimPostWithResponse(ctx, api.E2eePostClaimInput{Users: page})
		if err != nil {
			return nil, nil, err //nolint:wrapcheck // As above.
		}
		for _, o := range res.JSON200.List {
			offers[o.Device] = o.KeyPackage
		}
	}
	var added []uuid.UUID
	var packages [][]byte
	for _, d := range devices {
		user, key, err := e2ee.ReadKeyPackage(offers[d.id])
		if err == nil && user == d.user && key.Equal(d.key) {
			added, packages = append(added, d.id), append(packages, offers[d.id])
		}
	}
	return added, packages, nil
}
