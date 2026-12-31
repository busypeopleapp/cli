package botforms

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"busypeople.tech/server/pkg/integration/forms"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/when"
)

// momentLayout is how a day and time is typed.
const momentLayout = "2006-01-02 15:04"

var (
	numberTyped = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)
	clockTyped  = regexp.MustCompile(`^\d{1,2}([:hH]\d{2}|[hH])$`)
)

// Read reads the answer typed for an input of text, a number, a date or a
// time, as it is sent: nil for nothing. Typed that isn't what the input
// expects is the rule forms.RuleFormat. The rules of the form are not
// checked: see Broken.
func (s *Step) Read(it *forms.Item, typed string) (any, forms.Rule) {
	if current := s.Value(it); current != nil && typed == s.Typed(it, current) {
		return current, "" // As it was: with its seconds, or its offset.
	}
	trimmed := strings.TrimSpace(typed)
	if trimmed == "" {
		return nil, ""
	}
	var v any
	switch it.Type { //nolint:exhaustive // The others are chosen, not typed.
	case forms.TypeText, forms.TypeMultiline:
		return typed, ""
	case forms.TypePhone:
		return phone(trimmed), ""
	case forms.TypeNumber:
		if n, ok := s.number(trimmed); ok {
			v = n
		}
	case forms.TypeDate:
		if day, err := when.DueDay(trimmed, s.Now()); err == nil {
			v = day.Format(time.DateOnly)
		}
	case forms.TypeTime:
		if clockTyped.MatchString(trimmed) {
			if at, timed, err := when.On(trimmed, s.Now(), s.Now()); err == nil && timed {
				v = at.Format("15:04")
			}
		}
	case forms.TypeDatetime:
		if at, ok := s.moment(trimmed); ok {
			v = at.Format(time.RFC3339)
		}
	default:
		return trimmed, ""
	}
	if v == nil {
		return nil, forms.RuleFormat
	}
	return v, ""
}

// Typed is the value of an input as it would be typed.
func (s *Step) Typed(it *forms.Item, v any) string {
	switch v := v.(type) {
	case string:
		if it.Type == forms.TypeDatetime {
			if at, err := time.Parse(time.RFC3339, v); err == nil {
				return at.In(s.zone).Format(momentLayout)
			}
		}
		return v
	case float64:
		text := strconv.FormatFloat(v, 'f', -1, 64)
		if decimalComma(s.loc) {
			return strings.Replace(text, ".", ",", 1)
		}
		return text
	}
	return ""
}

// Expects says how the answer to an input is typed; empty when anything is.
func (s *Step) Expects(it *forms.Item) string {
	loc := s.loc
	switch it.Type { //nolint:exhaustive // The others take any text, or are chosen.
	case forms.TypeEmail:
		return loc.Get("an email address: name@example.com")
	case forms.TypeURL:
		return loc.Get("a web address: https://example.com")
	case forms.TypePhone:
		return loc.Get("a phone number with its country: +33612345678")
	case forms.TypeNumber:
		if decimalComma(loc) {
			return loc.Get("a number: %s", "1234,5")
		}
		return loc.Get("a number: %s", "1234.5")
	case forms.TypeDate:
		return loc.Get("a day: 2027-01-04, tomorrow or friday")
	case forms.TypeTime:
		return loc.Get("a time: 09:30")
	case forms.TypeDatetime:
		return loc.Get("a day and time: 2027-01-04 09:30, or tomorrow 9:30 (time zone: %s)", s.zone)
	}
	return ""
}

// number reads a number as the person writes it: spaces between thousands,
// and a comma before the decimals where it is the custom.
func (s *Step) number(typed string) (float64, bool) {
	typed = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, typed)
	if decimalComma(s.loc) {
		typed = strings.Replace(typed, ",", ".", 1)
	}
	if !numberTyped.MatchString(typed) {
		return 0, false
	}
	n, err := strconv.ParseFloat(typed, 64)
	return n, err == nil && !math.IsInf(n, 0)
}

func (s *Step) moment(typed string) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, typed); err == nil {
		return at, true
	}
	at, timed, err := when.Moment(typed, s.Now())
	return at, err == nil && timed
}

// phone is a phone number without what people write between its digits.
func phone(typed string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune(".-()", r) {
			return -1
		}
		return r
	}, typed)
}

func decimalComma(loc i18n.Locale) bool {
	return strings.HasPrefix(loc.Code(), "fr")
}
