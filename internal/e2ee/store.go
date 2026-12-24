// Package e2ee is this machine as a device of the user's end-to-end
// encryption identity. Store keeps its secrets on the disk, encrypted.
package e2ee

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

var (
	// ErrNoRecord is a record that was never saved.
	ErrNoRecord = errors.New("no such record")
	// ErrDamaged is a file of the store that can't be opened with its key:
	// changed, cut, or another store's.
	ErrDamaged = errors.New("the encrypted store is damaged")
)

const (
	recordsDir = "records"
	lockFile   = "lock"
	// lockRetry is how often a store locked by another bp is tried again.
	lockRetry = 25 * time.Millisecond
	// recordVersion starts each record's file.
	recordVersion = 1
)

// Store is the encrypted records of a user on an instance: their device's
// keys, the groups of their chats, the keys of the messages. Another bp may
// use it at the same time: see Exclusive.
type Store struct {
	at      Location
	dir     string
	key     []byte
	records []byte
	names   []byte
}

// Load reads the record name into v, as JSON; ErrNoRecord when there is
// none.
func (s *Store) Load(name string, v any) error {
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNoRecord
	}
	if err != nil {
		return fmt.Errorf("failed to read the encrypted store: %w", err)
	}
	if len(data) == 0 || data[0] != recordVersion {
		return ErrDamaged
	}
	plain, err := open(s.records, data[1:], s.at.bound("record", name))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(plain, v); err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return nil
}

// Save writes v as the record name, as JSON, in place of the one before. A
// bp stopped meanwhile leaves the one before.
func (s *Store) Save(name string, v any) error {
	plain, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to encode a record: %w", err)
	}
	sealed, err := seal(s.records, plain, s.at.bound("record", name))
	if err != nil {
		return err
	}
	return writeFile(s.path(name), append([]byte{recordVersion}, sealed...))
}

// Has tells whether there is a record name.
func (s *Store) Has(name string) bool {
	_, err := os.Stat(s.path(name))
	return err == nil
}

// Remove forgets the record name; one never saved is no error.
func (s *Store) Remove(name string) error {
	return removeFile(s.path(name))
}

// Exclusive runs change while no other bp runs one on this store. Whatever
// reads a record, then saves it changed, goes through it: two bp moving the
// same group on would otherwise lose one's keys. It doesn't nest.
func (s *Store) Exclusive(ctx context.Context, change func() error) error {
	return exclusive(ctx, s.dir, change)
}

// newStore is the store at l, whose data key is key.
func newStore(l Location, key []byte) (*Store, error) {
	records, err := derived(key, "bp e2ee store records")
	if err != nil {
		return nil, err
	}
	names, err := derived(key, "bp e2ee store names")
	if err != nil {
		return nil, err
	}
	return &Store{at: l, dir: l.dir(), key: key, records: records, names: names}, nil
}

// path is the file of the record name, which it doesn't tell: names hold
// the ids of chats.
func (s *Store) path(name string) string {
	mac := hmac.New(sha256.New, s.names)
	_, _ = mac.Write([]byte(name))
	return filepath.Join(s.dir, recordsDir, hex.EncodeToString(mac.Sum(nil)))
}

func exclusive(ctx context.Context, dir string, change func() error) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create the encrypted store: %w", err)
	}
	lock := flock.New(filepath.Join(dir, lockFile), flock.SetPermissions(0o600))
	if _, err := lock.TryLockContext(ctx, lockRetry); err != nil {
		return fmt.Errorf("failed to lock the encrypted store: %w", err)
	}
	defer func() { _ = lock.Close() }()
	return change()
}

func derived(key []byte, use string) ([]byte, error) {
	k, err := hkdf.Expand(sha256.New, key, use, sha256.Size)
	if err != nil {
		return nil, fmt.Errorf("failed to derive a key: %w", err)
	}
	return k, nil
}

// seal is AES-256-GCM: a random nonce, then the ciphertext and its tag,
// which also covers bound.
func seal(key, plain, bound []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, plain, bound), nil //nolint:gosec // This AEAD makes its random nonce itself.
}

// open opens what seal made with the same bound, else ErrDamaged.
func open(key, sealed, bound []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nil, sealed, bound)
	if err != nil {
		return nil, ErrDamaged
	}
	return plain, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to use a key: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("failed to use a key: %w", err)
	}
	return aead, nil
}

// writeFile writes data at path, readable by the user only, on the disk
// before it takes the place of what was there.
func writeFile(path string, data []byte) error {
	failed := func(err error) error { return fmt.Errorf("failed to write the encrypted store: %w", err) }
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return failed(err)
	}
	tmp, err := os.CreateTemp(dir, ".new.*")
	if err != nil {
		return failed(err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return failed(err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return failed(err)
	}
	return nil
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to remove from the encrypted store: %w", err)
	}
	return nil
}

// fileName is host as a file name: a port's colon, which Windows refuses,
// becomes an underscore.
func fileName(host string) string {
	return strings.ReplaceAll(strings.ToLower(host), ":", "_")
}
