// Package tui holds bp's shared terminal UI: the theme, and the Bubble Tea
// components every command builds its views from.
package tui

import (
	"errors"
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
)

// BrandColor is the logo blue, the accent of the light theme.
const BrandColor = "#0A6CB0"

// The values of the theme preference (config key theme).
const (
	// ThemeAuto picks the theme from the terminal's background.
	ThemeAuto = ""
	// ThemeLight is the theme of light backgrounds.
	ThemeLight = "light"
	// ThemeDark is the theme of dark backgrounds.
	ThemeDark = "dark"
)

// ErrInvalidTheme is a theme preference other than light, dark or empty.
var ErrInvalidTheme = errors.New("invalid theme")

// Theme is the colors of the interactive mode, for a light or a dark
// background. Its styles keep a terminal's own bold and faint where colors
// are off (NO_COLOR, --no-color): the writer drops the colors.
type Theme struct {
	// Dark is true for a dark background.
	Dark bool
	// Accent is BusyPeople's blue, lighter on a dark background.
	Accent color.Color
	// Muted is for secondary text: hints, empty values.
	Muted color.Color
	// Success marks what went well.
	Success color.Color
	// Warning marks what needs a look.
	Warning color.Color
	// Danger marks errors and destructive actions.
	Danger color.Color
}

// NewTheme returns the theme of a dark or a light background.
func NewTheme(dark bool) Theme {
	pick := lipgloss.LightDark(dark)
	return Theme{
		Dark:    dark,
		Accent:  pick(lipgloss.Color(BrandColor), lipgloss.Color("#4FA3E0")),
		Muted:   pick(lipgloss.Color("#6B7280"), lipgloss.Color("#9CA3AF")),
		Success: pick(lipgloss.Color("#15803D"), lipgloss.Color("#4ADE80")),
		Warning: pick(lipgloss.Color("#B45309"), lipgloss.Color("#FBBF24")),
		Danger:  pick(lipgloss.Color("#B91C1C"), lipgloss.Color("#F87171")),
	}
}

// ResolveDark tells whether to use the dark theme: the preference when it
// is light or dark, otherwise detect (the terminal's background, asked to
// the terminal; dark when it doesn't answer).
func ResolveDark(preference string, detect func() bool) (bool, error) {
	switch preference {
	case ThemeLight:
		return false, nil
	case ThemeDark:
		return true, nil
	case ThemeAuto:
		return detect(), nil
	default:
		return false, fmt.Errorf("%w %q: light or dark", ErrInvalidTheme, preference)
	}
}

// Heading is the style of titles and table headers.
func (t Theme) Heading() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
}

// Label is the style of the labels of a detail card.
func (t Theme) Label() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
}

// Faint is the style of secondary text.
func (t Theme) Faint() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Muted)
}

// Good is the style of a success message.
func (t Theme) Good() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Success).Bold(true)
}

// Info is the style of an informative message.
func (t Theme) Info() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Accent)
}

// Bad is the style of an error message.
func (t Theme) Bad() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Danger).Bold(true)
}

// GlamourStyle is the name of Glamour's standard style for the theme.
func (t Theme) GlamourStyle() string {
	if t.Dark {
		return ThemeDark
	}
	return ThemeLight
}
