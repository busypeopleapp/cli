package when_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/when"
)

func TestParse(t *testing.T) {
	t.Parallel()
	paris := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 20, 15, 4, 5, 0, paris)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, paris) }
	for _, tc := range []struct {
		in   string
		past bool
		want time.Time
	}{
		{"now", false, now},
		{"today", false, day(2026, 12, 20)},
		{"Yesterday", false, day(2026, 12, 19)},
		{"tomorrow", true, day(2026, 12, 21)},
		{"2026-12-01", false, day(2026, 12, 1)},
		{"2026-12-01T09:30", false, time.Date(2026, 12, 1, 9, 30, 0, 0, paris)},
		{"2026-12-01 09:30", false, time.Date(2026, 12, 1, 9, 30, 0, 0, paris)},
		{"2026-12-01T09:30:00Z", false, time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)},
		{"7d", true, now.AddDate(0, 0, -7)},
		{"7d", false, now.AddDate(0, 0, 7)},
		{"+1w", true, now.AddDate(0, 0, 7)},
		{"-2h", false, now.Add(-2 * time.Hour)},
		{"90m", true, now.Add(-90 * time.Minute)},
		{"in 3d", true, now.AddDate(0, 0, 3)},
		// now is a Sunday.
		{"friday", false, day(2026, 12, 25)},
		{"Fri", true, day(2026, 12, 18)},
		{"sunday", false, day(2026, 12, 27)},
		{"sunday", true, day(2026, 12, 13)},
		{"maintenant", false, now},
		{"aujourd'hui", false, day(2026, 12, 20)},
		{"Aujourd’hui", false, day(2026, 12, 20)},
		{"hier", false, day(2026, 12, 19)},
		{"demain", false, day(2026, 12, 21)},
		{"vendredi", false, day(2026, 12, 25)},
		{"mar", true, day(2026, 12, 15)},
		{"7j", true, now.AddDate(0, 0, -7)},
		{"dans 2 j", false, now.AddDate(0, 0, 2)},
	} {
		got, err := when.Parse(tc.in, now, tc.past)
		require.NoError(t, err, tc.in)
		assert.True(t, tc.want.Equal(got), "%s: %s, want %s", tc.in, got, tc.want)
	}
	for _, in := range []string{"", "soon", "+", "xd", "-3x", "2026-13-01"} {
		_, err := when.Parse(in, now, true)
		require.ErrorIs(t, err, when.ErrInvalid, in)
	}
	assert.Equal(t, day(2026, 12, 20), when.Day(now))
}

func TestDueDay(t *testing.T) {
	t.Parallel()
	paris := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 20, 15, 4, 5, 0, paris) // a Sunday
	for in, want := range map[string]int{
		"today": 20, "2026-12-24": 24, "2026-12-24 09:30": 24, "friday": 25, "vendredi": 25,
		"3d": 23, "3j": 23, "+1w": 27, "dans 2 j": 22, "-1d": 19,
	} {
		got, err := when.DueDay(in, now)
		require.NoError(t, err, in)
		assert.True(t, time.Date(2026, 12, want, 0, 0, 0, 0, paris).Equal(got), "%s: %s", in, got)
	}
	for _, in := range []string{"2s", "+2s", "-2s", "in 2 s", "dans 2 s", "2S", "90m", "2h", "1h30m", "0", "soon", ""} {
		_, err := when.DueDay(in, now)
		require.ErrorIs(t, err, when.ErrInvalid, in)
	}
}

func TestMoment(t *testing.T) {
	t.Parallel()
	paris := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 20, 15, 4, 5, 0, paris) // a Sunday
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, paris) }
	for _, tc := range []struct {
		in    string
		want  time.Time
		timed bool
	}{
		{"in 2h", now.Add(2 * time.Hour), true},
		{"in 3d", now.AddDate(0, 0, 3), true},
		{"+90m", now.Add(90 * time.Minute), true},
		{"tomorrow", at(21, 0, 0), false},
		{"Tomorrow 9:00", at(21, 9, 0), true},
		{"today 17:30", at(20, 17, 30), true},
		{"friday", at(25, 0, 0), false},
		{"sun 8:15", at(27, 8, 15), true},
		{"2026-12-24", at(24, 0, 0), false},
		{"2026-12-24 08:00", at(24, 8, 0), true},
		{"2026-12-24T08:00", at(24, 8, 0), true},
		{"17:30", at(20, 17, 30), true},
		{"9:00", at(21, 9, 0), true},
		{"dans 2h", now.Add(2 * time.Hour), true},
		{"dans 3 j", now.AddDate(0, 0, 3), true},
		{"demain 9h", at(21, 9, 0), true},
		{"Vendredi 17h30", at(25, 17, 30), true},
		{"17h30", at(20, 17, 30), true},
	} {
		got, timed, err := when.Moment(tc.in, now)
		require.NoError(t, err, tc.in)
		assert.True(t, tc.want.Equal(got), "%s: %s", tc.in, got)
		assert.Equal(t, tc.timed, timed, tc.in)
	}
	for _, in := range []string{"", "soon", "in", "tomorrow 25:00", "friday 9", "2026-13-01", "9:5", "h", "9h5", "25h", "vendredi soir"} {
		_, _, err := when.Moment(in, now)
		assert.ErrorIs(t, err, when.ErrInvalid, in)
	}
}

func TestOn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 15, 4, 5, 0, time.UTC)
	friday := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"9:30":           time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC),
		"tomorrow 11:00": time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC),
	} {
		got, timed, err := when.On(in, friday, now)
		require.NoError(t, err, in)
		assert.True(t, timed)
		assert.Equal(t, want, got, in)
	}
	_, timed, err := when.On("sunday", friday, now)
	require.NoError(t, err)
	assert.False(t, timed)
	_, _, err = when.On("25:00", friday, now)
	require.ErrorIs(t, err, when.ErrInvalid)
}

func TestLocalZone(t *testing.T) {
	t.Parallel()
	env := func(tz string) func(string) string { return func(string) string { return tz } }
	link := func(target string, err error) func(string) (string, error) {
		return func(string) (string, error) { return target, err }
	}
	noLink := link("", errors.New("none"))
	assert.Equal(t, "Europe/Paris", when.LocalZone(env("Europe/Paris"), noLink))
	assert.Equal(t, "Europe/Paris", when.LocalZone(env(":Europe/Paris"), noLink))
	assert.Equal(t, "America/New_York",
		when.LocalZone(env(""), link("/var/db/timezone/zoneinfo/America/New_York", nil)))
	assert.Equal(t, "Asia/Tokyo", when.LocalZone(env("Nowhere/Else"), link("/usr/share/zoneinfo/Asia/Tokyo", nil)))
	assert.Empty(t, when.LocalZone(env(""), noLink))
	assert.Empty(t, when.LocalZone(env(""), link("/etc/somewhere", nil)))
}
