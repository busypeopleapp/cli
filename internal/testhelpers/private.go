package testhelpers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
)

// PrivateChats is the private chats of a fake instance, for its only user:
// it orders the changes of their groups, keeps the welcomes, messages and
// files, and never sees a text, as the server does. The other members are
// Peers. Read and change it between two runs of bp.
type PrivateChats struct {
	E2EE  *E2EE
	Chats []*PrivateChat
	// Welcomes wait for the devices of the user.
	Welcomes []api.ChatsWelcomeOutput
	Files    map[uuid.UUID]*PrivateFile
	// Before runs before the route it is keyed by, once.
	Before map[string]func()
	// Lose makes a route do what it does, once, and its answer an error.
	Lose map[string]bool
	// Counts are the requests, by route.
	Counts map[string]int
}

// PrivateChat is one of PrivateChats.
type PrivateChat struct {
	ID         uuid.UUID
	Kind, Name string
	Creator    uuid.UUID
	Members    []uuid.UUID
	Pending    map[uuid.UUID]bool
	Generation int64
	Epoch      int64
	Commits    []api.ChatsCommitOutput
	Messages   []api.ChatsMessageOutput
	// Edits are the previous versions of the messages.
	Edits map[uuid.UUID][]map[string]any
	Seq   int64
}

// PrivateFile is a file of a private chat, as the server knows it.
type PrivateFile struct {
	Name, Mime string
	Content    []byte
}

// PrivateChats adds the routes of the private chats to the instance.
func (in *Instance) PrivateChats(e *E2EE) *PrivateChats {
	p := &PrivateChats{
		E2EE: e, Files: map[uuid.UUID]*PrivateFile{}, Before: map[string]func(){}, Lose: map[string]bool{},
		Counts: map[string]int{},
	}
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /chats/":                            p.getChats,
		"POST /chats/":                           p.postChat,
		"POST /chats/direct":                     p.postDirect,
		"GET /chats/sync":                        p.getSync,
		"GET /chats/mls/welcomes":                p.getWelcomes,
		"DELETE /chats/mls/welcomes/{id}":        p.deleteWelcome,
		"GET /chats/{chat}":                      p.of(p.getChat),
		"GET /chats/{chat}/members":              p.of(p.getMembers),
		"POST /chats/{chat}/members":             p.of(p.postMembers),
		"DELETE /chats/{chat}/members/{user}":    p.of(p.deleteMember),
		"GET /chats/{chat}/mls/commits":          p.of(p.getCommits),
		"POST /chats/{chat}/mls/commits":         p.of(p.postCommit),
		"GET /chats/{chat}/messages":             p.of(p.getMessages),
		"POST /chats/{chat}/messages":            p.of(p.postMessage),
		"PATCH /chats/{chat}/messages/{id}":      p.of(p.patchMessage),
		"GET /chats/{chat}/messages/{id}/thread": p.of(p.getThread),
		"GET /chats/{chat}/messages/{id}/edits":  p.of(p.getEdits),
		"GET /chats/{chat}/pins":                 p.of(p.getPins),
		"POST /chats/{chat}/read":                p.of(p.postRead),
		"POST /chats/{chat}/threads/{id}/read":   p.of(p.postRead),
		"GET /chats/{chat}/events":               p.of(p.getEvents),
		"POST /e2ee/key-packages/claim":          p.postClaim,
		"GET /e2ee/users/identities":             p.getIdentities,
		"GET /workspaces/members_batch":          p.getPeople,
		"GET /realtime/presence":                 p.getPresence,
		"POST /files":                            p.postFile,
		"PUT /files/{id}/content":                p.putContent,
		"GET /files/{id}/content":                p.getContent,
		"GET /files/{id}":                        p.getFile,
		"DELETE /files/{id}":                     p.deleteFile,
	} {
		in.Handle(pattern, func(w http.ResponseWriter, r *http.Request) {
			p.Counts[pattern]++
			if before := p.Before[pattern]; before != nil {
				delete(p.Before, pattern)
				before()
			}
			if p.Lose[pattern] {
				delete(p.Lose, pattern)
				h(discard{}, r)
				writeError(w, http.StatusBadGateway, "BadGateway")
				return
			}
			h(w, r)
		})
	}
	return p
}

// Add adds a chat of the members, the first its creator, whose group is
// not started.
func (p *PrivateChats) Add(kind, name string, members ...uuid.UUID) *PrivateChat {
	c := &PrivateChat{
		ID: uuid.Must(uuid.NewV7()), Kind: kind, Name: name, Creator: members[0], Members: members,
		Pending: map[uuid.UUID]bool{}, Edits: map[uuid.UUID][]map[string]any{},
	}
	for _, m := range members[1:] {
		c.Pending[m] = true
	}
	p.Chats = append(p.Chats, c)
	return c
}

// Restart starts the group of c over, as when its last device left it:
// every member waits for one that starts it.
func (c *PrivateChat) Restart() {
	c.Generation++
	c.Epoch, c.Commits = 0, nil
	for _, m := range c.Members {
		c.Pending[m] = true
	}
}

// Post adds a message by author, sealed at an epoch of the current
// generation.
func (c *PrivateChat) Post(id, author uuid.UUID, ciphertext []byte, epoch int64, root *uuid.UUID) {
	c.Seq++
	c.Messages = append(c.Messages, api.ChatsMessageOutput{
		Id: id, Chat: c.ID, Seq: c.Seq, Author: &author, Kind: api.ChatsMessageOutputKindEncrypted,
		Ciphertext: &ciphertext, Epoch: &epoch, Generation: new(c.Generation), ThreadRoot: root,
		CreatedAt: time.Date(2026, 12, 20, 10, int(c.Seq), 0, 0, time.UTC),
	})
}

// commit moves the group of c to its next epoch, and tells whether it was
// at epoch of generation. Members let in are no longer pending.
func (p *PrivateChats) commit(c *PrivateChat, sender uuid.UUID, in *api.ChatsPostCommitInput) bool {
	if in.Epoch != c.Epoch || *in.Generation != c.Generation {
		return false
	}
	c.Commits = append(c.Commits, api.ChatsCommitOutput{
		Commit: in.Commit, Epoch: c.Epoch, Generation: c.Generation, CreatedAt: p.E2EE.now(),
		Sender: &sender, SenderDevice: &in.Device,
	})
	c.Epoch++
	delete(c.Pending, sender)
	if in.Welcomes == nil {
		return true
	}
	for _, w := range *in.Welcomes {
		p.Welcomes = append(p.Welcomes, api.ChatsWelcomeOutput{
			Id: uuid.Must(uuid.NewV7()), Chat: c.ID, Device: w.Device, Welcome: w.Welcome,
			Epoch: c.Epoch, Generation: c.Generation, CreatedAt: p.E2EE.now(),
		})
		for _, user := range c.Members {
			if identity := p.identity(user); identity != nil && slices.ContainsFunc(identity.Devices,
				func(d api.E2eeDeviceOutput) bool { return d.Id == w.Device }) {
				delete(c.Pending, user)
			}
		}
	}
	return true
}

func (p *PrivateChats) identity(user uuid.UUID) *api.E2eeIdentityOutput {
	if user.String() == UserID {
		return p.E2EE.Identity
	}
	return p.E2EE.Peers[user]
}

// claim takes a key package of each device of users.
func (p *PrivateChats) claim(users []uuid.UUID) []api.E2eeClaimedKeyPackageOutput {
	list := []api.E2eeClaimedKeyPackageOutput{}
	for _, user := range users {
		identity := p.identity(user)
		if identity == nil {
			continue
		}
		for i := range identity.Devices {
			id := identity.Devices[i].Id
			taken := api.E2eeClaimedKeyPackageOutput{
				Device: id, User: user, KeyPackage: p.E2EE.LastResort[id], LastResort: true,
			}
			if left := p.E2EE.Packages[id]; len(left) > 0 {
				taken.KeyPackage, taken.LastResort = left[0], false
				p.E2EE.Packages[id] = left[1:]
			}
			if taken.KeyPackage != nil {
				list = append(list, taken)
			}
		}
	}
	return list
}

// digest is that of the members of c and their devices.
func (p *PrivateChats) digest(c *PrivateChat) string {
	sum := sha256.New()
	for _, user := range c.Members {
		_, _ = sum.Write(user[:])
		if identity := p.identity(user); identity != nil {
			for i := range identity.Devices {
				id := identity.Devices[i].Id
				_, _ = sum.Write(id[:])
			}
		}
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (p *PrivateChats) output(c *PrivateChat) map[string]any {
	user := uuid.MustParse(UserID)
	out := map[string]any{
		keyID: c.ID, "kind": c.Kind, "visibility": "private", keyState: "open", "created_by": c.Creator,
		"members_can_invite": true, "is_default": false, "last_seq": c.Seq, "messages_count": len(c.Messages),
		"members_count": len(c.Members), keyCreatedAt: p.E2EE.clock, "updated_at": p.E2EE.clock,
		"mls_generation": c.Generation, "mls_epoch": c.Epoch, "membership": nil,
	}
	if c.Name != "" {
		out[keyName] = c.Name
	}
	for _, m := range c.Members {
		if m != user && c.Kind == "direct" && out["peer"] == nil {
			out["peer"] = m
		}
	}
	if slices.Contains(c.Members, user) {
		out["membership"] = c.member(user)
	}
	return out
}

func (c *PrivateChat) member(user uuid.UUID) map[string]any {
	role := "member"
	if user == c.Creator {
		role = "admin"
	}
	return map[string]any{
		"user": user, "role": role, "joined_at": "2026-12-01T10:00:00Z", keyLastRead: 0,
		"notify": "all", "muted": false, "hidden": false, "pending": c.Pending[user],
	}
}

// of answers with h for the chat the route names, a 404 without it.
func (p *PrivateChats) of(
	h func(w http.ResponseWriter, r *http.Request, c *PrivateChat),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := pathID(r, "chat")
		for _, c := range p.Chats {
			if c.ID == id && slices.Contains(c.Members, uuid.MustParse(UserID)) {
				h(w, r, c)
				return
			}
		}
		writeError(w, http.StatusNotFound, "NotFound")
	}
}

func (p *PrivateChats) getChats(w http.ResponseWriter, _ *http.Request) {
	list := make([]map[string]any, len(p.Chats))
	for i, c := range p.Chats {
		list[i] = p.output(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{keyList: list})
}

func (p *PrivateChats) postChat(w http.ResponseWriter, r *http.Request) {
	in := input[api.ChatsPostChatInput](r)
	members, name := []uuid.UUID{uuid.MustParse(UserID)}, ""
	if in.Members != nil {
		members = append(members, *in.Members...)
	}
	if in.Name != nil {
		name = *in.Name
	}
	writeJSON(w, http.StatusCreated, p.output(p.Add(string(in.Kind), name, members...)))
}

func (p *PrivateChats) postDirect(w http.ResponseWriter, r *http.Request) {
	in := input[api.ChatsPostDirectInput](r)
	for _, c := range p.Chats {
		if c.Kind == "direct" && slices.Contains(c.Members, in.User) {
			writeJSON(w, http.StatusOK, p.output(c))
			return
		}
	}
	writeJSON(w, http.StatusOK, p.output(p.Add("direct", "", uuid.MustParse(UserID), in.User)))
}

func (p *PrivateChats) getSync(w http.ResponseWriter, _ *http.Request) {
	list := make([]map[string]any, len(p.Chats))
	for i, c := range p.Chats {
		list[i] = map[string]any{
			"chat": c.ID, "last_seq": c.Seq, keyLastRead: 0, "unread": 0, "mentions": 0, "threads": 0,
			"devices": p.digest(c),
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{keyList: list})
}

func (p *PrivateChats) getWelcomes(w http.ResponseWriter, r *http.Request) {
	device, list := r.URL.Query().Get("device"), []api.ChatsWelcomeOutput{}
	for _, one := range p.Welcomes {
		if one.Device.String() == device {
			list = append(list, one)
		}
	}
	writeJSON(w, http.StatusOK, api.ChatsWelcomesOutput{List: list})
}

func (p *PrivateChats) deleteWelcome(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	p.Welcomes = slices.DeleteFunc(p.Welcomes, func(o api.ChatsWelcomeOutput) bool { return o.Id == id })
	w.WriteHeader(http.StatusNoContent)
}

func (p *PrivateChats) getChat(w http.ResponseWriter, _ *http.Request, c *PrivateChat) {
	writeJSON(w, http.StatusOK, p.output(c))
}

func (p *PrivateChats) getMembers(w http.ResponseWriter, _ *http.Request, c *PrivateChat) {
	list := make([]map[string]any, len(c.Members))
	for i, m := range c.Members {
		list[i] = c.member(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{keyList: list})
}

func (p *PrivateChats) postMembers(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	in := input[api.ChatsPostMembersInput](r)
	for _, user := range in.Users {
		c.Members = append(c.Members, user)
		c.Pending[user] = true
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": in.Users})
}

func (p *PrivateChats) deleteMember(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	user := pathID(r, "user")
	c.Members = slices.DeleteFunc(c.Members, func(id uuid.UUID) bool { return id == user })
	w.WriteHeader(http.StatusNoContent)
}

func (p *PrivateChats) getCommits(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	if c.Pending[uuid.MustParse(UserID)] {
		writeError(w, http.StatusForbidden, "Forbidden")
		return
	}
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	list := []api.ChatsCommitOutput{}
	for i := range c.Commits {
		if c.Commits[i].Epoch >= from {
			list = append(list, c.Commits[i])
		}
	}
	writeJSON(w, http.StatusOK, api.ChatsCommitsOutput{List: list})
}

func (p *PrivateChats) postCommit(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	in := input[api.ChatsPostCommitInput](r)
	if !p.commit(c, uuid.MustParse(UserID), &in) {
		writeError(w, http.StatusConflict, "Conflict")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"epoch": c.Epoch})
}

func (p *PrivateChats) getMessages(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	q := r.URL.Query()
	number := func(name string, none int64) int64 {
		if n, err := strconv.ParseInt(q.Get(name), 10, 64); err == nil {
			return n
		}
		return none
	}
	after, before, limit := number("after", -1), number("before", 1<<40), int(number("limit", 50))
	if around, err := uuid.Parse(q.Get("around")); err == nil {
		// Only what a page of one gives: the message, or the first one of its thread.
		m := c.message(around)
		if m != nil && m.ThreadRoot != nil {
			m = c.message(*m.ThreadRoot)
		}
		if m == nil {
			writeError(w, http.StatusNotFound, "NotFound")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"list": []api.ChatsMessageOutput{*m}})
		return
	}
	list := []api.ChatsMessageOutput{}
	for i := range c.Messages {
		if m := &c.Messages[i]; m.ThreadRoot == nil && m.Seq > after && m.Seq < before {
			list = append(list, *m)
		}
	}
	if len(list) > limit {
		if q.Has("after") {
			list = list[:limit]
		} else {
			list = list[len(list)-limit:]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{keyList: list})
}

func (p *PrivateChats) postMessage(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	in := input[api.ChatsPostMessageInput](r)
	if !c.takes(w, in.Ciphertext, in.Epoch, in.Generation) || in.Body != "" {
		return
	}
	c.Post(in.Id, uuid.MustParse(UserID), *in.Ciphertext, *in.Epoch, in.ThreadRoot)
	m := &c.Messages[len(c.Messages)-1]
	m.ReplyTo = in.ReplyTo
	if in.Files != nil {
		// Sealed, the server gives them back as it knows them.
		files := []api.ChatsAttachmentOutput{}
		for _, id := range *in.Files {
			f := p.Files[id]
			files = append(files, api.ChatsAttachmentOutput{
				Id: id, Name: f.Name, MimeType: f.Mime, Size: int64(len(f.Content)),
			})
		}
		m.Files = &files
	}
	writeJSON(w, http.StatusCreated, m)
}

// takes refuses what the server does: a message that is not encrypted, or
// not with a key of the current group.
func (c *PrivateChat) takes(w http.ResponseWriter, ciphertext *[]byte, epoch, generation *int64) bool {
	switch {
	case ciphertext == nil || epoch == nil || generation == nil:
		writeError(w, http.StatusBadRequest, "BadRequest")
	case *generation != c.Generation:
		writeError(w, http.StatusConflict, "Conflict")
	case *epoch > c.Epoch:
		writeError(w, http.StatusBadRequest, "BadRequest")
	default:
		return true
	}
	return false
}

func (p *PrivateChats) patchMessage(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	in, m := input[api.ChatsPatchMessageInput](r), c.message(pathID(r, "id"))
	if m == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	if !c.takes(w, in.Ciphertext, in.Epoch, in.Generation) {
		return
	}
	c.Edits[m.Id] = append(c.Edits[m.Id], map[string]any{
		keyVersion: len(c.Edits[m.Id]) + 1, "ciphertext": m.Ciphertext, "epoch": m.Epoch,
		"generation": m.Generation, "edited_at": p.E2EE.now(), "edited_by": m.Author,
	})
	m.Ciphertext, m.Epoch, m.Generation, m.EditedAt = in.Ciphertext, in.Epoch, in.Generation, new(p.E2EE.now())
	writeJSON(w, http.StatusOK, m)
}

func (c *PrivateChat) message(id uuid.UUID) *api.ChatsMessageOutput {
	for i := range c.Messages {
		if c.Messages[i].Id == id {
			return &c.Messages[i]
		}
	}
	return nil
}

func (p *PrivateChats) getThread(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	root := c.message(pathID(r, "id"))
	if root == nil || root.ThreadRoot != nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	replies := []api.ChatsMessageOutput{}
	for i := range c.Messages {
		if at := c.Messages[i].ThreadRoot; at != nil && *at == root.Id {
			replies = append(replies, c.Messages[i])
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"root": root, "replies": replies})
}

func (p *PrivateChats) getEdits(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	id := pathID(r, "id")
	writeJSON(w, http.StatusOK, map[string]any{
		keyMessage: c.message(id), "edits": append([]map[string]any{}, c.Edits[id]...),
	})
}

func (p *PrivateChats) getPins(w http.ResponseWriter, _ *http.Request, c *PrivateChat) {
	list := []map[string]any{}
	for i := range c.Messages {
		if m := &c.Messages[i]; m.Pinned != nil && *m.Pinned {
			list = append(list, map[string]any{keyMessage: m, "pinned_at": m.CreatedAt, "pinned_by": m.Author})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{keyList: list})
}

func (p *PrivateChats) postRead(w http.ResponseWriter, r *http.Request, _ *PrivateChat) {
	writeJSON(w, http.StatusOK, map[string]any{keyLastRead: input[api.ChatsPostReadInput](r).Seq})
}

func (p *PrivateChats) getEvents(w http.ResponseWriter, r *http.Request, c *PrivateChat) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	list := []map[string]any{}
	for i := range c.Messages {
		if c.Messages[i].Seq > after {
			list = append(list, map[string]any{
				"seq": c.Messages[i].Seq, "type": "message.created", "data": c.Messages[i],
				keyCreatedAt: c.Messages[i].CreatedAt,
			})
		}
	}
	// The client asks again until there is none.
	writeJSON(w, http.StatusOK, map[string]any{keyList: list, "more": len(list) > 0})
}

func (p *PrivateChats) postClaim(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, api.E2eeClaimOutput{List: p.claim(input[api.E2eePostClaimInput](r).Users)})
}

func (p *PrivateChats) getIdentities(w http.ResponseWriter, r *http.Request) {
	list := []api.E2eeIdentityOutput{}
	for _, value := range r.URL.Query()["user_id"] {
		for one := range strings.SplitSeq(value, ",") {
			if id, err := uuid.Parse(one); err == nil && p.identity(id) != nil {
				list = append(list, *p.identity(id))
			}
		}
	}
	writeJSON(w, http.StatusOK, api.E2eeIdentitiesOutput{List: list})
}

func (p *PrivateChats) getPeople(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{keyList: []any{
		map[string]any{"user_id": UserID, keyEmail: "ada@example.com", "first_name": "Ada", "last_name": "Lovelace"},
		map[string]any{"user_id": BobID, keyEmail: "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
}

func (p *PrivateChats) getPresence(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{keyList: []any{}})
}

func (p *PrivateChats) postFile(w http.ResponseWriter, r *http.Request) {
	in, id := input[api.FilesPostInput](r), uuid.Must(uuid.NewV7())
	p.Files[id] = &PrivateFile{Name: in.Name, Mime: in.MimeType}
	p.writeFile(w, http.StatusCreated, id)
}

func (p *PrivateChats) putContent(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	if p.Files[id] == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	p.Files[id].Content, _ = io.ReadAll(r.Body)
	p.writeFile(w, http.StatusOK, id)
}

func (p *PrivateChats) getContent(w http.ResponseWriter, r *http.Request) {
	f := p.Files[pathID(r, "id")]
	if f == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	_, _ = io.Copy(w, bytes.NewReader(f.Content))
}

func (p *PrivateChats) getFile(w http.ResponseWriter, r *http.Request) {
	p.writeFile(w, http.StatusOK, pathID(r, "id"))
}

func (p *PrivateChats) deleteFile(w http.ResponseWriter, r *http.Request) {
	delete(p.Files, pathID(r, "id"))
	w.WriteHeader(http.StatusNoContent)
}

func (p *PrivateChats) writeFile(w http.ResponseWriter, status int, id uuid.UUID) {
	f := p.Files[id]
	if f == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	sum := sha256.Sum256(f.Content)
	writeJSON(w, status, map[string]any{
		keyID: id, keyName: f.Name, "mime_type": f.Mime, "size": len(f.Content), "status": "ready",
		keyCreatedAt: "2026-12-20T10:00:00Z", "content_hash": hex.EncodeToString(sum[:]),
	})
}

// discard is an answer nobody gets.
type discard struct{}

func (discard) Header() http.Header { return http.Header{} }

func (discard) Write(data []byte) (int, error) { return len(data), nil }

func (discard) WriteHeader(int) {}
