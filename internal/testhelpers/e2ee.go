package testhelpers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
)

// E2EE is the end-to-end encryption routes of a fake instance, for its
// only user: it keeps what bp sends, as the server does. Read and change it
// between two runs of bp.
type E2EE struct {
	Identity *api.E2eeIdentityOutput
	// Packages are the one-time key packages left, and LastResort the last
	// resort ones, by device.
	Packages   map[uuid.UUID][][]byte
	LastResort map[uuid.UUID][]byte
	Backup     *api.E2eeBackupOutput
	Chunks     []api.E2eeBackupChunkOutput
	Withheld   []uuid.UUID
	// Restored are the devices restored from the backup.
	Restored []uuid.UUID
	// Links are the links asked for, and Payloads their answers.
	Links    map[uuid.UUID]*api.E2eeLinkOutput
	Payloads map[uuid.UUID][]byte
	// Approve, when set, answers a link as soon as it is asked for.
	Approve func(link uuid.UUID, publicKey []byte) []byte
	// Peers are the identities of the other users.
	Peers         map[uuid.UUID]*api.E2eeIdentityOutput
	Verifications []api.E2eeVerificationOutput
	// MinEntropy is the policy of the master password.
	MinEntropy int64
	// Refuse makes the routes it names ("POST /e2ee/devices") fail.
	Refuse map[string]bool

	versions, backups int64
	clock             time.Time
}

// E2EE adds the encryption routes to the instance.
func (in *Instance) E2EE() *E2EE {
	e := &E2EE{
		Packages: map[uuid.UUID][][]byte{}, LastResort: map[uuid.UUID][]byte{},
		Links: map[uuid.UUID]*api.E2eeLinkOutput{}, Payloads: map[uuid.UUID][]byte{},
		Peers: map[uuid.UUID]*api.E2eeIdentityOutput{}, Refuse: map[string]bool{}, MinEntropy: 75,
		clock: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
	}
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /e2ee/identity":                   e.getIdentity,
		"PUT /e2ee/identity":                   e.putIdentity,
		"POST /e2ee/devices":                   e.postDevice,
		"DELETE /e2ee/devices/{id}":            e.deleteDevice,
		"GET /e2ee/devices/{id}/key-packages":  e.getPackages,
		"POST /e2ee/devices/{id}/key-packages": e.postPackages,
		"POST /e2ee/links":                     e.postLink,
		"GET /e2ee/links/{id}":                 e.getLink,
		"PUT /e2ee/links/{id}":                 e.putLink,
		"POST /e2ee/links/{id}/consume":        e.consumeLink,
		"GET /e2ee/backup":                     e.getBackup,
		"PUT /e2ee/backup":                     e.putBackup,
		"PATCH /e2ee/backup":                   e.patchBackup,
		"DELETE /e2ee/backup":                  e.deleteBackup,
		"GET /e2ee/backup/policy":              e.getPolicy,
		"GET /e2ee/backup/chunks":              e.getChunks,
		"POST /e2ee/backup/chunks":             e.postChunk,
		"POST /e2ee/backup/restored":           e.postRestored,
		"GET /e2ee/users/{user}/identity":      e.getPeer,
		"GET /e2ee/verifications":              e.getVerifications,
		"PUT /e2ee/verifications/{user}":       e.putVerification,
		"DELETE /e2ee/verifications/{user}":    e.deleteVerification,
	} {
		in.Handle(pattern, func(w http.ResponseWriter, r *http.Request) {
			if e.Refuse[pattern] {
				writeError(w, http.StatusInternalServerError, "InternalServerError")
				return
			}
			h(w, r)
		})
	}
	return e
}

func (e *E2EE) getIdentity(w http.ResponseWriter, _ *http.Request) { answer(w, e.Identity) }

func (e *E2EE) putIdentity(w http.ResponseWriter, r *http.Request) {
	in := input[api.E2eePutIdentityInput](r)
	if e.Identity == nil || !bytes.Equal(e.Identity.SigningKey, in.SigningKey) {
		e.versions++
		e.Identity = &api.E2eeIdentityOutput{
			SigningKey: in.SigningKey, Version: e.versions, ChangedAt: e.now(),
			User: uuid.MustParse(UserID), Devices: []api.E2eeDeviceOutput{},
		}
	}
	answer(w, e.Identity)
}

func (e *E2EE) postDevice(w http.ResponseWriter, r *http.Request) {
	in := input[api.E2eePostDeviceInput](r)
	if e.Identity == nil {
		writeError(w, http.StatusConflict, "Conflict")
		return
	}
	d := api.E2eeDeviceOutput{
		Id: uuid.New(), Name: in.Name, Credential: in.Credential, Signature: in.Signature,
		CreatedAt: e.now(), IdentityVersion: e.Identity.Version, User: e.Identity.User,
	}
	e.Identity.Devices = append(e.Identity.Devices, d)
	writeJSON(w, http.StatusCreated, d)
}

func (e *E2EE) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	e.Identity.Devices = slices.DeleteFunc(e.Identity.Devices,
		func(d api.E2eeDeviceOutput) bool { return d.Id == id })
	w.WriteHeader(http.StatusNoContent)
}

func (e *E2EE) getPackages(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, api.E2eeKeyPackagesCountOutput{Count: int64(len(e.Packages[pathID(r, "id")]))})
}

func (e *E2EE) postPackages(w http.ResponseWriter, r *http.Request) {
	id, in := pathID(r, "id"), input[api.E2eePostKeyPackagesInput](r)
	if in.KeyPackages != nil {
		e.Packages[id] = append(e.Packages[id], *in.KeyPackages...)
	}
	if in.LastResort != nil {
		e.LastResort[id] = *in.LastResort
	}
	e.getPackages(w, r)
}

func (e *E2EE) postLink(w http.ResponseWriter, r *http.Request) {
	link := &api.E2eeLinkOutput{
		Id: uuid.New(), PublicKey: input[api.E2eePostLinkInput](r).PublicKey, ExpiresAt: e.now().Add(10 * time.Minute),
	}
	e.Links[link.Id] = link
	if e.Approve != nil {
		e.Payloads[link.Id], link.Answered = e.Approve(link.Id, link.PublicKey), true
	}
	writeJSON(w, http.StatusCreated, link)
}

func (e *E2EE) getLink(w http.ResponseWriter, r *http.Request) { answer(w, e.Links[pathID(r, "id")]) }

func (e *E2EE) putLink(w http.ResponseWriter, r *http.Request) {
	link := e.Links[pathID(r, "id")]
	if link == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	e.Payloads[link.Id], link.Answered = input[api.E2eePutLinkInput](r).Payload, true
	w.WriteHeader(http.StatusNoContent)
}

func (e *E2EE) consumeLink(w http.ResponseWriter, r *http.Request) {
	id := pathID(r, "id")
	payload, ok := e.Payloads[id]
	if !ok {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	delete(e.Payloads, id)
	delete(e.Links, id)
	writeJSON(w, http.StatusOK, api.E2eePayloadOutput{Payload: payload})
}

func (e *E2EE) getBackup(w http.ResponseWriter, _ *http.Request) { answer(w, e.Backup) }

func (e *E2EE) putBackup(w http.ResponseWriter, r *http.Request) {
	in := input[api.E2eePutBackupInput](r)
	e.backups++
	e.Chunks = nil
	e.Backup = &api.E2eeBackupOutput{
		PasswordMethod: string(in.PasswordMethod), PasswordParams: in.PasswordParams, PasswordWrap: in.PasswordWrap,
		RecoveryWrap: in.RecoveryWrap, Version: e.backups, CreatedAt: e.now(), UpdatedAt: e.now(),
	}
	answer(w, e.Backup)
}

func (e *E2EE) patchBackup(w http.ResponseWriter, r *http.Request) {
	in := input[api.E2eePatchBackupInput](r)
	if e.Backup == nil || int64(in.Version) != e.Backup.Version {
		writeError(w, http.StatusConflict, "Conflict")
		return
	}
	e.Backup.PasswordParams, e.Backup.PasswordWrap = in.PasswordParams, in.PasswordWrap
	answer(w, e.Backup)
}

func (e *E2EE) deleteBackup(w http.ResponseWriter, _ *http.Request) {
	e.Backup, e.Chunks = nil, nil
	w.WriteHeader(http.StatusNoContent)
}

func (e *E2EE) getPolicy(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.E2eePasswordPolicyOutput{MinEntropyBits: e.MinEntropy})
}

func (e *E2EE) getChunks(w http.ResponseWriter, r *http.Request) {
	list := []api.E2eeBackupChunkOutput{}
	after, reached := r.URL.Query().Get("after"), r.URL.Query().Get("after") == ""
	for _, c := range e.Chunks {
		if reached && (c.Workspace == nil || !slices.Contains(e.Withheld, *c.Workspace)) && len(list) < 100 {
			list = append(list, c)
		}
		reached = reached || c.Id.String() == after
	}
	writeJSON(w, http.StatusOK, api.E2eeBackupChunksOutput{List: list, Withheld: &e.Withheld})
}

func (e *E2EE) postChunk(w http.ResponseWriter, r *http.Request) {
	in := input[api.E2eePostBackupChunkInput](r)
	if e.Backup == nil || int64(in.Version) != e.Backup.Version {
		writeError(w, http.StatusConflict, "Conflict")
		return
	}
	c := api.E2eeBackupChunkOutput{Id: uuid.New(), Chunk: in.Chunk, Workspace: in.Workspace, CreatedAt: e.now()}
	e.Chunks = append(e.Chunks, c)
	writeJSON(w, http.StatusCreated, c)
}

func (e *E2EE) postRestored(w http.ResponseWriter, r *http.Request) {
	e.Restored = append(e.Restored, input[api.E2eePostRestoredInput](r).Device)
	w.WriteHeader(http.StatusNoContent)
}

func (e *E2EE) getPeer(w http.ResponseWriter, r *http.Request) { answer(w, e.Peers[pathID(r, "user")]) }

func (e *E2EE) getVerifications(w http.ResponseWriter, _ *http.Request) {
	list := append([]api.E2eeVerificationOutput{}, e.Verifications...)
	writeJSON(w, http.StatusOK, api.E2eeVerificationsOutput{List: list})
}

func (e *E2EE) putVerification(w http.ResponseWriter, r *http.Request) {
	e.Verifications = append(e.Verifications, api.E2eeVerificationOutput{
		Peer: pathID(
			r,
			"user",
		),
		VerifiedAt:      e.now(),
		IdentityVersion: int64(input[api.E2eePutVerificationInput](r).Version),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (e *E2EE) deleteVerification(w http.ResponseWriter, r *http.Request) {
	user := pathID(r, "user")
	e.Verifications = slices.DeleteFunc(e.Verifications,
		func(v api.E2eeVerificationOutput) bool { return v.Peer == user })
	w.WriteHeader(http.StatusNoContent)
}

// now is a time that goes on by a minute each time.
func (e *E2EE) now() time.Time {
	e.clock = e.clock.Add(time.Minute)
	return e.clock
}

// answer answers v, or a 404 when it is nil.
func answer[T any](w http.ResponseWriter, v *T) {
	if v == nil {
		writeError(w, http.StatusNotFound, "NotFound")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// input is the JSON body of r, empty when it is not one.
func input[T any](r *http.Request) T {
	var v T
	_ = json.NewDecoder(r.Body).Decode(&v)
	return v
}

func pathID(r *http.Request, name string) uuid.UUID {
	id, _ := uuid.Parse(r.PathValue(name))
	return id
}
