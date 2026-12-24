package agenda_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/locales"
)

func TestRepeats(t *testing.T) {
	t.Parallel()
	loc, err := i18n.Load(locales.Data, i18n.SourceLocale)
	require.NoError(t, err)
	for rule, want := range map[string]string{
		"FREQ=DAILY":                         "every day",
		"FREQ=WEEKLY":                        "every week",
		"FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR":   "every weekday",
		"FREQ=WEEKLY;BYDAY=TU,SU":            "every week: Tue, Sun",
		"FREQ=MONTHLY;BYMONTHDAY=24":         "every month, on day 24",
		"FREQ=YEARLY":                        "every year",
		"FREQ=WEEKLY;BYDAY=MO;COUNT=3":       "FREQ=WEEKLY;BYDAY=MO;COUNT=3",
		"FREQ=MONTHLY;BYDAY=2TU":             "FREQ=MONTHLY;BYDAY=2TU",
		"FREQ=MONTHLY;BYMONTHDAY=-1":         "FREQ=MONTHLY;BYMONTHDAY=-1",
		"FREQ=WEEKLY;BYDAY=1MO":              "FREQ=WEEKLY;BYDAY=1MO",
		"FREQ=DAILY;BYDAY=MO":                "FREQ=DAILY;BYDAY=MO",
		"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=1": "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=1",
	} {
		assert.Equal(t, want, agenda.Repeats(loc, rule), rule)
	}
	assert.Equal(t, "MO", agenda.WeekdayCode(time.Monday))
	assert.Equal(t, "SU", agenda.WeekdayCode(time.Sunday))
}
