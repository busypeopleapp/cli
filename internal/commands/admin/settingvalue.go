package admin

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/tui"
)

const (
	switchOn  = "on"
	switchOff = "off"

	day = 24 * time.Hour
)

// currentValue is the value of s as a list shows it: hidden when secret.
func currentValue(st *app.State, s setting) string {
	if deref(s.Sensitive) {
		return st.Locale.Get("(hidden)")
	}
	return shownValue(s, s.Value)
}

// shownValue is a value of s as a user writes it: readValue reads it back.
func shownValue(s setting, value string) string {
	switch s.Type { //nolint:exhaustive // The others are shown as the server writes them.
	case api.SettingsSettingOutputTypeBool:
		if value == strconv.FormatBool(true) {
			return switchOn
		}
		return switchOff
	case api.SettingsSettingOutputTypeDuration:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return value
		}
		return writeDuration(time.Duration(n))
	case api.SettingsSettingOutputTypeFloat32, api.SettingsSettingOutputTypeFloat64:
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return value
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	case api.SettingsSettingOutputTypeTime:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return value
		}
		return time.UnixMilli(n).UTC().Format(time.RFC3339Nano)
	default:
		return value
	}
}

// readValue is a value a user writes, as the server takes it, once it fits
// the type, the bounds and the values of s. The server checks the rest.
func readValue(st *app.State, s setting, text string) (string, error) {
	wrong := func() error {
		return app.UsageError{Err: st.Locale.Errorf("%s takes %s", s.Key, takes(st, s))}
	}
	if s.Type == api.SettingsSettingOutputTypeString {
		if values := deref(s.Values); len(values) > 0 && !slices.ContainsFunc(values,
			func(v api.SettingsSettingValueOutput) bool { return v.Value == text }) {
			return "", wrong()
		}
		return text, nil
	}
	text = strings.TrimSpace(text)
	value, ok := parseValue(s.Type, text)
	if !ok || !within(s, value) {
		return "", wrong()
	}
	return value, nil
}

// parseValue writes text, of the type kind, as the server does.
func parseValue(kind api.SettingsSettingOutputType, text string) (string, bool) {
	name := string(kind)
	switch {
	case kind == api.SettingsSettingOutputTypeBool:
		switch text {
		case switchOn, "true":
			return "true", true
		case switchOff, "false":
			return "false", true
		}
		return "", false
	case kind == api.SettingsSettingOutputTypeDuration:
		d, ok := readDuration(text)
		return strconv.FormatInt(int64(d), 10), ok
	case kind == api.SettingsSettingOutputTypeTime:
		for _, layout := range []string{time.RFC3339Nano, time.DateOnly} {
			if t, err := time.Parse(layout, text); err == nil {
				return strconv.FormatInt(t.UnixMilli(), 10), true
			}
		}
		return "", false
	case kind == api.SettingsSettingOutputTypeNullUuid && text == "":
		return "", true
	case kind == api.SettingsSettingOutputTypeUuid, kind == api.SettingsSettingOutputTypeNullUuid:
		return text, uuid.Validate(text) == nil
	case strings.HasPrefix(name, "int"):
		_, err := strconv.ParseInt(text, 10, bits(name, "int"))
		return text, err == nil
	case strings.HasPrefix(name, "uint"):
		_, err := strconv.ParseUint(text, 10, bits(name, "uint"))
		return text, err == nil
	case strings.HasPrefix(name, "float"):
		_, err := strconv.ParseFloat(text, bits(name, "float"))
		return text, err == nil
	default:
		// A type of a newer server: it checks the value.
		return text, true
	}
}

// bits is the size of a number type, such as 32 for int32.
func bits(name, kind string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(name, kind))
	if err != nil {
		return 64
	}
	return n
}

// within tells whether value, as the server writes it, is one s takes.
func within(s setting, value string) bool {
	if values := deref(s.Values); len(values) > 0 {
		return slices.ContainsFunc(values, func(v api.SettingsSettingValueOutput) bool { return v.Value == value })
	}
	return (s.Min == nil || compare(value, *s.Min) >= 0) && (s.Max == nil || compare(value, *s.Max) <= 0)
}

// compare compares two numbers, exactly when they are whole ones; equal
// when one isn't a number.
func compare(a, b string) int {
	x, errX := strconv.ParseInt(a, 10, 64)
	y, errY := strconv.ParseInt(b, 10, 64)
	if errX == nil && errY == nil {
		return cmp.Compare(x, y)
	}
	f, errF := strconv.ParseFloat(a, 64)
	g, errG := strconv.ParseFloat(b, 64)
	if errF != nil || errG != nil {
		return 0
	}
	return cmp.Compare(f, g)
}

// takes says what values s takes.
func takes(st *app.State, s setting) string {
	loc := st.Locale
	if values := deref(s.Values); len(values) > 0 {
		names := make([]string, len(values))
		for i, v := range values {
			names[i] = shownValue(s, v.Value)
		}
		return loc.Get("one of: %s", strings.Join(names, ", "))
	}
	var kind string
	name := string(s.Type)
	switch {
	case s.Type == api.SettingsSettingOutputTypeBool:
		return loc.Get("on or off")
	case s.Type == api.SettingsSettingOutputTypeDuration:
		kind = loc.Get("a time such as 45s, 1h30m or 7d")
	case s.Type == api.SettingsSettingOutputTypeTime:
		return loc.Get("a date, such as 2026-12-24 or 2026-12-24T09:00:00Z")
	case s.Type == api.SettingsSettingOutputTypeUuid:
		return loc.Get("an id")
	case s.Type == api.SettingsSettingOutputTypeNullUuid:
		return loc.Get("an id, or nothing")
	case strings.HasPrefix(name, "float"):
		kind = loc.Get("a number")
	case strings.HasPrefix(name, "int"), strings.HasPrefix(name, "uint"):
		kind = loc.Get("a whole number")
	default:
		return ""
	}
	switch {
	case s.Min != nil && s.Max != nil:
		return loc.Get("%s, from %s to %s", kind, shownValue(s, *s.Min), shownValue(s, *s.Max))
	case s.Min != nil:
		return loc.Get("%s, at least %s", kind, shownValue(s, *s.Min))
	case s.Max != nil:
		return loc.Get("%s, at most %s", kind, shownValue(s, *s.Max))
	default:
		return kind
	}
}

// settingOptions are the choices of a setting that only takes some; none
// for the others.
func settingOptions(s setting) []tui.Option[string] {
	if s.Type == api.SettingsSettingOutputTypeBool {
		return []tui.Option[string]{{Label: switchOn, Value: switchOn}, {Label: switchOff, Value: switchOff}}
	}
	var options []tui.Option[string]
	for _, v := range deref(s.Values) {
		value := shownValue(s, v.Value)
		options = append(options, tui.Option[string]{Label: cmp.Or(deref(v.Label), value), Value: value})
	}
	return options
}

// daysPart is the weeks and days a time starts with.
var daysPart = regexp.MustCompile(`^(?:(\d+)w)?(?:(\d+)d)?`)

// maxDays is about as many days as a time can hold.
const maxDays = 100_000

// readDuration reads a time such as 45s, 1h30m, 7d, 1w or 1d12h.
func readDuration(text string) (time.Duration, bool) {
	text = strings.ReplaceAll(text, " ", "")
	parts := daysPart.FindStringSubmatch(text)
	var total time.Duration
	for i, unit := range []time.Duration{7 * day, day} {
		if parts[i+1] == "" {
			continue
		}
		n, err := strconv.Atoi(parts[i+1])
		if err != nil || n > maxDays/int(unit/day) {
			return 0, false
		}
		total += time.Duration(n) * unit
	}
	rest := text[len(parts[0]):]
	if rest == "" {
		return total, text != ""
	}
	d, err := time.ParseDuration(rest)
	if err != nil || d < 0 {
		return 0, false
	}
	return total + d, true
}

// writeDuration writes d so that readDuration reads it back: 7d, 1h30m.
func writeDuration(d time.Duration) string {
	if d < day {
		return shortDuration(d)
	}
	text := strconv.FormatInt(int64(d/day), 10) + "d"
	if rest := d % day; rest > 0 {
		text += shortDuration(rest)
	}
	return text
}

// shortDuration is d without the minutes and seconds that are zero: 1h,
// not 1h0m0s.
func shortDuration(d time.Duration) string {
	text := d.String()
	if strings.HasSuffix(text, "m0s") {
		text = strings.TrimSuffix(text, "0s")
	}
	if strings.HasSuffix(text, "h0m") {
		text = strings.TrimSuffix(text, "0m")
	}
	return text
}
