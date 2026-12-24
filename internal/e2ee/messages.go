package e2ee

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
)

var (
	// ErrNoReadKey is a message this machine never got the key of: it was
	// sent before this device was let in the chat.
	ErrNoReadKey = errors.New("this machine doesn't have the key of the message")
	// ErrUnreadable is a message that doesn't open with its key, or that no
	// device of its author signed.
	ErrUnreadable = errors.New("the message can't be read")
)

// Content is what a message of a private chat says, as the apps write it.
type Content struct {
	// Body is Markdown, as that of the other messages.
	Body  string `json:"body"`
	Files []File `json:"files,omitempty"`
	// Reaction makes the message a reaction to another, and nothing else.
	Reaction *Reaction `json:"reaction,omitempty"`
	// Voice is the length and the waveform of a voice message.
	Voice json.RawMessage `json:"voice,omitempty"`
}

// File is a file of a private chat: what the server doesn't know of it, and
// its key.
type File struct {
	ID       uuid.UUID `json:"id"`
	Key      []byte    `json:"key"`
	MimeType string    `json:"mimeType"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Width    *int64    `json:"width,omitempty"`
	Height   *int64    `json:"height,omitempty"`
}

// Reaction is an emoji given to a message, or taken back.
type Reaction struct {
	Emoji   string    `json:"emoji"`
	Message uuid.UUID `json:"message"`
	On      bool      `json:"on"`
}

// Sealed is a content encrypted for a chat, as the server takes it.
type Sealed struct {
	Ciphertext []byte
	Epoch      int64
	Generation int64
}

// Chat is what this machine keeps of a private chat.
type Chat struct {
	// Epochs are its read keys, by generation and epoch, and who had them:
	// messages open with them.
	Epochs map[string]e2ee.BackupEpoch `json:"epochs"`
	// Workspace is the chat's, uuid.Nil when unknown.
	Workspace uuid.UUID `json:"workspace"`
	// Generation is which of the chat's groups State is, and Epoch where
	// it is. A chat's group starts over when nobody is left to let devices
	// in.
	Generation int64 `json:"generation,omitempty"`
	Epoch      int64 `json:"epoch,omitempty"`
	// State is the MLS group, empty while this device isn't in it.
	State []byte `json:"state,omitempty"`
	// Pending is a commit sent, or about to be, whose answer isn't known.
	Pending *pendingCommit `json:"pending,omitempty"`
	// Devices is the server's digest of the devices of the chat when the
	// group was last made to match them.
	Devices string `json:"devices,omitempty"`
}

// pendingCommit is a commit of this device, and the group after it: no
// device can apply its own commit, so without this a bp stopped before the
// answer would be out of the group for good.
type pendingCommit struct {
	Commit []byte `json:"commit"`
	State  []byte `json:"state"`
}

// Open opens a message of the chat id, written by author, with the read
// keys kept: ErrNoReadKey, ErrUnreadable.
func (c *Chat) Open(id uuid.UUID, m *api.ChatsMessageOutput) (*Content, error) {
	if m.Ciphertext == nil || m.Author == nil || m.Epoch == nil || *m.Epoch < 0 {
		return nil, ErrUnreadable
	}
	keys, ok := c.Epochs[epochKey(value(m.Generation), *m.Epoch)]
	if !ok {
		return nil, ErrNoReadKey
	}
	opened, err := e2ee.OpenMessage(keys.Key,
		e2ee.MessageRef{Chat: id, Message: m.Id, Epoch: uint64(*m.Epoch)}, *m.Ciphertext)
	if err != nil {
		return nil, ErrUnreadable
	}
	author := m.Author.String()
	if !slices.ContainsFunc(keys.Members, func(d e2ee.BackupMember) bool {
		return strings.EqualFold(d.UserID, author) && string(d.DeviceKey) == string(opened.DeviceKey)
	}) {
		return nil, ErrUnreadable
	}
	var content Content
	if err = json.Unmarshal(opened.Content, &content); err != nil {
		return nil, ErrUnreadable
	}
	return &content, nil
}

// Behind tells whether the group moved on since what is kept, as the
// generation and epoch of a message, or of the chat, say.
func (c *Chat) Behind(generation, epoch *int64) bool {
	if g := value(generation); g != c.Generation {
		return g > c.Generation
	}
	return len(c.State) == 0 || value(epoch) > c.Epoch
}

// Chat is what is kept of a chat, empty when nothing is.
func (g *Groups) Chat(id uuid.UUID) (*Chat, error) {
	c := &Chat{}
	if err := g.Device.Store.Load(prefixChat+id.String(), c); err != nil && !errors.Is(err, ErrNoRecord) {
		return nil, err
	}
	if c.Epochs == nil {
		c.Epochs = map[string]e2ee.BackupEpoch{}
	}
	return c, nil
}

// File is the file id of a private chat, nil when no message read on this
// machine had it.
func (g *Groups) File(id uuid.UUID) (*File, error) {
	var f File
	err := g.Device.Store.Load(prefixFile+id.String(), &f)
	if errors.Is(err, ErrNoRecord) {
		return nil, nil //nolint:nilnil // Not one of a private chat, for all this machine knows.
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// KeepFiles keeps the keys of files, which only their messages have, so
// that their ids are enough to read them.
func (g *Groups) KeepFiles(files []File) error {
	for _, f := range files {
		name := prefixFile + f.ID.String()
		if g.Device.Store.Has(name) {
			continue
		}
		if err := g.Device.Store.Save(name, f); err != nil {
			return err
		}
	}
	return nil
}

// SealFile encrypts a file with a new key, which it returns: it goes in the
// message.
func SealFile(plain []byte) ([]byte, []byte, error) {
	key := e2ee.NewKey()
	sealed, err := e2ee.SealFile(key, plain)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to encrypt a file: %w", err)
	}
	return sealed, key, nil
}

// Open decrypts the bytes of the file, ErrUnreadable when they are not its
// own.
func (f *File) Open(sealed []byte) ([]byte, error) {
	plain, err := e2ee.OpenFile(f.Key, sealed)
	if err != nil {
		return nil, ErrUnreadable
	}
	return plain, nil
}

// epochKey names an epoch as the apps and the backup do: the first
// generation's by their number alone.
func epochKey(generation, epoch int64) string {
	text := strconv.FormatInt(epoch, 10)
	if generation == 0 {
		return text
	}
	return strconv.FormatInt(generation, 10) + ":" + text
}

// epochOf is the epoch of a group, as the API counts.
func epochOf(group *e2ee.Group) int64 {
	return int64(min(group.Epoch(), math.MaxInt64))
}

func value[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
