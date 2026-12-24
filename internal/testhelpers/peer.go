package testhelpers

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
)

// Peer is another member of PrivateChats, with one device: it holds its
// groups with the server's own module, not with bp's code, as the other
// apps do with theirs.
type Peer struct {
	User   uuid.UUID
	Device uuid.UUID

	chats    *PrivateChats
	keys     e2ee.Device
	packages []e2ee.KeyPackage
	groups   map[uuid.UUID]*peerGroup
}

// peerGroup is a group a Peer is in, with the read keys it learned.
type peerGroup struct {
	group      *e2ee.Group
	generation int64
	keys       map[string][]byte
}

// peerPackages is how many key packages a Peer has, all one-time.
const peerPackages = 5

// Peer adds a member user with one device, trusted, and its key packages.
func (p *PrivateChats) Peer(user uuid.UUID) *Peer {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	must(err)
	peer := &Peer{
		User: user, Device: uuid.New(), chats: p, keys: e2ee.NewDevice(user), groups: map[uuid.UUID]*peerGroup{},
	}
	credential := peer.keys.Credential()
	p.E2EE.Peers[user] = &api.E2eeIdentityOutput{
		SigningKey: public, Version: 1, ChangedAt: p.E2EE.now(), User: user,
		Devices: []api.E2eeDeviceOutput{{
			Id: peer.Device, Name: "phone", Credential: credential, IdentityVersion: 1, User: user,
			Signature: e2ee.SignCredential(private, credential), CreatedAt: p.E2EE.now(),
		}},
	}
	for range peerPackages {
		made, errPackage := e2ee.NewKeyPackage(peer.keys)
		must(errPackage)
		peer.packages = append(peer.packages, made)
		p.E2EE.Packages[peer.Device] = append(p.E2EE.Packages[peer.Device], made.Encoded)
	}
	return peer
}

// Start starts the group of c, with every device of its members.
func (u *Peer) Start(c *PrivateChat) {
	group, err := e2ee.CreateGroup(c.ID, u.keys)
	must(err)
	u.groups[c.ID] = &peerGroup{group: group, generation: c.Generation, keys: map[string][]byte{}}
	u.Match(c)
}

// Follow joins the group of c if it was let in, and applies its changes.
func (u *Peer) Follow(c *PrivateChat) {
	for _, w := range u.chats.Welcomes {
		if w.Device != u.Device || w.Chat != c.ID {
			continue
		}
		group, _, err := e2ee.JoinGroup(w.Welcome, u.packages)
		must(err)
		g := u.groups[c.ID]
		if g == nil {
			g = &peerGroup{keys: map[string][]byte{}}
			u.groups[c.ID] = g
		}
		g.group, g.generation = group, w.Generation
		u.learn(c)
	}
	u.chats.Welcomes = slices.DeleteFunc(u.chats.Welcomes, func(w api.ChatsWelcomeOutput) bool {
		return w.Device == u.Device && w.Chat == c.ID
	})
	g := u.groups[c.ID]
	for i := range c.Commits {
		if g != nil && c.Commits[i].Epoch == int64(g.group.Epoch()) {
			must(g.group.Apply(c.Commits[i].Commit))
			u.learn(c)
		}
	}
}

// Match makes the group of c the devices of its members, in one commit,
// which there always is.
func (u *Peer) Match(c *PrivateChat) {
	g := u.groups[c.ID]
	members, err := g.group.Members()
	must(err)
	missing, extra := u.differ(c, members)
	var welcomes []api.ChatsWelcomeInput
	var packages [][]byte
	for _, user := range c.Members {
		if len(missing[user]) == 0 {
			continue
		}
		for _, o := range u.chats.claim([]uuid.UUID{user}) {
			if slices.Contains(missing[user], o.Device) {
				welcomes, packages = append(
					welcomes,
					api.ChatsWelcomeInput{Device: o.Device},
				), append(
					packages,
					o.KeyPackage,
				)
			}
		}
	}
	epoch := int64(g.group.Epoch())
	made, err := g.group.Commit(u.keys, packages, extra)
	must(err)
	for i := range welcomes {
		welcomes[i].Welcome = made.Welcome
	}
	if !u.chats.commit(c, u.User, &api.ChatsPostCommitInput{
		Commit: made.Commit, Device: u.Device, Epoch: epoch, Generation: &g.generation, Welcomes: &welcomes,
	}) {
		panic("testhelpers: the peer is behind: Follow first")
	}
	u.learn(c)
}

// Say posts content, the JSON of a message, in c, a reply in the thread of
// root when given, and returns its id.
func (u *Peer) Say(c *PrivateChat, content string, root ...uuid.UUID) uuid.UUID {
	id, g := uuid.Must(uuid.NewV7()), u.groups[c.ID]
	key, err := g.group.ReadKey()
	must(err)
	sealed, err := e2ee.SealMessage(key,
		e2ee.MessageRef{Chat: c.ID, Message: id, Epoch: g.group.Epoch()}, u.keys, []byte(content))
	must(err)
	var thread *uuid.UUID
	if len(root) > 0 {
		thread = &root[0]
	}
	c.Post(id, u.User, sealed, int64(g.group.Epoch()), thread)
	return id
}

// Read opens the message m of c, and returns its content: nil when the
// peer has no key for it, or it doesn't open.
func (u *Peer) Read(c *PrivateChat, m *api.ChatsMessageOutput) map[string]any {
	key := u.groups[c.ID].keys[peerEpoch(*m.Generation, *m.Epoch)]
	if key == nil {
		return nil
	}
	opened, err := e2ee.OpenMessage(key,
		e2ee.MessageRef{Chat: c.ID, Message: m.Id, Epoch: uint64(*m.Epoch)}, *m.Ciphertext)
	if err != nil {
		return nil
	}
	var content map[string]any
	must(json.Unmarshal(opened.Content, &content))
	return content
}

// Devices is how many devices the group of c has, as the peer knows it.
func (u *Peer) Devices(c *PrivateChat) int {
	members, err := u.groups[c.ID].group.Members()
	must(err)
	return len(members)
}

// differ is what the group lacks of the devices of the members of c, by
// user, and its leaves that are of none.
func (u *Peer) differ(c *PrivateChat, members []e2ee.Member) (map[uuid.UUID][]uuid.UUID, []int) {
	missing, kept := map[uuid.UUID][]uuid.UUID{}, map[int]bool{}
	for _, user := range c.Members {
		identity := u.chats.identity(user)
		if identity == nil {
			continue
		}
		for i := range identity.Devices {
			_, key, err := e2ee.ParseCredential(identity.Devices[i].Credential)
			must(err)
			at := slices.IndexFunc(
				members,
				func(m e2ee.Member) bool { return m.User == user && m.DeviceKey.Equal(key) },
			)
			if at < 0 {
				missing[user] = append(missing[user], identity.Devices[i].Id)
			} else {
				kept[members[at].Leaf] = true
			}
		}
	}
	var extra []int
	for _, m := range members {
		if !kept[m.Leaf] {
			extra = append(extra, m.Leaf)
		}
	}
	return missing, extra
}

func (u *Peer) learn(c *PrivateChat) {
	g := u.groups[c.ID]
	key, err := g.group.ReadKey()
	must(err)
	g.keys[peerEpoch(g.generation, int64(g.group.Epoch()))] = key
}

func peerEpoch(generation, epoch int64) string { return fmt.Sprintf("%d:%d", generation, epoch) }

// must stops a test whose peer can't do its part: a mistake of the test.
func must(err error) {
	if err != nil {
		panic(err)
	}
}
