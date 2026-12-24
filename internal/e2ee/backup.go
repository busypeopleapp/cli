package e2ee

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"

	_ "embed" // The common passwords.
)

var (
	// ErrNoBackup is a user without a key backup.
	ErrNoBackup = errors.New("no key backup")
	// ErrBackupExists is a backup there already.
	ErrBackupExists = errors.New("there is a key backup already")
	// ErrBackupLocked is a backup this machine doesn't have the key of.
	ErrBackupLocked = errors.New("this machine doesn't have the key of the backup")
	// ErrWrongSecret is a master password, or a recovery key, that doesn't
	// open the backup.
	ErrWrongSecret = errors.New("it doesn't open the backup")
	// ErrRecoveryKey is a text that is not a recovery key.
	ErrRecoveryKey = errors.New("not a recovery key")
	// ErrBackupNoIdentity is a backup that doesn't hold the user's current
	// identity.
	ErrBackupNoIdentity = errors.New("the backup doesn't hold the identity")
	// ErrWithheld is a backup the server gives a part of only: workspaces
	// that don't allow restoring their private chats.
	ErrWithheld = errors.New("the server withholds a part of the backup")
	// ErrWeakPassword is a master password too easy to guess.
	ErrWeakPassword = errors.New("the password is too weak")
	// ErrCommonPassword is one of the most common passwords.
	ErrCommonPassword = errors.New("the password is one of the most common")
)

const (
	// chunksPage is how many chunks of the backup are read at once.
	chunksPage = 100
	// chunkSize is how large a chunk is at most, before it is encrypted:
	// the server takes 64 KiB.
	chunkSize = 48 << 10

	entryIdentity = "identity"
	entryEpochs   = "epochs"
)

// commonPasswords are those of 8 characters and more among the 10,000 most
// common, one a line, sorted, in lower case: from SecLists
// (MIT, see commonpasswords/LICENSE).
//
//go:embed commonpasswords/list.txt
var commonPasswords string

// Secret opens the backup: the master password, or the recovery key.
type Secret struct {
	Password string
	Recovery string
}

// backupRecord is what this machine keeps of the backup.
type backupRecord struct {
	Key     []byte `json:"key"`
	Version int64  `json:"version"`
	// Read is whether what the backup held was read, once, by this machine.
	Read bool `json:"read"`
	// Identity is the version of the identity in the backup, 0 without,
	// and Chats the epochs of each chat in it.
	Identity int64                  `json:"identity"`
	Chats    map[uuid.UUID][]string `json:"chats,omitempty"`
}

// Backup reads the backup of the user as the server has it, ErrNoBackup
// without, and whether this machine has its key.
func (d *Device) Backup(ctx context.Context) (*api.E2eeBackupOutput, bool, error) {
	res, err := d.Client.E2eeBackupGetWithResponse(ctx)
	if errors.Is(err, api.ErrNotFound) {
		return nil, false, ErrNoBackup
	}
	if err != nil {
		return nil, false, err //nolint:wrapcheck // Told by the command, as every API error.
	}
	b, err := d.backupKept()
	return res.JSON200, b != nil && b.Version == res.JSON200.Version, err
}

// CheckPassword checks a new master password: ErrWeakPassword,
// ErrCommonPassword. It is checked here: the server must never see it.
func (d *Device) CheckPassword(ctx context.Context, password string) error {
	res, err := d.Client.E2eeBackupPolicyGetWithResponse(ctx)
	if err != nil {
		return err //nolint:wrapcheck // As above.
	}
	if password == "" || int64(EntropyBits(password)) < res.JSON200.MinEntropyBits {
		return ErrWeakPassword
	}
	if _, common := slices.BinarySearch(strings.Split(commonPasswords, "\n"), strings.ToLower(password)); common {
		return ErrCommonPassword
	}
	return nil
}

// EntropyBits is the strength of a password as the server counts it: its
// length in bytes, times the bits of the kinds of characters it has.
func EntropyBits(password string) int {
	var lower, upper, digit, symbol int
	for _, r := range password {
		switch {
		case unicode.IsLower(r):
			lower = 26
		case unicode.IsUpper(r):
			upper = 26
		case unicode.IsDigit(r):
			digit = 10
		default:
			symbol = 32
		}
	}
	pool := lower + upper + digit + symbol
	if pool == 0 {
		return 0
	}
	return int(float64(len(password)) * math.Log2(float64(pool)))
}

// SetUpBackup makes the backup, opened by password or by the recovery key
// it returns, which nobody can show again.
func (d *Device) SetUpBackup(ctx context.Context, password string) (string, error) {
	recovery := ""
	err := d.Store.Exclusive(ctx, func() error {
		if _, err := d.ready(ctx); err != nil {
			return err
		}
		if _, _, err := d.Backup(ctx); !errors.Is(err, ErrNoBackup) {
			return cmp.Or(err, ErrBackupExists)
		}
		var err error
		recovery, err = d.newBackup(ctx, password)
		return err
	})
	return recovery, err
}

// OpenBackup opens the backup with secret on a machine that is a device
// already, and restores the read keys of the past messages. It returns the
// workspaces whose part the server withholds.
func (d *Device) OpenBackup(ctx context.Context, secret Secret) ([]uuid.UUID, error) {
	var withheld []uuid.UUID
	err := d.Store.Exclusive(ctx, func() error {
		if _, err := d.ready(ctx); err != nil {
			return err
		}
		b, err := d.openBackup(ctx, secret)
		if err != nil {
			return err
		}
		withheld, err = d.pull(ctx, b)
		return err
	})
	return withheld, err
}

// Restore makes this machine a device named name from the backup, and
// restores the read keys of the past messages. It returns the workspaces
// whose part the server withholds.
func (d *Device) Restore(ctx context.Context, secret Secret, name string) ([]uuid.UUID, error) {
	var withheld []uuid.UUID
	err := d.Store.Exclusive(ctx, func() error {
		if err := d.joinable(ctx); err != nil {
			return err
		}
		b, err := d.openBackup(ctx, secret)
		if err != nil {
			return err
		}
		c, err := d.chunks(ctx, b)
		if err != nil {
			return err
		}
		shown, err := d.Client.E2eeIdentityGetWithResponse(ctx)
		if err != nil {
			return err //nolint:wrapcheck // As above.
		}
		i := slices.IndexFunc(c.identities, func(id identity) bool { return id.is(shown.JSON200.SigningKey) })
		if i < 0 {
			return ErrBackupNoIdentity
		}
		id := identity{Seed: c.identities[i].Seed, Version: shown.JSON200.Version}
		if err = d.register(ctx, id, name); err != nil {
			return err
		}
		if err = d.keep(b, c); err != nil {
			return err
		}
		withheld = c.withheld
		s, err := d.ready(ctx)
		if err != nil {
			return err
		}
		_, err = d.Client.E2eeBackupRestoredPostWithResponse(ctx, api.E2eePostRestoredInput{Device: s.ID})
		return err //nolint:wrapcheck // As above.
	})
	return withheld, err
}

// ChangePassword replaces the master password.
func (d *Device) ChangePassword(ctx context.Context, password string) error {
	return d.Store.Exclusive(ctx, func() error {
		b, err := d.backupHere(ctx)
		if err != nil {
			return err
		}
		params, wrap, err := wrapped(b.Key, password)
		if err != nil {
			return err
		}
		_, err = d.Client.E2eeBackupPatchWithResponse(ctx, api.E2eePatchBackupInput{
			PasswordMethod: api.E2eePatchBackupInputPasswordMethodArgon2id,
			PasswordParams: params, PasswordWrap: wrap,
			Version: int32(b.Version),
		})
		return err //nolint:wrapcheck // As above.
	})
}

// NewRecoveryKey replaces the recovery key, and returns the new one. The
// server only takes it with a new backup: this machine reads the whole
// backup first, then sends it again. ErrWithheld when it can't read it all:
// the rest would be lost. password is the master password, which stays.
func (d *Device) NewRecoveryKey(ctx context.Context, password string) (string, error) {
	recovery := ""
	err := d.Store.Exclusive(ctx, func() error {
		if _, err := d.backupHere(ctx); err != nil {
			return err
		}
		b, err := d.openBackup(ctx, Secret{Password: password})
		if err != nil {
			return err
		}
		withheld, err := d.pull(ctx, b)
		if err != nil {
			return err
		}
		if len(withheld) > 0 {
			return ErrWithheld
		}
		recovery, err = d.newBackup(ctx, password)
		return err
	})
	return recovery, err
}

// RemoveBackup deletes the backup.
func (d *Device) RemoveBackup(ctx context.Context) error {
	if _, err := d.Client.E2eeBackupDeleteWithResponse(ctx); err != nil {
		if errors.Is(err, api.ErrNotFound) {
			return ErrNoBackup
		}
		return err //nolint:wrapcheck // As above.
	}
	if d.Store == nil {
		return nil
	}
	return d.Store.Remove(recordBackup)
}

// BackUp sends what this machine holds and the backup doesn't: the
// identity, and the read keys of the chats, once it read what the backup
// holds, when linking couldn't. It returns how many read keys it sent;
// ErrBackupLocked without the key of the backup.
func (d *Device) BackUp(ctx context.Context) (int, error) {
	sent := 0
	err := d.Store.Exclusive(ctx, func() error {
		b, err := d.backupHere(ctx)
		if err != nil {
			return err
		}
		if !b.Read {
			if _, err = d.pull(ctx, b); err != nil {
				return err
			}
		}
		sent, err = d.send(ctx, b)
		return err
	})
	return sent, err
}

// backupKept is what this machine keeps of the backup, nil without.
func (d *Device) backupKept() (*backupRecord, error) {
	if d.Store == nil {
		return nil, nil //nolint:nilnil // Nothing kept is no error.
	}
	var b backupRecord
	err := d.Store.Load(recordBackup, &b)
	if errors.Is(err, ErrNoRecord) {
		return nil, nil //nolint:nilnil // As above.
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// backupHere is what this machine keeps of the current backup:
// ErrNoBackup, ErrBackupLocked.
func (d *Device) backupHere(ctx context.Context) (*backupRecord, error) {
	if _, err := d.ready(ctx); err != nil {
		return nil, err
	}
	_, here, err := d.Backup(ctx)
	if err != nil {
		return nil, err
	}
	if !here {
		return nil, ErrBackupLocked
	}
	return d.backupKept()
}

// newBackup makes a backup, in place of the one there, and sends it what
// this machine holds.
func (d *Device) newBackup(ctx context.Context, password string) (string, error) {
	key, recovery := e2ee.NewKey(), e2ee.NewKey()
	params, wrap, err := wrapped(key, password)
	if err != nil {
		return "", err
	}
	recoveryWrap, err := e2ee.SealChunk(recovery, key)
	if err != nil {
		return "", fmt.Errorf("failed to encrypt the key of the backup: %w", err)
	}
	res, err := d.Client.E2eeBackupPutWithResponse(ctx, api.E2eePutBackupInput{
		PasswordMethod: api.E2eePutBackupInputPasswordMethodArgon2id,
		PasswordParams: params, PasswordWrap: wrap, RecoveryWrap: recoveryWrap,
	})
	if err != nil {
		return "", err //nolint:wrapcheck // As above.
	}
	text := e2ee.RecoveryText(recovery)
	b := &backupRecord{Key: key, Version: res.JSON200.Version, Read: true}
	if err = d.Store.Save(recordBackup, b); err != nil {
		return text, err
	}
	// The recovery key is told even when this fails: it is good, and the
	// next sync sends the rest.
	_, err = d.send(ctx, b)
	return text, err
}

// openBackup gets the key of the backup, and nothing else: it is kept once
// what it holds was read.
func (d *Device) openBackup(ctx context.Context, secret Secret) (*backupRecord, error) {
	out, _, err := d.Backup(ctx)
	if err != nil {
		return nil, err
	}
	var with, wrap []byte
	if secret.Recovery != "" {
		if with, err = e2ee.ParseRecoveryText(secret.Recovery); err != nil {
			return nil, ErrRecoveryKey
		}
		wrap = out.RecoveryWrap
	} else {
		params, errParams := e2ee.ParsePasswordParams(out.PasswordParams)
		if errParams != nil || params.MemoryKiB > maxMemoryKiB {
			return nil, fmt.Errorf("unreadable settings of the master password: %w", e2ee.ErrInvalidPasswordParams)
		}
		with, wrap = e2ee.PasswordKey(secret.Password, params), out.PasswordWrap
	}
	key, err := e2ee.OpenChunk(with, wrap)
	if err != nil {
		return nil, ErrWrongSecret
	}
	return &backupRecord{Key: key, Version: out.Version}, nil
}

// wrapped is the settings of a master password, and key sealed with it.
func wrapped(key []byte, password string) ([]byte, []byte, error) {
	// OWASP's figures, as the apps.
	p := e2ee.PasswordParams{MemoryKiB: 64 << 10, Iterations: 3, Parallelism: 1, Salt: make([]byte, 16)}
	_, _ = rand.Read(p.Salt) // Never fails.
	wrap, err := e2ee.SealChunk(e2ee.PasswordKey(password, p), key)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to encrypt the key of the backup: %w", err)
	}
	return p.Encode(), wrap, nil
}

// contents is what a backup holds.
type contents struct {
	identities []identity
	chats      map[uuid.UUID]*Chat
	withheld   []uuid.UUID
}

// pull reads the backup of b and keeps the read keys in it. It returns the
// workspaces withheld.
func (d *Device) pull(ctx context.Context, b *backupRecord) ([]uuid.UUID, error) {
	c, err := d.chunks(ctx, b)
	if err != nil {
		return nil, err
	}
	return c.withheld, d.keep(b, c)
}

// chunks reads the backup of b.
func (d *Device) chunks(ctx context.Context, b *backupRecord) (*contents, error) {
	c := &contents{chats: map[uuid.UUID]*Chat{}}
	params := &api.E2eeBackupChunksGetParams{Limit: new(int32(chunksPage))}
	for {
		res, err := d.Client.E2eeBackupChunksGetWithResponse(ctx, params)
		if err != nil {
			return nil, err //nolint:wrapcheck // As above.
		}
		if res.JSON200.Withheld != nil {
			c.withheld = *res.JSON200.Withheld
		}
		list := res.JSON200.List
		for i := range list {
			text, errOpen := e2ee.OpenChunk(b.Key, list[i].Chunk)
			if errOpen != nil {
				continue // Of an older key of the backup, as the apps do.
			}
			if err = c.add(text, list[i].Workspace); err != nil {
				return nil, err
			}
		}
		if len(list) < chunksPage {
			return c, nil
		}
		params.After = &list[len(list)-1].Id
	}
}

// add reads the entries of a chunk about workspace.
func (c *contents) add(text []byte, workspace *uuid.UUID) error {
	var entries []json.RawMessage
	if err := json.Unmarshal(text, &entries); err != nil {
		return fmt.Errorf("unreadable backup: %w", err)
	}
	for _, raw := range entries {
		var kind struct {
			T string `json:"t"`
		}
		if err := json.Unmarshal(raw, &kind); err != nil {
			return fmt.Errorf("unreadable backup: %w", err)
		}
		switch kind.T {
		case entryIdentity:
			var e e2ee.IdentityEntry
			if err := json.Unmarshal(raw, &e); err != nil {
				return fmt.Errorf("unreadable backup: %w", err)
			}
			c.identities = append(c.identities, identity{Seed: e.SecretKey, Version: int64(e.Version)})
		case entryEpochs:
			var e e2ee.EpochsEntry
			if err := json.Unmarshal(raw, &e); err != nil {
				return fmt.Errorf("unreadable backup: %w", err)
			}
			c.addEpochs(&e, workspace)
		default: // Of a later app.
		}
	}
	return nil
}

// addEpochs adds the read keys of a chat; one without a valid id is skipped.
func (c *contents) addEpochs(e *e2ee.EpochsEntry, workspace *uuid.UUID) {
	id, err := uuid.Parse(e.Chat)
	if err != nil {
		return
	}
	chat := c.chats[id]
	if chat == nil {
		chat = &Chat{Epochs: map[string]e2ee.BackupEpoch{}}
		c.chats[id] = chat
	}
	maps.Copy(chat.Epochs, e.Epochs)
	if workspace != nil {
		chat.Workspace = *workspace
	}
}

// keep adds what a backup holds to this machine's records, then b, which
// notes it as in the backup.
func (d *Device) keep(b *backupRecord, c *contents) error {
	var known []uuid.UUID
	if err := d.Store.Load(recordChats, &known); err != nil && !errors.Is(err, ErrNoRecord) {
		return err
	}
	b.Read, b.Chats = true, map[uuid.UUID][]string{}
	for _, id := range slices.SortedFunc(maps.Keys(c.chats), func(a, b uuid.UUID) int {
		return strings.Compare(a.String(), b.String())
	}) {
		from := c.chats[id]
		var chat Chat
		if err := d.Store.Load(prefixChat+id.String(), &chat); err != nil && !errors.Is(err, ErrNoRecord) {
			return err
		}
		if chat.Epochs == nil {
			chat.Epochs = map[string]e2ee.BackupEpoch{}
		}
		maps.Copy(chat.Epochs, from.Epochs)
		chat.Workspace = cmp.Or(chat.Workspace, from.Workspace)
		if err := d.Store.Save(prefixChat+id.String(), chat); err != nil {
			return err
		}
		if !slices.Contains(known, id) {
			known = append(known, id)
		}
		b.Chats[id] = slices.Sorted(maps.Keys(from.Epochs))
	}
	if err := d.Store.Save(recordChats, known); err != nil {
		return err
	}
	for _, id := range c.identities {
		b.Identity = max(b.Identity, id.Version)
	}
	return d.Store.Save(recordBackup, b)
}

// send sends to the backup of b what it doesn't hold, noting it as it goes.
func (d *Device) send(ctx context.Context, b *backupRecord) (int, error) {
	s, err := d.ready(ctx)
	if err != nil {
		return 0, err
	}
	post := func(workspace *uuid.UUID, entry any) error {
		text, errText := json.Marshal([]any{entry})
		if errText != nil {
			return fmt.Errorf("failed to encode the backup: %w", errText)
		}
		chunk, errText := e2ee.SealChunk(b.Key, text)
		if errText != nil {
			return fmt.Errorf("failed to encrypt the backup: %w", errText)
		}
		_, errText = d.Client.E2eeBackupChunksPostWithResponse(ctx, api.E2eePostBackupChunkInput{
			Chunk: chunk, Device: s.ID, Workspace: workspace,
			Version: int32(b.Version),
		})
		return errText //nolint:wrapcheck // As above.
	}
	if b.Identity != s.Identity.Version {
		err = post(
			nil,
			e2ee.IdentityEntry{T: entryIdentity, SecretKey: s.Identity.Seed, Version: int(s.Identity.Version)},
		)
		if err != nil {
			return 0, err
		}
		b.Identity = s.Identity.Version
		if err = d.Store.Save(recordBackup, b); err != nil {
			return 0, err
		}
	}
	var known []uuid.UUID
	if err = d.Store.Load(recordChats, &known); err != nil && !errors.Is(err, ErrNoRecord) {
		return 0, err
	}
	sent := 0
	for _, id := range known {
		n, errChat := d.sendChat(b, id, post)
		sent += n
		if errChat != nil && !errors.Is(errChat, api.ErrInvalid) { // Invalid: of a workspace the user left.
			return sent, errChat
		}
	}
	return sent, nil
}

// sendChat sends the read keys of a chat the backup doesn't hold.
func (d *Device) sendChat(b *backupRecord, id uuid.UUID, post func(*uuid.UUID, any) error) (int, error) {
	var chat Chat
	if err := d.Store.Load(prefixChat+id.String(), &chat); err != nil {
		return 0, err
	}
	var workspace *uuid.UUID
	if chat.Workspace != uuid.Nil {
		workspace = &chat.Workspace
	}
	fresh := slices.DeleteFunc(slices.Sorted(maps.Keys(chat.Epochs)), func(epoch string) bool {
		return slices.Contains(b.Chats[id], epoch)
	})
	sent := 0
	for len(fresh) > 0 {
		entry := e2ee.EpochsEntry{T: entryEpochs, Chat: id.String(), Epochs: map[string]e2ee.BackupEpoch{}}
		n, size := 0, 0
		for ; n < len(fresh); n++ {
			text, err := json.Marshal(chat.Epochs[fresh[n]])
			if err != nil {
				return sent, fmt.Errorf("failed to encode the backup: %w", err)
			}
			if size += len(text) + len(fresh[n]) + 8; n > 0 && size > chunkSize {
				break
			}
			entry.Epochs[fresh[n]] = chat.Epochs[fresh[n]]
		}
		if err := post(workspace, entry); err != nil {
			return sent, err
		}
		if b.Chats == nil {
			b.Chats = map[uuid.UUID][]string{}
		}
		b.Chats[id] = append(b.Chats[id], fresh[:n]...)
		if err := d.Store.Save(recordBackup, b); err != nil {
			return sent, err
		}
		sent, fresh = sent+n, fresh[n:]
	}
	return sent, nil
}
