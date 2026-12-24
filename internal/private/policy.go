package private

import (
	"strconv"

	"busypeople.tech/server/pkg/api"
)

// The settings of a workspace about its private chats.
const (
	SettingEnabled    = "chats.private.enabled"
	SettingRecovery   = "chats.private.recovery_enabled"
	SettingMinEntropy = "chats.private.master_password_min_entropy_bits"
)

// Policy is what a workspace says of its private chats.
type Policy struct {
	// PrivateChats is whether there are any: turned off, those there are
	// wait for it to be turned on again.
	PrivateChats bool `json:"private_chats"`
	// Recovery is whether they are restored from the key backup, without
	// another device.
	Recovery bool `json:"recovery"`
	// MinEntropy is how strong the master password of the key backups must
	// be, in bits.
	MinEntropy int `json:"master_password_min_entropy_bits"`
}

// PolicyOf reads the policy among the settings of a workspace.
func PolicyOf(settings []api.WorkspacesWorkspaceSettingOutput) *Policy {
	p := &Policy{}
	for i := range settings {
		s := &settings[i]
		switch s.Key {
		case SettingEnabled:
			p.PrivateChats = s.Value == strconv.FormatBool(true)
		case SettingRecovery:
			p.Recovery = s.Value == strconv.FormatBool(true)
		case SettingMinEntropy:
			p.MinEntropy, _ = strconv.Atoi(s.Value)
		}
	}
	return p
}
