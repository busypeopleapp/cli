// Package private reads and writes the private chats of a workspace: direct
// chats, groups and private channels, end-to-end encrypted. The messages
// read from the API are opened in place, so that the rest of bp shows them
// as any other.
package private

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/session"
)

// Why a message doesn't open, as the payload of the message says (failure).
const (
	// NoDevice is this machine not being a device of the user, or its keys
	// being locked.
	NoDevice = "no-device"
	// MissingKey is a message sent before this device was let in the chat.
	MissingKey = "missing-key"
	// Invalid is a message altered, or not signed by a device of its author.
	Invalid = "invalid"
)

// What the server is told of the files of private chats, as the apps do:
// their name and type are in their message.
const (
	SealedName = "encrypted"
	SealedType = "application/octet-stream"
)

// The keys of the payload of the messages opened.
const (
	payloadFailure  = "failure"
	payloadReaction = "reaction"
	payloadVoice    = "voice"
)

// Chats are the private chats of a workspace, as this machine reads them.
// Its keys are only opened when something encrypted is met. It is safe for
// concurrent use.
type Chats struct {
	st *app.State
	ws *session.Workspace
	c  *api.ClientWithResponses
	id uuid.UUID

	mu     sync.Mutex
	loaded bool
	groups *e2ee.Groups
	// standing is why this machine can't take part, nil when it can.
	standing error
	// problem is the last error met while reading.
	problem error
	// contents are those of the messages opened, by id.
	contents map[uuid.UUID]*e2ee.Content
	// files are the files revealed, by id.
	files map[uuid.UUID]*e2ee.File
}

// New returns the private chats of the workspace id, whose session is ws
// and client c.
func New(st *app.State, ws *session.Workspace, c *api.ClientWithResponses, id uuid.UUID) *Chats {
	return &Chats{
		st: st, ws: ws, c: c, id: id,
		contents: map[uuid.UUID]*e2ee.Content{}, files: map[uuid.UUID]*e2ee.File{},
	}
}

// Is tells whether the messages of chat are end-to-end encrypted.
func Is(chat *api.ChatsChatOutput) bool {
	return chat.Visibility == api.ChatsChatOutputVisibilityPrivate
}

// Ready opens the keys of this machine, asking for their passphrase if
// needed, and tells why it can't take part in private chats: it is no
// device of the user, or its keys don't open.
func (c *Chats) Ready(ctx context.Context) error {
	_, err := c.open(ctx)
	return err
}

// Problem is what kept messages from being read, nil when nothing did.
func (c *Chats) Problem() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.problem
}

// Open opens the messages of a chat read from the API, in place: their
// text, files and voice are then where those of the other chats are. Those
// that don't open keep their ciphertext, and Failure tells why. The ones
// that only carry a reaction are for Fold.
func (c *Chats) Open(ctx context.Context, chat uuid.UUID, list []api.ChatsMessageOutput) {
	if !slices.ContainsFunc(list, func(m api.ChatsMessageOutput) bool { return sealed(&m) }) {
		return
	}
	groups, err := c.open(ctx)
	kept := &e2ee.Chat{}
	if groups != nil {
		var errKept error
		kept, errKept = c.keys(ctx, groups, chat, list, err == nil)
		err = errors.Join(err, errKept)
	}
	c.note(ctx, err)
	var files []e2ee.File
	for i := range list {
		m := &list[i]
		if !sealed(m) {
			continue
		}
		if groups == nil {
			m.Payload = &map[string]any{payloadFailure: NoDevice}
			continue
		}
		content, errOpen := kept.Open(chat, m)
		if errOpen != nil {
			failure := Invalid
			if errors.Is(errOpen, e2ee.ErrNoReadKey) {
				failure = MissingKey
			}
			m.Payload = &map[string]any{payloadFailure: failure}
			continue
		}
		c.fill(m, content)
		files = append(files, content.Files...)
	}
	if groups != nil {
		c.note(ctx, groups.KeepFiles(files))
	}
}

// Content is what the message id said when it was opened, nil unless it
// was.
func (c *Chats) Content(id uuid.UUID) *e2ee.Content {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.contents[id]
}

// Reveal writes in f, a file as the server knows it, what its message says
// of it: its name, type and size. The files that are not of a private chat
// stay as they are, and so do those whose message was never read on this
// machine: only it has their key.
func (c *Chats) Reveal(ctx context.Context, f *api.FilesFileOutput) error {
	if f.Name != SealedName || f.MimeType != SealedType {
		return nil
	}
	groups, _ := c.open(ctx)
	if groups == nil {
		return nil
	}
	known, err := groups.File(f.Id)
	if err != nil || known == nil {
		return c.explain(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files[f.Id] = known
	f.Name, f.MimeType, f.Size = known.Name, known.MimeType, known.Size
	f.Width, f.Height = known.Width, known.Height
	f.ContentHash = nil // That of the encrypted bytes.
	return nil
}

// Unseal decrypts data, the bytes of the file id, when Reveal knew it; they
// are returned as they are otherwise.
func (c *Chats) Unseal(id uuid.UUID, data []byte) ([]byte, error) {
	f := c.Revealed(id)
	if f == nil {
		return data, nil
	}
	plain, err := f.Open(data)
	return plain, c.explain(err)
}

// Revealed is the file id when Reveal knew it, nil otherwise.
func (c *Chats) Revealed(id uuid.UUID) *e2ee.File {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.files[id]
}

// Seal encrypts content as the message id of chat.
func (c *Chats) Seal(
	ctx context.Context,
	chat *api.ChatsChatOutput,
	id uuid.UUID,
	content *e2ee.Content,
) (e2ee.Sealed, error) {
	groups, err := c.open(ctx)
	if err != nil {
		return e2ee.Sealed{}, err
	}
	sealed, err := groups.Seal(ctx, chat, id, content)
	return sealed, c.explain(err)
}

// Follow brings the encryption of chat up to date: this machine joins it
// when it was let in, starts it when it is its to start, and lets in the
// devices of its members. A chat that is not private needs nothing.
func (c *Chats) Follow(ctx context.Context, chat *api.ChatsChatOutput) error {
	if !Is(chat) {
		return nil
	}
	groups, err := c.open(ctx)
	if err != nil {
		return err
	}
	res, err := c.c.ChatsSyncGetWithResponse(ctx, &api.ChatsSyncGetParams{XBusypeopleWorkspace: c.id})
	if err != nil {
		return c.explain(err)
	}
	return c.explain(groups.Sync(ctx, chat, digests(res.JSON200.List)[chat.Id]))
}

// FollowAll is Follow for the chats that changed among chats, entries being
// what GET /chats/sync says of them. It starts none.
func (c *Chats) FollowAll(
	ctx context.Context,
	chats []api.ChatsChatOutput,
	entries []api.ChatsSyncEntryOutput,
) error {
	if !slices.ContainsFunc(chats, func(chat api.ChatsChatOutput) bool { return Is(&chat) }) {
		return nil
	}
	groups, err := c.open(ctx)
	if err != nil {
		return err
	}
	return c.explain(groups.SyncAll(ctx, chats, digests(entries)))
}

// Failure tells why a message didn't open: NoDevice, MissingKey or Invalid,
// empty for the others.
func Failure(m *api.ChatsMessageOutput) string {
	if m.Ciphertext == nil || m.Payload == nil {
		return ""
	}
	failure, _ := (*m.Payload)[payloadFailure].(string)
	return failure
}

// ReactionOf is the reaction m carries, nil for a message to show.
func ReactionOf(m *api.ChatsMessageOutput) *e2ee.Reaction {
	if m.Payload == nil {
		return nil
	}
	r, _ := (*m.Payload)[payloadReaction].(*e2ee.Reaction)
	return r
}

// Fold puts the reactions that messages of a private chat carry on the
// messages they are about, and leaves these carriers out. list, in order,
// is left as it is.
func Fold(list []api.ChatsMessageOutput) []api.ChatsMessageOutput {
	shown := make([]api.ChatsMessageOutput, 0, len(list))
	at := map[uuid.UUID]int{}
	for i := range list {
		if ReactionOf(&list[i]) == nil {
			at[list[i].Id] = len(shown)
			shown = append(shown, list[i])
		}
	}
	for i := range list {
		r := ReactionOf(&list[i])
		if r == nil || list[i].Author == nil {
			continue
		}
		if to, there := at[r.Message]; there && shown[to].DeletedAt == nil {
			shown[to].Reactions = reacted(shown[to].Reactions, r, *list[i].Author)
		}
	}
	return shown
}

// reacted is reactions once user made r.
func reacted(reactions *[]api.ChatsReactionOutput, r *e2ee.Reaction, user uuid.UUID) *[]api.ChatsReactionOutput {
	var list []api.ChatsReactionOutput
	if reactions != nil {
		list = slices.Clone(*reactions)
	}
	i := slices.IndexFunc(list, func(o api.ChatsReactionOutput) bool { return o.Emoji == r.Emoji })
	if i < 0 {
		i = len(list)
		list = append(list, api.ChatsReactionOutput{Emoji: r.Emoji})
	}
	users := slices.DeleteFunc(slices.Clone(list[i].Users), func(id uuid.UUID) bool { return id == user })
	if r.On {
		users = append(users, user)
	}
	list[i].Users = users
	if len(users) == 0 {
		list = slices.Delete(list, i, i+1)
	}
	if len(list) == 0 {
		return nil
	}
	return &list
}

// open opens the keys of this machine, once. The groups are there without
// this machine being a device any more too, for the messages it has the
// keys of; the error says why it can't take part.
func (c *Chats) open(ctx context.Context) (*e2ee.Groups, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded {
		return c.groups, c.standing
	}
	groups, err := c.load(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err() //nolint:wrapcheck // Stopped by the user.
	}
	c.loaded, c.groups, c.standing = true, groups, err
	return groups, err
}

func (c *Chats) load(ctx context.Context) (*e2ee.Groups, error) {
	if c.ws.UserID == "" { // BP_TOKEN alone doesn't say whose it is.
		res, err := c.c.SessionsGetWithResponse(ctx)
		if err != nil {
			return nil, c.explain(err)
		}
		if res.JSON200 != nil && res.JSON200.User != nil {
			c.ws.UserID, c.ws.Email = res.JSON200.User.Id.String(), string(res.JSON200.User.Email)
		}
	}
	user, err := uuid.Parse(c.ws.UserID)
	if err != nil {
		return nil, c.st.SignInAgain(c.ws)
	}
	at, err := c.st.E2EELocation(c.ws, user)
	if err != nil {
		return nil, err //nolint:wrapcheck // Told as it is.
	}
	protection, err := at.Protection()
	if err != nil {
		return nil, err //nolint:wrapcheck // As above.
	}
	d := &e2ee.Device{Client: c.c, User: user}
	var groups *e2ee.Groups
	if protection != e2ee.NoStore {
		if d.Store, err = c.st.E2EEStore(ctx, at); err != nil {
			return nil, err //nolint:wrapcheck // As above.
		}
		groups = &e2ee.Groups{Device: d, Workspace: c.id}
	}
	if c.st.Completing {
		return groups, nil // What is kept is enough.
	}
	state, err := d.State(ctx)
	switch {
	case err != nil:
		return groups, c.explain(err)
	case state.Standing == e2ee.NoIdentity:
		return groups, c.explain(e2ee.ErrNoIdentity)
	case state.Standing != e2ee.Ready:
		return groups, c.explain(e2ee.ErrNotDevice)
	}
	return groups, nil
}

// keys are the read keys of a chat, those its messages list need looked for
// when this machine can.
func (c *Chats) keys(
	ctx context.Context,
	groups *e2ee.Groups,
	chat uuid.UUID,
	list []api.ChatsMessageOutput,
	can bool,
) (*e2ee.Chat, error) {
	kept, err := groups.Chat(chat)
	if err != nil {
		return &e2ee.Chat{}, err //nolint:wrapcheck // Told as it is.
	}
	if !can || c.st.Completing || !slices.ContainsFunc(list, func(m api.ChatsMessageOutput) bool {
		return sealed(&m) && kept.Behind(m.Generation, m.Epoch)
	}) {
		return kept, nil
	}
	res, err := c.c.ChatsIdGetWithResponse(ctx, chat, &api.ChatsIdGetParams{XBusypeopleWorkspace: c.id})
	if err != nil {
		return kept, c.explain(err)
	}
	errSync := groups.SyncAll(ctx, []api.ChatsChatOutput{*res.JSON200}, nil)
	if fresh, errFresh := groups.Chat(chat); errFresh == nil {
		kept = fresh
	}
	return kept, c.explain(errSync)
}

// fill writes content in m, where the messages of other chats have theirs.
func (c *Chats) fill(m *api.ChatsMessageOutput, content *e2ee.Content) {
	c.mu.Lock()
	c.contents[m.Id] = content
	c.mu.Unlock()
	m.Ciphertext = nil
	if content.Reaction != nil {
		m.Payload = &map[string]any{payloadReaction: content.Reaction}
		return
	}
	m.Kind, m.Body, m.Payload = api.ChatsMessageOutputKindText, &content.Body, nil
	files := make([]api.ChatsAttachmentOutput, 0, len(content.Files))
	for _, f := range content.Files {
		files = append(files, api.ChatsAttachmentOutput{
			Id: f.ID, Name: f.Name, MimeType: f.MimeType, Size: f.Size, Width: f.Width, Height: f.Height,
		})
	}
	if m.Files = nil; len(files) > 0 {
		m.Files = &files
	}
	var voice map[string]any
	if json.Unmarshal(content.Voice, &voice) == nil && len(voice) > 0 {
		m.Payload = &map[string]any{payloadVoice: voice}
	}
}

// note keeps err for Problem, unless the user stopped bp.
func (c *Chats) note(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.problem = err
	}
}

func (c *Chats) explain(err error) error {
	if err == nil {
		return nil
	}
	return Explain(c.st, c.ws, err)
}

// sealed tells whether m is still encrypted.
func sealed(m *api.ChatsMessageOutput) bool {
	return m.Ciphertext != nil && m.DeletedAt == nil
}

// digests are the digests of the devices of chats, by chat.
func digests(entries []api.ChatsSyncEntryOutput) map[uuid.UUID]string {
	list := make(map[uuid.UUID]string, len(entries))
	for _, e := range entries {
		if e.Devices != nil {
			list[e.Chat] = *e.Devices
		}
	}
	return list
}
