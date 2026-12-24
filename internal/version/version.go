// Package version holds the version of bp, set at link time.
package version

// Variables, not constants: release builds set them with
// -ldflags "-X busypeople.tech/cli/internal/version.semver=v1.2.3"
// (and .build), which only works on string variables.
//
//nolint:gochecknoglobals // Set at link time by -ldflags -X.
var (
	semver = "0.0.0"
	build  = ""
)

// Semver returns the semver version of bp.
func Semver() string {
	return semver
}

// Build returns the commit bp was built from, empty for a local build.
func Build() string {
	return build
}

// Full returns the version with its build, like v1.2.3-<commit>.
func Full() string {
	if build != "" {
		return semver + "-" + build
	}
	return semver
}
