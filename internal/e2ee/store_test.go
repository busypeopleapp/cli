package e2ee_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/testhelpers"
)

const passphrase = "correct horse battery"

type record struct {
	Secret []byte `json:"secret"`
	Count  int    `json:"count"`
}

func location(t *testing.T) e2ee.Location {
	t.Helper()
	return e2ee.Location{
		ConfigDir: t.TempDir(), RuntimeDir: t.TempDir(), Keyring: &testhelpers.Keyring{},
		Instance: "api.example.com:8443", User: uuid.MustParse(testhelpers.UserID),
	}
}

// answers gives passphrase, and counts the questions.
func answers(passphrase string, asked *int) e2ee.AskFunc {
	return func(context.Context, bool) (string, error) {
		*asked++
		return passphrase, nil
	}
}

// files are the files under dir, by path.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		found[path] = string(data)
		return err
	}))
	return found
}

func TestRecords(t *testing.T) {
	t.Parallel()
	l := location(t)
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	var got record
	require.ErrorIs(t, s.Load("chat-1", &got), e2ee.ErrNoRecord)
	want := record{Secret: []byte("the device key"), Count: 1}
	require.NoError(t, s.Save("chat-1", want))

	// The next command reads it again, with the keychain only.
	s, err = l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Load("chat-1", &got))
	assert.Equal(t, want, got)
	protection, err := l.Protection()
	require.NoError(t, err)
	assert.Equal(t, e2ee.Keychain, protection)

	// Neither the names nor the content are readable, by anybody else.
	for path, data := range files(t, l.ConfigDir) {
		assert.NotContains(t, path, "chat-1")
		assert.NotContains(t, data, "device key")
		assert.NotContains(t, data, "dGhlIGRldmljZSBrZXk") // In base64.
		if runtime.GOOS != "windows" {
			info, errStat := os.Stat(path)
			require.NoError(t, errStat)
			assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), path)
		}
	}

	require.NoError(t, s.Remove("chat-1"))
	require.NoError(t, s.Remove("chat-1"))
	require.ErrorIs(t, s.Load("chat-1", &got), e2ee.ErrNoRecord)
}

// A record changed, cut, or put in the place of another is refused.
func TestDamaged(t *testing.T) {
	t.Parallel()
	l := location(t)
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Save("a", record{Count: 1}))
	before := files(t, l.ConfigDir)
	require.NoError(t, s.Save("b", record{Count: 2}))
	var a, b string
	for path := range files(t, l.ConfigDir) {
		if !strings.Contains(path, "records") {
			continue
		}
		if _, ok := before[path]; ok {
			a = path
		} else {
			b = path
		}
	}
	data, err := os.ReadFile(b)
	require.NoError(t, err)
	flipped := append([]byte(nil), data...)
	flipped[len(flipped)-1] ^= 1
	for name, content := range map[string][]byte{
		"another's": data, "empty": {}, "cut": data[:5], "changed": flipped, "another version": append([]byte{9}, data[1:]...),
	} {
		path, of := a, "a"
		if name == "changed" {
			path, of = b, "b"
		}
		require.NoError(t, os.WriteFile(path, content, 0o600))
		var got record
		require.ErrorIs(t, s.Load(of, &got), e2ee.ErrDamaged, name)
	}
}

// Another user, or another instance, has another store.
func TestApart(t *testing.T) {
	t.Parallel()
	l := location(t)
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Save("a", record{Count: 1}))
	for _, change := range []func(*e2ee.Location){
		func(l *e2ee.Location) { l.User = uuid.New() },
		func(l *e2ee.Location) { l.Instance = "api.example.org" },
	} {
		other := l
		change(&other)
		s, err = other.Open(t.Context(), nil)
		require.NoError(t, err)
		require.ErrorIs(t, s.Load("a", &record{}), e2ee.ErrNoRecord)
	}
	_, err = e2ee.Location{ConfigDir: t.TempDir()}.Open(t.Context(), nil)
	require.Error(t, err)
}

// The changes of several bp follow one another: none is lost.
func TestExclusive(t *testing.T) {
	t.Parallel()
	l := location(t)
	const writers, changes = 8, 5
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			// Each opens it as another process: they also race to make it.
			s, err := l.Open(t.Context(), nil)
			if !assert.NoError(t, err) { //nolint:testifylint // Not the test's goroutine.
				return
			}
			for range changes {
				assert.NoError(t, s.Exclusive(t.Context(), func() error {
					var r record
					if errLoad := s.Load("count", &r); errLoad != nil && !errors.Is(errLoad, e2ee.ErrNoRecord) {
						return errLoad
					}
					r.Count++
					return s.Save("count", r)
				}))
			}
		})
	}
	wg.Wait()
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	var r record
	require.NoError(t, s.Load("count", &r))
	assert.Equal(t, writers*changes, r.Count)

	// Waiting for another bp ends with the command.
	ctx, stop := context.WithCancel(t.Context())
	require.NoError(t, s.Exclusive(ctx, func() error {
		stop()
		require.ErrorIs(t, s.Exclusive(ctx, func() error { return nil }), context.Canceled)
		return nil
	}))
}

func TestPassphrase(t *testing.T) {
	t.Parallel()
	l := location(t)
	l.Keyring = &testhelpers.Keyring{Broken: true}
	_, err := l.Open(t.Context(), nil)
	require.ErrorIs(t, err, e2ee.ErrPassphraseNeeded)
	asked := 0
	_, err = l.Open(t.Context(), answers("short", &asked))
	require.ErrorIs(t, err, e2ee.ErrShortPassphrase)
	protection, err := l.Protection()
	require.NoError(t, err)
	assert.Equal(t, e2ee.NoStore, protection, "nothing is made without it")

	s, err := l.Open(t.Context(), answers(passphrase, &asked))
	require.NoError(t, err)
	require.NoError(t, s.Save("a", record{Count: 1}))
	_, err = l.Open(t.Context(), nil)
	require.ErrorIs(t, err, e2ee.ErrPassphraseNeeded)
	_, err = l.Open(t.Context(), answers("not this one at all", &asked))
	require.ErrorIs(t, err, e2ee.ErrWrongPassphrase)

	// Unlocked, it asks nothing until it is locked again.
	assert.False(t, l.Unlocked())
	require.NoError(t, s.Unlock())
	assert.True(t, l.Unlocked())
	s, err = l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Load("a", &record{}))
	require.NoError(t, l.Lock())
	assert.False(t, l.Unlocked())
	_, err = l.Open(t.Context(), nil)
	require.ErrorIs(t, err, e2ee.ErrPassphraseNeeded)

	// Nowhere to keep it: it is never written on the disk.
	l.RuntimeDir = ""
	s, err = l.Open(t.Context(), answers(passphrase, &asked))
	require.NoError(t, err)
	require.ErrorIs(t, s.Unlock(), e2ee.ErrNoRuntimeDir)
	require.NoError(t, l.Lock())
}

// A store whose keychain fails is never made again: its secrets would be
// lost.
func TestKeychainFails(t *testing.T) {
	t.Parallel()
	l := location(t)
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Save("a", record{Count: 1}))
	keyring := l.Keyring

	asked := 0
	for want, failing := range map[error]*testhelpers.Keyring{
		e2ee.ErrKeyLost: {}, e2ee.ErrKeychain: {Broken: true},
	} {
		l.Keyring = failing
		_, err = l.Open(t.Context(), answers(passphrase, &asked))
		require.ErrorIs(t, err, want)
	}
	l.Keyring = nil
	_, err = l.Open(t.Context(), answers(passphrase, &asked))
	require.ErrorIs(t, err, e2ee.ErrKeychain)
	assert.Zero(t, asked)

	l.Keyring = keyring
	s, err = l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Load("a", &record{}))
}

func TestDestroy(t *testing.T) {
	t.Parallel()
	l := location(t)
	s, err := l.Open(t.Context(), nil)
	require.NoError(t, err)
	require.NoError(t, s.Save("a", record{Count: 1}))
	require.NoError(t, l.Destroy(t.Context()))
	for path := range files(t, l.ConfigDir) {
		assert.Equal(t, "lock", filepath.Base(path))
	}
	s, err = l.Open(t.Context(), nil)
	require.NoError(t, err, "a new one is made")
	require.ErrorIs(t, s.Load("a", &record{}), e2ee.ErrNoRecord)
}

// Two config folders of a user share a keychain: the second store must not
// take the place of the first one's key.
func TestTwoFoldersOneKeychain(t *testing.T) {
	t.Parallel()
	first := location(t)
	second := first
	second.ConfigDir = t.TempDir()
	for _, l := range []e2ee.Location{first, second} {
		s, err := l.Open(t.Context(), nil)
		require.NoError(t, err)
		require.NoError(t, s.Save("r", record{Count: 1}))
	}
	require.NoError(t, second.Destroy(t.Context()))
	s, err := first.Open(t.Context(), nil)
	require.NoError(t, err)
	var r record
	require.NoError(t, s.Load("r", &r))
	assert.Equal(t, 1, r.Count)
}
