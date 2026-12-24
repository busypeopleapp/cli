package e2ee

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/e2ee"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
)

// locked is the state of a machine whose keys need their passphrase.
const locked = "locked"

// status is where the encryption of the user stands.
type status struct {
	// State is none, elsewhere, revoked, ready or locked.
	State           string   `json:"state"`
	Device          *device  `json:"device"`
	IdentityVersion int64    `json:"identity_version,omitempty"`
	Devices         []listed `json:"devices"`
	Backup          *backup  `json:"backup"`
	// Verified are the people verified, Changed those to verify again.
	Verified int `json:"verified"`
	Changed  int `json:"changed"`
	// Protection is what protects the keys of this machine: keychain or
	// passphrase, empty without keys.
	Protection string `json:"protection"`
	// Policy is the workspace's, null when it can't be read.
	Policy *private.Policy `json:"policy"`
}

// synced is what bp e2ee sync did.
type synced struct {
	KeyPackages int `json:"key_packages"`
	ReadKeys    int `json:"read_keys"`
	// Chats are the private chats this machine writes to, Waiting those
	// where another device has to let it in first.
	Chats   int `json:"private_chats"`
	Waiting int `json:"waiting"`
}

func statusCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "status",
		Aliases: []string{"st"},
		Usage:   loc.Get("Show this machine, my identity and devices, the key backup and what the workspace allows"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			s, err := readStatus(ctx, st)
			if err != nil {
				return err
			}
			return st.Printer.Object(s, s.fields(st))
		},
	}
}

func syncCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name: "sync",
		Usage: loc.Get(
			"Bring this machine up to date: its private chats, what others need to write to it, and the key backup",
		),
		Description: loc.Get(
			"This machine joins the private chats where another device let it in, and lets in the devices their members added. The commands on a private chat do it for that chat, and bp chat for all of them while it is open.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := openReady(ctx, st)
			if err != nil {
				return err
			}
			var s synced
			if s.KeyPackages, err = o.d.TopUp(ctx); err != nil {
				return o.explain(err)
			}
			if err = o.follow(ctx, &s); err != nil {
				return err
			}
			s.ReadKeys, err = o.d.BackUp(ctx)
			if errors.Is(err, e2ee.ErrNoBackup) || errors.Is(err, e2ee.ErrBackupLocked) {
				err = st.Printer.Notice(o.explain(err).Error())
			}
			if err != nil {
				return o.explain(err)
			}
			if s.Waiting > 0 {
				if err = st.Printer.Notice(loc.GetN(
					"%d private chat waits for another device of its members to let this machine in: an app of theirs, or of mine, has to be open.",
					"%d private chats wait for another device of their members to let this machine in: an app of theirs, or of mine, has to be open.",
					s.Waiting,
					s.Waiting,
				)); err != nil {
					return err
				}
			}
			return st.Printer.Message(s, loc.Get("this machine is up to date"))
		},
	}
}

// follow brings the encryption of the private chats of the user up to
// date, and counts them in s.
func (o *opened) follow(ctx context.Context, s *synced) error {
	chats, err := o.r.Chats(ctx, api.ChatsGetParams{WithHidden: new(true), WithArchived: new(true)})
	if err != nil {
		return err
	}
	chats = slices.DeleteFunc(chats, func(c api.ChatsChatOutput) bool { return !private.Is(&c) })
	if len(chats) == 0 {
		return nil
	}
	entries, err := o.r.Unread(ctx)
	if err != nil {
		return err
	}
	digests := make(map[uuid.UUID]string, len(entries))
	for id, e := range entries {
		if e.Devices != nil {
			digests[id] = *e.Devices
		}
	}
	groups := &e2ee.Groups{Device: o.d, Workspace: o.r.Workspace()}
	if err = groups.SyncAll(ctx, chats, digests); err != nil {
		return o.explain(err)
	}
	for i := range chats {
		kept, errKept := groups.Chat(chats[i].Id)
		if errKept != nil {
			return errKept
		}
		if len(kept.State) > 0 {
			s.Chats++
		} else {
			s.Waiting++
		}
	}
	return nil
}

func lockCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "lock",
		Usage:       loc.Get("Forget the passphrase of this machine's keys, given to bp e2ee unlock"),
		Description: loc.Get("Only on a system without a keychain, where a passphrase protects them."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openPassphrase(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = o.at.Lock(); err != nil {
				return err
			}
			return st.Printer.Message(nil, loc.Get("locked"))
		},
	}
}

func unlockCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "unlock",
		Usage:       loc.Get("Ask for the passphrase of this machine's keys once, until I sign out of the system"),
		Description: loc.Get("Only on a system without a keychain, where a passphrase protects them."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openPassphrase(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = o.store(ctx); err != nil {
				return err
			}
			err = o.d.Store.Unlock()
			if errors.Is(err, e2ee.ErrNoRuntimeDir) {
				return loc.Errorf(
					"this system has no private folder in memory (XDG_RUNTIME_DIR) to keep the key in: use %s",
					app.EnvPassphrase,
				)
			}
			if err != nil {
				return err
			}
			return st.Printer.Message(nil, loc.Get("unlocked, until I sign out of the system"))
		},
	}
}

// openPassphrase locates the keys of this machine, which a passphrase must
// protect.
func openPassphrase(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, error) {
	if err := noArgs(st, cmd); err != nil {
		return nil, err
	}
	o, protection, err := locate(ctx, st)
	switch {
	case err != nil:
		return nil, err
	case protection == e2ee.NoStore:
		return nil, o.explain(e2ee.ErrNotDevice)
	case protection == e2ee.Keychain:
		return nil, st.Locale.Errorf("the system's keychain protects the keys of this machine: there is no passphrase")
	}
	return o, nil
}

func readStatus(ctx context.Context, st *app.State) (*status, error) {
	o, err := openForReading(ctx, st)
	if err != nil {
		return nil, err
	}
	protection, err := o.at.Protection()
	if err != nil {
		return nil, err
	}
	state, err := o.d.State(ctx)
	if err != nil {
		return nil, o.explain(err)
	}
	s := &status{State: string(state.Standing), Devices: o.devices(state), Protection: string(protection)}
	if state.Identity != nil {
		s.IdentityVersion = state.Identity.Version
		if o.locked(protection) {
			s.State = locked
		}
	}
	if state.Standing == e2ee.Ready {
		s.Device = &device{ID: state.ID, Name: state.Name}
	}
	if s.Backup, err = o.backup(ctx); err != nil && !errors.Is(err, e2ee.ErrNoBackup) {
		return nil, o.explain(err)
	}
	people, err := o.d.Client.E2eeVerificationsGetWithResponse(ctx)
	if err != nil {
		return nil, o.explain(err)
	}
	for _, v := range people.JSON200.List {
		if v.Changed {
			s.Changed++
		} else {
			s.Verified++
		}
	}
	s.Policy, err = o.policy(ctx)
	return s, err
}

// policy reads what the workspace allows, nil when the user may not see it.
func (o *opened) policy(ctx context.Context) (*private.Policy, error) {
	res, err := o.d.Client.WorkspacesSettingsGetWithResponse(ctx,
		&api.WorkspacesSettingsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if errors.Is(err, api.ErrForbidden) || errors.Is(err, api.ErrNotFound) {
		return nil, nil //nolint:nilnil // Not seeing it is no error.
	}
	if err != nil {
		return nil, o.explain(err)
	}
	return private.PolicyOf(res.JSON200.List), nil
}

func (s *status) fields(st *app.State) []output.Field {
	loc := st.Locale
	yes := func(b bool) string {
		if b {
			return loc.Get("yes")
		}
		return loc.Get("no")
	}
	machine := map[string]string{
		string(e2ee.NoIdentity): loc.Get("encryption is not set up: bp e2ee setup"),
		string(e2ee.Elsewhere):  loc.Get("not one of my devices: bp e2ee link, or bp e2ee restore"),
		string(e2ee.Revoked):    loc.Get("no longer one of my devices: bp e2ee setup adds it again"),
		locked:                  loc.Get("locked: bp e2ee unlock"),
	}[s.State]
	if s.Device != nil {
		machine = loc.Get("one of my devices: %s", s.Device.Name)
	}
	fields := []output.Field{{Label: loc.Get("This machine"), Value: machine}}
	switch e2ee.Protection(s.Protection) {
	case e2ee.Keychain:
		fields = append(
			fields,
			output.Field{Label: loc.Get("Its keys"), Value: loc.Get("protected by the system's keychain")},
		)
	case e2ee.Passphrase:
		fields = append(fields, output.Field{Label: loc.Get("Its keys"), Value: loc.Get("protected by a passphrase")})
	case e2ee.NoStore:
	}
	if s.IdentityVersion > 0 {
		names := make([]string, 0, len(s.Devices))
		for _, d := range s.Devices {
			if d.Trusted {
				names = append(names, d.Name)
			}
		}
		backedUp := loc.Get("none: bp e2ee backup setup")
		switch {
		case s.Backup != nil && s.Backup.Here:
			backedUp = loc.Get("kept up to date by this machine")
		case s.Backup != nil:
			backedUp = loc.Get("there is one, that this machine doesn't open")
		}
		fields = append(fields,
			output.Field{Label: loc.Get("Version of my identity"), Value: strconv.FormatInt(s.IdentityVersion, 10)},
			output.Field{Label: loc.Get("My devices"), Value: strings.Join(names, ", ")},
			output.Field{Label: loc.Get("Key backup"), Value: backedUp},
			output.Field{Label: loc.Get("People verified"), Value: strconv.Itoa(s.Verified)},
			output.Field{Label: loc.Get("To verify again"), Value: strconv.Itoa(s.Changed)},
		)
	}
	if s.Policy != nil {
		fields = append(fields,
			output.Field{Label: loc.Get("Private chats in the workspace"), Value: yes(s.Policy.PrivateChats)},
			output.Field{Label: loc.Get("Restored from the backup"), Value: yes(s.Policy.Recovery)},
		)
	}
	return fields
}
