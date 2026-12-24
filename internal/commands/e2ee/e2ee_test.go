package e2ee_test

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"busypeople.tech/server/pkg/api"
	mls "busypeople.tech/server/pkg/e2ee"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/e2ee"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	master  = "four words nobody guesses"
	another = "another four words, longer"
)

var user = uuid.MustParse(testhelpers.UserID)

// signedIn is bp on an instance with encryption.
func signedIn(t *testing.T) (*testhelpers.SignedIn, *testhelpers.E2EE) {
	t.Helper()
	f := testhelpers.SignIn(t, e2ee.Command)
	f.Answer("GET /workspaces/settings", 200, map[string]any{"categories": []any{}, "list": []any{
		map[string]any{"key": "chats.private.enabled", "value": "true"},
		map[string]any{"key": "chats.private.recovery_enabled", "value": "false"},
		map[string]any{"key": "chats.private.master_password_min_entropy_bits", "value": "75"},
	}})
	f.Answer("GET /chats/", 200, map[string]any{"list": []any{}})
	return f, f.Instance.E2EE()
}

// ok runs bp e2ee, which must work, and returns its stdout and stderr.
func ok(t *testing.T, f *testhelpers.SignedIn, stdin string, args ...string) (string, string) {
	t.Helper()
	f.Sys.Stdin = stdin
	code, stdout, stderr := f.Run(t, append([]string{"e2ee"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout, stderr
}

// fails runs bp e2ee, which must fail with code, and returns its stderr.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, stdin string, args ...string) string {
	t.Helper()
	f.Sys.Stdin = stdin
	got, _, stderr := f.Run(t, append([]string{"e2ee"}, args...)...)
	require.Equal(t, code, got, stderr)
	return stderr
}

// setUp makes f the first device, laptop, and returns the recovery key.
func setUp(t *testing.T, f *testhelpers.SignedIn) string {
	t.Helper()
	stdout, _ := ok(t, f, master+"\n", "setup", "--name", "laptop", "--stdin")
	return strings.TrimSpace(stdout)
}

// status is bp e2ee status --json.
func status(t *testing.T, f *testhelpers.SignedIn) map[string]any {
	t.Helper()
	stdout, _ := ok(t, f, "", "status", "--json")
	var s map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &s))
	return s
}

// epochsChunk adds to the backup the read key of an epoch of a chat, as
// another device would.
func epochsChunk(t *testing.T, server *testhelpers.E2EE, chat, workspace uuid.UUID) {
	t.Helper()
	text, err := json.Marshal([]any{mls.EpochsEntry{
		T: "epochs", Chat: chat.String(), Epochs: map[string]mls.BackupEpoch{"3": {}},
	}})
	require.NoError(t, err)
	chunk, err := mls.SealChunk(backupKey(t, server, master), text)
	require.NoError(t, err)
	server.Chunks = append(
		server.Chunks,
		api.E2eeBackupChunkOutput{Id: uuid.New(), Chunk: chunk, Workspace: &workspace},
	)
}

// backupKey opens the key of the backup with password, as the apps do.
func backupKey(t *testing.T, server *testhelpers.E2EE, password string) []byte {
	t.Helper()
	params, err := mls.ParsePasswordParams(server.Backup.PasswordParams)
	require.NoError(t, err)
	key, err := mls.OpenChunk(mls.PasswordKey(password, params), server.Backup.PasswordWrap)
	require.NoError(t, err)
	return key
}

// entries are those of the backup, by type.
func entries(t *testing.T, server *testhelpers.E2EE, password string) map[string][]map[string]any {
	t.Helper()
	key, found := backupKey(t, server, password), map[string][]map[string]any{}
	for _, c := range server.Chunks {
		text, err := mls.OpenChunk(key, c.Chunk)
		require.NoError(t, err)
		var list []map[string]any
		require.NoError(t, json.Unmarshal(text, &list))
		for _, e := range list {
			kind := fmt.Sprint(e["t"])
			found[kind] = append(found[kind], e)
		}
	}
	return found
}

func TestSetup(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	assert.Equal(t, "none", status(t, f)["state"])
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "setup"), "--stdin")
	assert.Contains(t, fails(t, f, exitcode.Usage, "short\n", "setup", "--stdin"), "too easy")
	server.MinEntropy = 0
	assert.Contains(t, fails(t, f, exitcode.Usage, "Password1\n", "setup", "--stdin"), "most common")
	server.MinEntropy = 75
	assert.Nil(t, server.Identity, "nothing is made without a master password")

	recovery := setUp(t, f)
	_, err := mls.ParseRecoveryText(recovery)
	require.NoError(t, err)
	require.Len(t, server.Identity.Devices, 1)
	d := server.Identity.Devices[0]
	assert.Equal(t, "laptop", d.Name)
	_, err = mls.VerifyCredential(server.Identity.SigningKey, user, d.Credential, d.Signature)
	require.NoError(t, err)
	assert.Len(t, server.Packages[d.Id], 100)
	assert.NotEmpty(t, server.LastResort[d.Id])
	assert.Len(t, entries(t, server, master)["identity"], 1)

	s := status(t, f)
	assert.Equal(t, "ready", s["state"])
	assert.Equal(t, "keychain", s["protection"])
	assert.Equal(t, true, s["backup"].(map[string]any)["here"])
	assert.Equal(t, map[string]any{
		"private_chats": true, "recovery": false, "master_password_min_entropy_bits": 75.0,
	}, s["policy"])
	stdout, _ := ok(t, f, "", "status")
	assert.Contains(t, stdout, "one of my devices: laptop")
	assert.Contains(t, fails(t, f, exitcode.Conflict, master, "setup", "--stdin"), "already")
	assert.Contains(t, fails(t, f.OtherMachine(t), exitcode.Conflict, master, "setup", "--stdin"), "bp e2ee link")
}

// A setup stopped halfway goes on where it was: the identity stays.
func TestSetupInterrupted(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	server.Refuse["POST /e2ee/devices"] = true
	fails(t, f, exitcode.Failure, master, "setup", "--stdin", "--name", "laptop")
	require.NotNil(t, server.Identity)
	key := server.Identity.SigningKey
	assert.Equal(t, "revoked", status(t, f)["state"])
	server.Refuse = map[string]bool{}
	setUp(t, f)
	assert.Equal(t, key, server.Identity.SigningKey)
	assert.Equal(t, int64(1), server.Identity.Version)
	assert.Len(t, server.Identity.Devices, 1)
}

// The new device, against what the apps send.
func TestLink(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	assert.Contains(t, fails(t, f, exitcode.NotFound, "", "link"), "bp e2ee setup")
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	server.Identity = &api.E2eeIdentityOutput{SigningKey: public, Version: 4, User: user}
	send := func(seed []byte) {
		server.Approve = func(_ uuid.UUID, publicKey []byte) []byte {
			key, errKey := ecdh.X25519().NewPublicKey(publicKey)
			if errKey != nil {
				return nil
			}
			sealed, errSeal := mls.SealLink(key, []byte(fmt.Sprintf(
				`{"v":1,"version":4,"secret_key":%q}`, base64.StdEncoding.EncodeToString(seed))))
			if errSeal != nil {
				return nil
			}
			return sealed
		}
	}
	// Somebody else's identity is refused, whoever sent it.
	send(make([]byte, ed25519.SeedSize))
	assert.Contains(t, fails(t, f, exitcode.Conflict, "", "link"), "not the one the server shows")
	assert.Empty(t, server.Identity.Devices)

	send(private.Seed())
	stdout, stderr := ok(t, f, "", "link", "--name", "desk", "--json")
	assert.Contains(t, stderr, "Code: ")
	assert.Regexp(t, `these digits: \d{4} \d{4} \d{4}`, stderr)
	assert.Contains(t, stdout, `"desk"`)
	assert.Equal(t, "ready", status(t, f)["state"])
	assert.Contains(t, fails(t, f, exitcode.Conflict, "", "link"), "already")
}

// The device there is, against what the apps read.
func TestApprove(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	setUp(t, f)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	// As the server makes it: the code never starts with a - then.
	id, err := uuid.NewV7()
	require.NoError(t, err)
	link := &api.E2eeLinkOutput{Id: id, PublicKey: key.PublicKey().Bytes()}
	server.Links[link.Id] = link
	code := mls.LinkCode(link.Id, key.PublicKey())

	assert.Contains(t, fails(t, f, exitcode.Usage, "", "approve", "nonsense", "--yes"), "not the code")
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "approve", code), "--yes")
	assert.Empty(t, server.Payloads)
	assert.Contains(
		t,
		fails(t, f.OtherMachine(t), exitcode.Conflict, "", "approve", code, "--yes"),
		"not one of my devices",
	)
	ok(t, f, "", "approve", code, "--yes")
	text, err := mls.OpenLink(key, server.Payloads[link.Id])
	require.NoError(t, err)
	var sent struct {
		SecretKey []byte `json:"secret_key"`
		Version   int64  `json:"version"`
		Backup    struct {
			Key     []byte `json:"key"`
			Version int64  `json:"version"`
		} `json:"backup"`
	}
	require.NoError(t, json.Unmarshal(text, &sent))
	assert.Equal(t, server.Identity.SigningKey, []byte(ed25519.NewKeyFromSeed(sent.SecretKey)[ed25519.SeedSize:]))
	assert.Equal(t, int64(1), sent.Version)
	assert.Equal(t, backupKey(t, server, master), sent.Backup.Key)
	assert.Equal(t, server.Backup.Version, sent.Backup.Version)
	assert.Contains(t, fails(t, f, exitcode.NotFound, "", "approve", code, "--yes"), "was used")

	// A server that shows another key gets nothing.
	other, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	link.Answered, link.PublicKey = false, other.PublicKey().Bytes()
	delete(server.Payloads, link.Id)
	assert.Contains(t, fails(t, f, exitcode.Conflict, "", "approve", code, "--yes"), "another key")
	assert.Empty(t, server.Payloads)
}

func TestRestore(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	recovery := setUp(t, f)
	chat, workspace := uuid.New(), uuid.New()
	epochsChunk(t, server, chat, workspace)

	desk := f.OtherMachine(t)
	assert.Contains(t, fails(t, desk, exitcode.Unauthenticated, another, "restore", "--stdin"), "doesn't open")
	assert.Contains(
		t,
		fails(t, desk, exitcode.Usage, "nonsense", "restore", "--recovery-key", "--stdin"),
		"not a recovery key",
	)
	assert.Equal(t, "elsewhere", status(t, desk)["state"])
	ok(t, desk, master+"\n", "restore", "--stdin", "--name", "desk")
	assert.Len(t, server.Identity.Devices, 2)
	assert.Equal(t, []uuid.UUID{server.Identity.Devices[1].Id}, server.Restored)
	assert.Equal(t, "ready", status(t, desk)["state"])

	server.Withheld = []uuid.UUID{workspace}
	phone := f.OtherMachine(t)
	_, stderr := ok(t, phone, recovery+"\n", "restore", "--recovery-key", "--stdin", "--name", "phone")
	assert.Contains(t, stderr, "1 workspace doesn't let")
	// Its new recovery key would lose what is withheld.
	assert.Contains(t, fails(t, phone, exitcode.Forbidden, master, "backup", "recovery-key", "--stdin"), "would lose")

	// What the backup held goes to the next one.
	server.Withheld = nil
	fails(t, desk, exitcode.Unauthenticated, another, "backup", "recovery-key", "--stdin")
	stdout, _ := ok(t, desk, master, "backup", "recovery-key", "--stdin")
	assert.NotEqual(t, recovery, strings.TrimSpace(stdout))
	assert.Equal(t, int64(2), server.Backup.Version)
	found := entries(t, server, master)
	assert.Len(t, found["identity"], 1)
	require.Len(t, found["epochs"], 1)
	assert.Equal(t, chat.String(), found["epochs"][0]["chat"])
	assert.Equal(t, workspace, *server.Chunks[1].Workspace)

	// The first machine has the key of the former backup only.
	assert.Equal(t, false, status(t, f)["backup"].(map[string]any)["here"])
	_, stderr = ok(t, f, "", "sync")
	assert.Contains(t, stderr, "bp e2ee restore")
	ok(t, f, strings.TrimSpace(stdout), "restore", "--recovery-key", "--stdin")
	assert.Equal(t, true, status(t, f)["backup"].(map[string]any)["here"])
	assert.Len(t, server.Identity.Devices, 3, "it was one already")
}

func TestBackup(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	ok(t, f, "", "setup", "--no-backup", "--name", "laptop")
	assert.Nil(t, server.Backup)
	assert.Contains(t, fails(t, f, exitcode.NotFound, "", "backup", "status"), "bp e2ee backup setup")
	ok(t, f, master, "backup", "setup", "--stdin")
	fails(t, f, exitcode.Conflict, master, "backup", "setup", "--stdin")
	stdout, _ := ok(t, f, "", "backup", "st")
	assert.Contains(t, stdout, "2026-12-20")

	ok(t, f, another, "backup", "password", "--stdin")
	assert.Len(t, entries(t, server, another)["identity"], 1)
	fails(t, f.OtherMachine(t), exitcode.Unauthenticated, master, "restore", "--stdin")
	fails(t, f, exitcode.Usage, "", "backup", "rm")
	ok(t, f, "", "backup", "rm", "--yes")
	assert.Nil(t, server.Backup)
}

func TestSync(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	setUp(t, f)
	id := server.Identity.Devices[0].Id
	stdout, _ := ok(t, f, "", "sync", "--json")
	assert.JSONEq(t, `{"key_packages": 0, "read_keys": 0, "private_chats": 0.0, "waiting": 0.0}`, stdout)
	server.Packages[id] = server.Packages[id][:12]
	last := server.LastResort[id]
	stdout, _ = ok(t, f, "", "sync", "--json")
	assert.JSONEq(t, `{"key_packages": 88, "read_keys": 0, "private_chats": 0.0, "waiting": 0.0}`, stdout)
	assert.Len(t, server.Packages[id], 100)
	assert.Equal(t, last, server.LastResort[id])
}

func TestDevices(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	setUp(t, f)
	desk := f.OtherMachine(t)
	ok(t, desk, master, "restore", "--stdin", "--name", "desk")
	// The server slips one in.
	server.Identity.Devices = append(server.Identity.Devices, api.E2eeDeviceOutput{Id: uuid.New(), Name: "spy"})
	stdout, _ := ok(t, f, "", "devices", "ls")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 4)
	assert.Contains(t, lines[1], "this machine")
	assert.Contains(t, lines[3], "ignored")

	fails(t, f, exitcode.NotFound, "", "dev", "rm", "phone", "--yes")
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "dev", "rm", "desk"), "--yes")
	ok(t, f, "", "dev", "rm", "Desk", "--yes")
	assert.Equal(t, "revoked", status(t, desk)["state"])
	assert.Contains(t, fails(t, desk, exitcode.Conflict, "", "sync"), "not one of my devices")
	// It still has the key of the identity: it comes back with setup.
	ok(t, desk, "", "setup", "--name", "desk again")
	assert.Equal(t, "ready", status(t, desk)["state"])
}

func TestReset(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	setUp(t, f)
	former := server.Identity.SigningKey
	desk := f.OtherMachine(t)
	assert.Contains(t, fails(t, desk, exitcode.Usage, "", "reset"), "--yes")
	_, stderr := ok(t, desk, "", "reset", "--yes", "--name", "desk")
	assert.Contains(t, stderr, "former identity")
	assert.NotEqual(t, former, server.Identity.SigningKey)
	assert.Equal(t, int64(2), server.Identity.Version)
	require.Len(t, server.Identity.Devices, 1)
	assert.Equal(t, "elsewhere", status(t, f)["state"])

	// With the master password, the backup takes the new identity.
	ok(t, desk, master, "restore", "--stdin")
	ok(t, desk, "", "sync")
	assert.Len(t, entries(t, server, master)["identity"], 2)
	ok(t, f, master, "restore", "--stdin", "--name", "laptop")
	assert.Len(t, server.Identity.Devices, 2)
}

func TestVerify(t *testing.T) {
	t.Parallel()
	f, server := signedIn(t)
	setUp(t, f)
	bob := uuid.MustParse(testhelpers.BobID)
	assert.Contains(t, fails(t, f, exitcode.NotFound, "", "verify", testhelpers.BobID), "not set encryption up")
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	server.Peers[bob] = &api.E2eeIdentityOutput{User: bob, SigningKey: public, Version: 3}
	code := mls.SafetyCode(bob, public, user, server.Identity.SigningKey)

	// --yes marks nobody: it would mark a code nobody compared.
	stdout, _ := ok(t, f, "", "verify", testhelpers.BobID, "--yes", "--json")
	var shown struct {
		Code     string `json:"code"`
		Verified bool   `json:"verified"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &shown))
	assert.Equal(t, code, strings.ReplaceAll(shown.Code, " ", ""))
	assert.False(t, shown.Verified)
	assert.Empty(t, server.Verifications)

	fails(t, f, exitcode.Conflict, "", "verify", testhelpers.BobID, "--code", "12345")
	assert.Empty(t, server.Verifications)
	_, stderr := ok(t, f, "", "verify", "bob@example.com", "--code", shown.Code)
	assert.Contains(t, stderr, "Bob")
	require.Len(t, server.Verifications, 1)
	assert.Equal(t, int64(3), server.Verifications[0].IdentityVersion)
	server.Verifications[0].Changed = true
	stdout, _ = ok(t, f, "", "ver")
	assert.Contains(t, stdout, "verify again")
	assert.InDelta(t, 1, status(t, f)["changed"], 0)
	ok(t, f, "", "unverify", testhelpers.BobID)
	assert.Empty(t, server.Verifications)
	fails(t, f, exitcode.Usage, "", "verify", "me")
}

// Without a keychain, a passphrase protects the keys.
func TestLock(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	fails(t, f, exitcode.Conflict, "", "lock")
	desk := f.OtherMachine(t)
	setUp(t, f)
	assert.Contains(t, fails(t, f, exitcode.Failure, "", "lock"), "keychain")

	desk.Sys.Keyring.(*testhelpers.Keyring).Broken = true
	desk.Env["XDG_RUNTIME_DIR"] = t.TempDir()
	assert.Contains(t, fails(t, desk, exitcode.Usage, master, "restore", "--stdin"), app.EnvPassphrase)
	desk.Env[app.EnvPassphrase] = "correct horse battery"
	ok(t, desk, master, "restore", "--stdin", "--name", "desk")
	ok(t, desk, "", "unlock")
	delete(desk.Env, app.EnvPassphrase)
	assert.Equal(t, "ready", status(t, desk)["state"])
	ok(t, desk, "", "lock")
	assert.Equal(t, "locked", status(t, desk)["state"])
	assert.Contains(t, fails(t, desk, exitcode.Usage, "", "sync"), app.EnvPassphrase)
}
