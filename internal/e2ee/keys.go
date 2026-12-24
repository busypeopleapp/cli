package e2ee

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/session"
)

var (
	// ErrPassphraseNeeded is a store whose key a passphrase protects, with
	// nobody to ask it.
	ErrPassphraseNeeded = errors.New("the encrypted store needs its passphrase")
	// ErrWrongPassphrase is a passphrase that doesn't open the store.
	ErrWrongPassphrase = errors.New("wrong passphrase")
	// ErrShortPassphrase is a new passphrase under MinPassphrase.
	ErrShortPassphrase = errors.New("the passphrase is too short")
	// ErrKeychain is a keychain that doesn't answer (locked, refused,
	// missing) for a store whose key it holds.
	ErrKeychain = errors.New("the keychain that holds the key of the encrypted store doesn't answer")
	// ErrKeyLost is a keychain that no longer has the key of the store:
	// nothing opens it any more.
	ErrKeyLost = errors.New("the key of the encrypted store is no longer in the keychain")
	// ErrNoRuntimeDir is a system without a folder that is private and
	// emptied at sign-out, where an unlocked key could stay.
	ErrNoRuntimeDir = errors.New("no private folder that lasts as long as the login session")
)

// MinPassphrase is how many characters a new passphrase has at least.
const MinPassphrase = 12

// Protection is what protects the key of a store.
type Protection string

// The protections of a store.
const (
	// NoStore is no store yet.
	NoStore Protection = ""
	// Keychain is the OS keychain holding the key.
	Keychain Protection = "keychain"
	// Passphrase is the key encrypted with the user's passphrase.
	Passphrase Protection = "passphrase"
)

const (
	keyFile = "key.json"
	keySize = 32
	// checkText is sealed in the key's file, to tell a wrong key.
	checkText = "bp"
	// maxMemoryKiB bounds what a key's file may ask of argon2id: 1 GiB.
	maxMemoryKiB = 1 << 20
)

// Location is where the store of a user on an instance is, and what may
// hold its key.
type Location struct {
	// ConfigDir is bp's config folder.
	ConfigDir string
	// RuntimeDir is a folder private to the user, in memory and emptied at
	// sign-out (XDG_RUNTIME_DIR), where Unlock keeps the key; empty without.
	RuntimeDir string
	// Keyring is the OS keychain, nil without.
	Keyring session.Keyring
	// Instance is the host of the instance's API, and User the user: the
	// encryption identity is the same in every workspace of an instance.
	Instance string
	User     uuid.UUID
}

// AskFunc asks the user for the passphrase of the store, or to choose one
// when it is made (creating).
type AskFunc func(ctx context.Context, creating bool) (string, error)

// keyInfo is the key's file.
type keyInfo struct {
	// ID names the store's key in the keychain.
	ID         uuid.UUID  `json:"id"`
	Protection Protection `json:"protection"`
	// Check is checkText sealed with the key.
	Check []byte `json:"check"`
	// Params and Sealed are, with a passphrase, the settings of argon2id
	// and the key sealed with what it gives.
	Params json.RawMessage `json:"params,omitempty"`
	Sealed []byte          `json:"sealed,omitempty"`
}

// Open opens the store, made if there is none: its key goes to the keychain,
// else is protected by a passphrase. ask may be nil: ErrPassphraseNeeded
// then stands for a question.
func (l Location) Open(ctx context.Context, ask AskFunc) (*Store, error) {
	if l.Instance == "" || l.User == uuid.Nil {
		return nil, errors.New("the encrypted store needs an instance and a user")
	}
	info, err := l.info()
	if err != nil {
		return nil, err
	}
	if info == nil {
		return l.create(ctx, ask)
	}
	key, err := l.key(ctx, info, ask)
	if err != nil {
		return nil, err
	}
	return newStore(l, key)
}

// Protection tells what protects the key of the store, NoStore when there
// is none.
func (l Location) Protection() (Protection, error) {
	info, err := l.info()
	if err != nil || info == nil {
		return NoStore, err
	}
	return info.Protection, nil
}

// Unlocked tells whether Unlock keeps the key, so that Open asks nothing.
func (l Location) Unlocked() bool {
	info, err := l.info()
	return err == nil && info != nil && info.Protection == Passphrase && l.unlocked(info) != nil
}

// Lock forgets the key Unlock kept.
func (l Location) Lock() error {
	if l.RuntimeDir == "" {
		return nil
	}
	return removeFile(l.runtimePath())
}

// Destroy deletes the store and its key: this device's secrets are lost.
func (l Location) Destroy(ctx context.Context) error {
	return exclusive(ctx, l.dir(), func() error {
		// The key first: without it, what is left can't be read.
		info, err := l.info()
		if err != nil {
			return err
		}
		if l.Keyring != nil && info != nil {
			_ = l.Keyring.Delete(session.KeyringService, l.account(info.ID))
		}
		if err = errors.Join(l.Lock(), removeFile(filepath.Join(l.dir(), keyFile))); err != nil {
			return err
		}
		if err = os.RemoveAll(filepath.Join(l.dir(), recordsDir)); err != nil {
			return fmt.Errorf("failed to delete the encrypted store: %w", err)
		}
		return nil
	})
}

// Unlock keeps the key of a store protected by a passphrase until the end
// of the login session or Lock, so that the next commands don't ask for it.
func (s *Store) Unlock() error {
	if s.at.RuntimeDir == "" {
		return ErrNoRuntimeDir
	}
	return writeFile(s.at.runtimePath(), s.key)
}

// dir is the folder of the store.
func (l Location) dir() string {
	return filepath.Join(l.ConfigDir, config.E2EEDirName, fileName(l.Instance), l.User.String())
}

// account is the name of the key of store in the keychain. Two config
// folders of a user share a keychain: each has its own.
func (l Location) account(store uuid.UUID) string {
	return strings.Join([]string{"e2ee", strings.ToLower(l.Instance), l.User.String(), store.String()}, ":")
}

// runtimePath is the file of the key kept by Unlock, one per store.
func (l Location) runtimePath() string {
	sum := sha256.Sum256([]byte(l.dir()))
	return filepath.Join(l.RuntimeDir, "busypeople", "e2ee-"+hex.EncodeToString(sum[:16]))
}

// bound is what a sealed value is bound to, so that none passes for
// another's: its use, the store and its name.
func (l Location) bound(use, name string) []byte {
	return []byte(strings.Join([]string{"bp e2ee v1", use, strings.ToLower(l.Instance), l.User.String(), name}, "\x00"))
}

// info reads the key's file, nil when there is no store.
func (l Location) info() (*keyInfo, error) {
	data, err := os.ReadFile(filepath.Join(l.dir(), keyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // No store is no error.
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the encrypted store: %w", err)
	}
	var info keyInfo
	if err = json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return &info, nil
}

// key gets the key of the store of info.
func (l Location) key(ctx context.Context, info *keyInfo, ask AskFunc) ([]byte, error) {
	switch info.Protection {
	case Keychain:
		return l.keychainKey(info)
	case Passphrase:
		if key := l.unlocked(info); key != nil {
			return key, nil
		}
		if ask == nil {
			return nil, ErrPassphraseNeeded
		}
		passphrase, err := ask(ctx, false)
		if err != nil {
			return nil, err
		}
		return l.unseal(info, passphrase)
	case NoStore:
	}
	return nil, ErrDamaged
}

func (l Location) keychainKey(info *keyInfo) ([]byte, error) {
	if l.Keyring == nil {
		return nil, ErrKeychain
	}
	text, err := l.Keyring.Get(session.KeyringService, l.account(info.ID))
	if errors.Is(err, session.ErrNoToken) {
		return nil, ErrKeyLost
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeychain, err)
	}
	key, err := base64.StdEncoding.DecodeString(text)
	if err != nil || !l.opens(info, key) {
		return nil, ErrKeyLost // Another store's: made again since.
	}
	return key, nil
}

// unlocked is the key Unlock kept, nil without one that opens the store.
func (l Location) unlocked(info *keyInfo) []byte {
	if l.RuntimeDir == "" {
		return nil
	}
	key, err := os.ReadFile(l.runtimePath())
	if err != nil || !l.opens(info, key) {
		return nil
	}
	return key
}

// opens tells whether key is that of the store of info.
func (l Location) opens(info *keyInfo, key []byte) bool {
	if len(key) != keySize {
		return false
	}
	_, err := open(key, info.Check, l.bound("check", ""))
	return err == nil
}

// unseal gets the key a passphrase protects.
func (l Location) unseal(info *keyInfo, passphrase string) ([]byte, error) {
	params, err := e2ee.ParsePasswordParams(info.Params)
	if err != nil || params.MemoryKiB > maxMemoryKiB {
		return nil, ErrDamaged
	}
	key, err := open(e2ee.PasswordKey(passphrase, params), info.Sealed, l.bound("key", ""))
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	if !l.opens(info, key) {
		return nil, ErrDamaged
	}
	return key, nil
}

// create makes the store, unless another bp just did.
func (l Location) create(ctx context.Context, ask AskFunc) (*Store, error) {
	key := make([]byte, keySize)
	_, _ = rand.Read(key) // Never fails.
	check, err := seal(key, []byte(checkText), l.bound("check", ""))
	if err != nil {
		return nil, err
	}
	info := &keyInfo{ID: uuid.New(), Protection: Keychain, Check: check}
	made, err := l.settle(ctx, info, func() bool { return l.keep(info.ID, key) })
	if err != nil {
		return nil, err
	}
	if !made {
		if ask == nil {
			return nil, ErrPassphraseNeeded
		}
		// Not while the store is locked: the user may take their time.
		if err = l.protect(ctx, info, key, ask); err != nil {
			return nil, err
		}
		if _, err = l.settle(ctx, info, func() bool { return true }); err != nil {
			return nil, err
		}
	}
	if now, errInfo := l.info(); errInfo != nil || now == nil || !l.opens(now, key) {
		return l.Open(ctx, ask) // Another bp's.
	}
	return newStore(l, key)
}

// settle writes the key's file once ready says the key is kept, and tells
// whether the store is there: another bp may have made it.
func (l Location) settle(ctx context.Context, info *keyInfo, ready func() bool) (bool, error) {
	made := false
	err := exclusive(ctx, l.dir(), func() error {
		there, err := l.info()
		if err != nil || there != nil {
			made = there != nil
			return err
		}
		if !ready() {
			return nil
		}
		data, err := json.Marshal(info)
		if err != nil {
			return fmt.Errorf("failed to encode the key's file: %w", err)
		}
		made = true
		return writeFile(filepath.Join(l.dir(), keyFile), data)
	})
	return made, err
}

// keep puts key in the keychain, and tells whether it is really there.
func (l Location) keep(store uuid.UUID, key []byte) bool {
	if l.Keyring == nil {
		return false
	}
	text := base64.StdEncoding.EncodeToString(key)
	if l.Keyring.Set(session.KeyringService, l.account(store), text) != nil {
		return false
	}
	kept, err := l.Keyring.Get(session.KeyringService, l.account(store))
	return err == nil && kept == text
}

// protect seals key with a passphrase the user chooses.
func (l Location) protect(ctx context.Context, info *keyInfo, key []byte, ask AskFunc) error {
	passphrase, err := ask(ctx, true)
	if err != nil {
		return err
	}
	if len([]rune(passphrase)) < MinPassphrase {
		return ErrShortPassphrase
	}
	// The second choice of RFC 9106, for machines short of memory.
	params := e2ee.PasswordParams{MemoryKiB: 64 << 10, Iterations: 3, Parallelism: 4, Salt: make([]byte, 16)}
	_, _ = rand.Read(params.Salt)
	info.Protection, info.Params = Passphrase, params.Encode()
	info.Sealed, err = seal(e2ee.PasswordKey(passphrase, params), key, l.bound("key", ""))
	return err
}
