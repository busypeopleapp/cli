package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestDeviceName(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		host, env, preference string
		args                  []string
		want                  string
	}{
		"the host name, without its domain": {host: "laptop.local", want: "laptop"},
		"no host name":                      {},
		"the preference":                    {host: "laptop", preference: "Ada’s laptop", want: "Ada’s laptop"},
		"the environment":                   {host: "laptop", preference: "mine", env: "CI", want: "CI"},
		"the flag":                          {env: "CI", args: []string{"--device-name", " Desk "}, want: "Desk"},
		"none, by an empty flag":            {host: "laptop", args: []string{"--device-name", ""}},
		"none, by the preference":           {host: "laptop", preference: "none"},
		"none, by the environment":          {host: "laptop", preference: "mine", env: "none"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if tc.preference != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, config.FileName),
					[]byte(`device-name = "`+tc.preference+`"`), 0o600))
			}
			got := "not run"
			command := func(st *app.State) *cli.Command {
				return &cli.Command{Name: "name", Action: func(context.Context, *cli.Command) error {
					got = st.DeviceName
					return nil
				}}
			}
			code, _, stderr := testhelpers.Run(t,
				map[string]string{"BP_CONFIG_DIR": dir, "HOSTNAME": tc.host, "BP_DEVICE_NAME": tc.env},
				[]app.CommandFunc{command}, append(tc.args, "name")...)
			require.Equal(t, exitcode.OK, code, stderr)
			assert.Equal(t, tc.want, got)
		})
	}
}
