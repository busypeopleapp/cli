package app

import (
	"context"
	"runtime"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/version"
)

// VersionInfo is the output of bp version.
type VersionInfo struct {
	Version string `json:"version"`
	Build   string `json:"build,omitempty"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

func versionCommand(st *State) *cli.Command {
	return Lenient(&cli.Command{
		Name:  "version",
		Usage: st.Locale.Get("Print the version of bp"),
		Action: func(context.Context, *cli.Command) error {
			return printVersion(st)
		},
	})
}

func printVersion(st *State) error {
	info := VersionInfo{
		Version: version.Semver(),
		Build:   version.Build(),
		Go:      runtime.Version(),
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
	}
	loc := st.Locale
	fields := []output.Field{{Label: loc.Get("Version"), Value: info.Version}}
	if info.Build != "" {
		fields = append(fields, output.Field{Label: loc.Get("Build"), Value: info.Build})
	}
	fields = append(fields,
		output.Field{Label: loc.Get("Go"), Value: info.Go},
		output.Field{Label: loc.Get("Platform"), Value: info.OS + "/" + info.Arch},
	)
	return st.Printer.Object(info, fields)
}
