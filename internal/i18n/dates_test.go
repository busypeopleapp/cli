package i18n_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestDates(t *testing.T) {
	t.Parallel()
	en, fr := testhelpers.Locale(t, "en_US"), testhelpers.Locale(t, "fr_FR")
	en.SetLocalDates(true)
	fr.SetLocalDates(true)
	last := time.Date(2026, time.December, 31, 9, 30, 0, 0, time.UTC)
	first := time.Date(2027, time.May, 1, 17, 5, 0, 0, time.UTC)
	assert.Equal(t, "Thursday, December 31, 2026", i18n.Date(en, last))
	assert.Equal(t, "jeudi 31 décembre 2026", i18n.Date(fr, last))
	assert.Equal(t, "Saturday, May 1, 2027 at 5:05 PM", i18n.DateTime(en, first))
	assert.Equal(t, "samedi 1er mai 2027 à 17:05", i18n.DateTime(fr, first))
	assert.Equal(t, "Dec 31, 2026 9:30 AM", i18n.Moment(en, last))
	assert.Equal(t, "31/12/2026 09:30", i18n.Moment(fr, last))
	assert.Equal(t, "31/12/2026 09:30:00", i18n.ExactMoment(fr, last))
	assert.Equal(t, "Dec 31, 2026 9:30:00 AM", i18n.ExactMoment(en, last))
	assert.Equal(t, "mai 2027", i18n.MonthYear(fr, first))
	assert.Equal(t, "01/05/2027", i18n.ISODay(fr, "2027-05-01"))
	assert.Equal(t, "someday", i18n.ISODay(fr, "someday"))
	assert.Equal(t, "5:30 PM", i18n.ISOClock(en, "17:30"))
	assert.Equal(t, "24:00", i18n.ISOClock(en, "24:00"))
}

// Scripts read ISO dates, whatever the locale.
func TestISODates(t *testing.T) {
	t.Parallel()
	fr := testhelpers.Locale(t, "fr_FR")
	at := time.Date(2026, time.December, 31, 17, 5, 9, 0, time.UTC)
	for want, got := range map[string]string{
		"2026-12-31": i18n.Day(fr, at), "17:05": i18n.Clock(fr, at), "17:05:09": i18n.ExactClock(fr, at),
		"2026-12-31 17:05": i18n.Moment(fr, at), "2026-12-31 17:05:09": i18n.ExactMoment(fr, at),
		"2026-12": i18n.MonthYear(fr, at),
	} {
		assert.Equal(t, want, got)
	}
	assert.Equal(t, "2026-12-31", i18n.Date(fr, at))
	assert.Equal(t, "2026-12-31 17:05", i18n.DateTime(fr, at))
}

func TestParseMoment(t *testing.T) {
	t.Parallel()
	for _, code := range i18n.Supported() {
		loc := testhelpers.Locale(t, code)
		for _, local := range []bool{false, true} {
			loc.SetLocalDates(local)
			at := time.Date(2026, time.December, 3, 17, 5, 0, 0, time.UTC)
			for _, text := range []string{
				i18n.Moment(loc, at), i18n.Moment(loc, at) + "–" + i18n.Clock(loc, at.Add(time.Hour)),
			} {
				got, ok := i18n.ParseMoment(loc, text)
				assert.True(t, ok, text)
				assert.Equal(t, at, got, text)
			}
			got, ok := i18n.ParseMoment(loc, i18n.Day(loc, at)+", all day")
			assert.True(t, ok)
			assert.Equal(t, at.Truncate(24*time.Hour), got)
			_, ok = i18n.ParseMoment(loc, "Write the notes")
			assert.False(t, ok)
		}
	}
}
