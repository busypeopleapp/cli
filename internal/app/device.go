package app

import (
	"strings"

	"github.com/urfave/cli/v3"
)

// NoDevice is the --device-name that sends none.
const NoDevice = "none"

// deviceName is the name of this machine that the instance keeps with a
// session: --device-name (BP_DEVICE_NAME), else the device-name preference,
// else the machine's host name, without its domain. Empty when it is
// [NoDevice], or an empty --device-name.
func (st *State) deviceName(cmd *cli.Command) string {
	name := strings.TrimSpace(st.Config.DeviceName)
	if cmd.IsSet(flagDeviceName) {
		name = strings.TrimSpace(cmd.String(flagDeviceName))
	} else if name == "" && st.hostname != nil {
		if host, err := st.hostname(); err == nil {
			name, _, _ = strings.Cut(host, ".")
		}
	}
	if name == NoDevice {
		return ""
	}
	return name
}
