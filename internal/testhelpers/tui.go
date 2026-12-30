// Package testhelpers holds what bp's tests share; production code never
// imports it.
package testhelpers

import (
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/locales"
)

// Locale returns the locale of code (en_US, fr_FR), from the embedded
// catalogs.
func Locale(t testing.TB, code string) i18n.Locale {
	t.Helper()
	loc, err := i18n.Load(locales.Data, code)
	require.NoError(t, err)
	return loc
}

// TUIEnv returns an Env of an 80x24 terminal without colors, in English,
// with the dark theme; its streams are left to the test (teatest brings
// its own).
func TUIEnv(t testing.TB) tui.Env {
	t.Helper()
	loc := Locale(t, i18n.SourceLocale)
	loc.SetLocalDates(true)
	return tui.Env{
		Theme:   tui.NewTheme(true),
		Locale:  loc,
		Profile: colorprofile.ASCII,
		Width:   80,
		Height:  24,
	}
}
