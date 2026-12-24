package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"busypeople.tech/cli/internal/config"
)

// KeyringService is the service bp's tokens are kept under in the OS
// keychain; the account is the workspace's host.
const KeyringService = "busypeople"

// ErrNoToken is a workspace without a stored token: sign in again.
var ErrNoToken = errors.New("no session token")

// Keyring is a keychain of secrets by service and account. Get answers
// ErrNoToken for a missing secret.
type Keyring interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

// OSKeyring returns the OS keychain: macOS Keychain, Secret Service on
// Linux and the BSDs, Windows Credential Manager.
func OSKeyring() Keyring {
	return osKeyring{}
}

// Tokens keeps the session tokens: in Keyring when there is one and it
// works, else in files of dir/tokens (0600, folder 0700).
type Tokens struct {
	// Dir is the config folder.
	Dir string
	// Keyring is the OS keychain; nil keeps the tokens in files.
	Keyring Keyring
}

// Get returns the token of host's session, ErrNoToken when there is none.
func (t Tokens) Get(host string) (string, error) {
	if t.Keyring != nil {
		token, err := t.Keyring.Get(KeyringService, host)
		if err == nil {
			return token, nil
		}
	}
	data, err := os.ReadFile(t.path(host))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoToken
	}
	if err != nil {
		return "", fmt.Errorf("failed to read the token of %s: %w", host, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// Set keeps the token of host's session, and tells where: in the keychain
// (true), or in a file when there is no keychain or it refused.
func (t Tokens) Set(host, token string) (bool, error) {
	if t.Keyring != nil && t.Keyring.Set(KeyringService, host, token) == nil {
		// A file of an earlier session without keychain is stale now.
		if err := os.Remove(t.path(host)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return true, fmt.Errorf("failed to remove the old token of %s: %w", host, err)
		}
		return true, nil
	}
	dir := filepath.Join(t.Dir, config.TokensDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, fmt.Errorf("failed to create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".token.*")
	if err != nil {
		return false, fmt.Errorf("failed to write the token of %s: %w", host, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.WriteString(token); err != nil {
		_ = tmp.Close()
		return false, fmt.Errorf("failed to write the token of %s: %w", host, err)
	}
	if err = tmp.Close(); err != nil {
		return false, fmt.Errorf("failed to write the token of %s: %w", host, err)
	}
	if err = os.Rename(tmp.Name(), t.path(host)); err != nil {
		return false, fmt.Errorf("failed to write the token of %s: %w", host, err)
	}
	return false, nil
}

// Delete forgets the token of host's session, wherever it is.
func (t Tokens) Delete(host string) error {
	if t.Keyring != nil {
		_ = t.Keyring.Delete(KeyringService, host)
	}
	if err := os.Remove(t.path(host)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to remove the token of %s: %w", host, err)
	}
	return nil
}

// path is the file of host's token. A port's colon, which Windows refuses
// in file names, becomes an underscore.
func (t Tokens) path(host string) string {
	return filepath.Join(t.Dir, config.TokensDirName, strings.ReplaceAll(host, ":", "_"))
}

// osKeyring is the OS keychain, through go-keyring.
type osKeyring struct{}

func (osKeyring) Get(service, account string) (string, error) {
	secret, err := keyring.Get(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoToken
	}
	if err != nil {
		return "", fmt.Errorf("failed to read the keychain: %w", err)
	}
	return secret, nil
}

func (osKeyring) Set(service, account, secret string) error {
	if err := keyring.Set(service, account, secret); err != nil {
		return fmt.Errorf("failed to write the keychain: %w", err)
	}
	return nil
}

func (osKeyring) Delete(service, account string) error {
	if err := keyring.Delete(service, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("failed to write the keychain: %w", err)
	}
	return nil
}
