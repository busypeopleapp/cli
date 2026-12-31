package botforms_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/integration/forms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/testhelpers"
)

type object = map[string]any

func says(text string) object { return object{"en_US": text} }

func input(kind, id string, more object) object {
	it := object{"type": kind, "id": id, "label": says(strings.ToUpper(id))}
	maps.Copy(it, more)
	return it
}

func submit(id string, more object) object { return input("submit", id, more) }

func info(text string, more object) object {
	it := object{"type": "info", "text": says(text)}
	maps.Copy(it, more)
	return it
}

func form(groups ...object) object {
	list := make([]any, len(groups))
	for i, g := range groups {
		list[i] = g
	}
	return object{"version": 1, "title": says("Form"), "groups": list}
}

func group(items ...object) object {
	list := make([]any, len(items))
	for i, it := range items {
		list[i] = it
	}
	return object{"items": list}
}

func when(input string, equals any) object {
	return object{"visible_if": object{"input": input, "equals": equals}}
}

// decoded is v as the API's client reads it.
func decoded(t *testing.T, v any) object {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out object
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func newStep(t *testing.T, lang, zone string, f object) (*botforms.Step, error) {
	t.Helper()
	return botforms.NewStep(testhelpers.Locale(t, lang),
		&botforms.State{Form: decoded(t, f), State: "open", TimeZone: zone})
}

func step(t *testing.T, f object) *botforms.Step {
	t.Helper()
	s, err := newStep(t, "en_US", "UTC", f)
	require.NoError(t, err)
	return s
}

func at(t *testing.T, s *botforms.Step, moment string) {
	t.Helper()
	now, err := time.Parse(time.RFC3339, moment)
	require.NoError(t, err)
	s.Clock = func() time.Time { return now }
}

// protocol is the file name of the server's protocol folder: that of the
// module bp requires.
func protocol(t *testing.T, name string) []byte {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-f", "{{.Dir}}",
		"busypeople.tech/server/pkg/integration/forms").Output()
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "protocol", name))
	require.NoError(t, err)
	return raw
}

type valuesCase struct {
	Name     string                  `json:"name"`
	Form     object                  `json:"form"`
	Button   string                  `json:"button"`
	Values   json.RawMessage         `json:"values"`
	Now      string                  `json:"now"`
	Expected object                  `json:"expected"`
	Fields   map[string][]forms.Rule `json:"fields"`
}

type sharedCases struct {
	Forms []struct {
		Name     string   `json:"name"`
		Form     object   `json:"form"`
		Problems []string `json:"problems"`
	} `json:"forms"`
	Values []valuesCase `json:"values"`
}

func shared(t *testing.T) sharedCases {
	t.Helper()
	var cases sharedCases
	require.NoError(t, json.Unmarshal(protocol(t, "bot-forms-v1.cases.json"), &cases))
	require.NotEmpty(t, cases.Forms)
	require.NotEmpty(t, cases.Values)
	return cases
}

// The forms the protocol refuses are not opened, and nothing of them shows.
func TestSharedForms(t *testing.T) {
	t.Parallel()
	for _, c := range shared(t).Forms {
		_, err := newStep(t, "en_US", "UTC", c.Form)
		if len(c.Problems) == 0 {
			require.NoError(t, err, c.Name)
			continue
		}
		require.Error(t, err, c.Name)
		assert.Equal(t, "this bp can't show this form: update bp to open it, or use the web app", err.Error(), c.Name)
	}
}

// Values given whole, as a script does, are checked as the protocol says,
// patterns included.
func TestSharedValues(t *testing.T) {
	t.Parallel()
	for _, c := range shared(t).Values {
		s, err := newStep(t, "en_US", zoneOf(t, c.Now), c.Form)
		require.NoError(t, err, c.Name)
		at(t, s, c.Now)
		values, err := s.CheckValues(c.Button, c.Values)
		if len(c.Fields) > 0 {
			broken, ok := errors.AsType[*botforms.BrokenError](err)
			require.True(t, ok, "%s: %v", c.Name, err)
			assert.Equal(t, c.Fields, broken.Fields, c.Name)
			assert.Len(t, s.Wrong(broken), len(c.Fields), c.Name)
			continue
		}
		require.NoError(t, err, c.Name)
		assert.Equal(t, sent(t, s, c.Expected), decoded(t, values), c.Name)
	}
}

// The same values, given one by one to the questions asked: only what shows
// is asked, in the order of the form, and the same goes to the bot.
func TestSharedQuestions(t *testing.T) {
	t.Parallel()
	for _, c := range shared(t).Values {
		var given object
		if json.Unmarshal(c.Values, &given) != nil {
			continue
		}
		s, err := newStep(t, "en_US", zoneOf(t, c.Now), c.Form)
		require.NoError(t, err, c.Name)
		at(t, s, c.Now)
		if !answerAll(t, s, c, given) {
			continue // Never asked, or refused while it is typed.
		}
		shown := s.Inputs()
		values, err := s.Check(c.Button)
		if len(c.Fields) == 0 {
			require.NoError(t, err, c.Name)
			assert.Equal(t, sent(t, s, c.Expected), decoded(t, values), c.Name)
			continue
		}
		broken, ok := errors.AsType[*botforms.BrokenError](err)
		require.True(t, ok, "%s: %v", c.Name, err)
		assert.Equal(t, c.Fields, broken.Fields, c.Name)
		for i := range shown {
			saidAtOnce(t, s, &shown[i], c)
		}
	}
}

// answerAll gives the values of a case to the questions, in their order.
// It tells whether each was asked, and readable once typed.
func answerAll(t *testing.T, s *botforms.Step, c valuesCase, given object) bool {
	t.Helper()
	order, last, all := inputIDs(s), -1, true
	for id := range given {
		all = all && slices.Contains(order, id)
	}
	for {
		_, it := s.Next()
		if it == nil {
			return all
		}
		place := slices.Index(order, it.ID)
		assert.Greater(t, place, last, "%s: %s in its place, once", c.Name, it.ID)
		last = place
		v := given[it.ID]
		if text, ok := v.(string); ok && typedInput(it.Type) {
			var rule forms.Rule
			if v, rule = s.Read(it, text); rule != "" {
				assert.Contains(t, c.Fields[it.ID], forms.RuleFormat, "%s: %q", c.Name, text)
			}
			// A number typed is a text, which a script may not give.
			all = all && rule == "" && it.Type != forms.TypeNumber
		}
		s.Answer(it.ID, v)
	}
}

// saidAtOnce checks that the rule an answer breaks is said once answered.
func saidAtOnce(t *testing.T, s *botforms.Step, it *forms.Item, c valuesCase) {
	t.Helper()
	rules := c.Fields[it.ID]
	if len(rules) == 0 || rules[0] == forms.RuleRequired {
		return // A form with an unchecked button takes it empty.
	}
	rule, err := s.Broken(it, s.Value(it))
	require.NoError(t, err)
	assert.Equal(t, rules[0], rule, "%s: %s", c.Name, it.ID)
}

func typedInput(kind forms.ItemType) bool {
	switch kind {
	case forms.TypeSelect, forms.TypeMultiline, forms.TypeCheckbox, forms.TypeSwitch:
		return false
	}
	return kind.Input() && !kind.Picker()
}

func inputIDs(s *botforms.Step) []string {
	var list []string
	for _, g := range s.Form().Groups {
		for _, it := range g.Items {
			if it.Type.Input() {
				list = append(list, it.ID)
			}
		}
	}
	return list
}

// sent is what goes to the bot without the read-only values, which the
// server adds.
func sent(t *testing.T, s *botforms.Step, expected object) object {
	t.Helper()
	out := object{}
	maps.Copy(out, expected)
	for _, g := range s.Form().Groups {
		for _, it := range g.Items {
			if it.Readonly {
				delete(out, it.ID)
			}
		}
	}
	return out
}

// zoneOf is a zone with the offset of moment.
func zoneOf(t *testing.T, moment string) string {
	t.Helper()
	now, err := time.Parse(time.RFC3339, moment)
	require.NoError(t, err)
	_, offset := now.Zone()
	for _, zone := range []string{"UTC", "Europe/Paris", "America/New_York", "Asia/Tokyo", "Pacific/Auckland"} {
		l, errLoad := time.LoadLocation(zone)
		require.NoError(t, errLoad)
		if _, o := now.In(l).Zone(); o == offset {
			return zone
		}
	}
	require.Fail(t, "no zone for "+moment)
	return ""
}

// The day is that of the form's zone, whatever this computer's: near
// midnight they differ.
func TestTodayNearMidnight(t *testing.T) {
	t.Parallel()
	f := form(group(
		input("date", "day", object{"rules": object{"min": "today"}}),
		input("datetime", "moment", object{"rules": object{"min": "now"}}),
	), group(submit("send", nil)))
	for _, c := range []struct{ zone, today, yesterday, typed, moment string }{
		{"Pacific/Auckland", "2027-01-05", "2027-01-04", "2027-01-05 01:00", "2027-01-05T01:00:00+13:00"},
		{"America/New_York", "2027-01-04", "2027-01-03", "2027-01-04 07:00", "2027-01-04T07:00:00-05:00"},
	} {
		s, err := newStep(t, "en_US", c.zone, f)
		require.NoError(t, err)
		at(t, s, "2027-01-04T11:30:00Z") // 00:30 the day after in Auckland, 06:30 in New York.
		_, day := s.Next()
		v, rule := s.Read(day, "today")
		assert.Empty(t, rule)
		assert.Equal(t, c.today, v, c.zone)
		for value, want := range map[string]forms.Rule{c.today: "", c.yesterday: forms.RuleMin} {
			rule, err = s.Broken(day, value)
			require.NoError(t, err)
			assert.Equal(t, want, rule, "%s in %s", value, c.zone)
		}
		_, moment := s.Next()
		v, rule = s.Read(moment, c.typed)
		assert.Empty(t, rule)
		assert.Equal(t, c.moment, v, "with the offset of the zone")
		assert.Equal(t, c.typed, s.Typed(moment, v))
		assert.Contains(t, s.Expects(moment), c.zone)

		_, err = s.CheckValues("send", []byte(`{"day": "`+c.yesterday+`"}`))
		require.Error(t, err)
		values, err := s.CheckValues("send", []byte(`{"day": "`+c.today+`", "moment": "`+c.moment+`"}`))
		require.NoError(t, err)
		assert.Equal(t, c.moment, values["moment"])
	}
}

// A form near the limit, whose <, > and & take six bytes each once Go
// writes them again, still opens.
func TestBigForm(t *testing.T) {
	t.Parallel()
	texts := make([]object, 0, 17)
	for range 15 {
		texts = append(texts, info(strings.Repeat("<&>", 1333), nil))
	}
	f := form(group(texts...), group(submit("send", nil)))
	raw, err := json.Marshal(f)
	require.NoError(t, err)
	require.Greater(t, len(raw), forms.MaxFormSize)
	parts, it := step(t, f).Next()
	assert.Nil(t, it)
	assert.Len(t, parts, 15)
}

// A text, a group and a button that a condition hides show once it holds,
// and what hides again is not sent.
func TestConditions(t *testing.T) {
	t.Parallel()
	hidden := group(input("text", "size", nil), info("In the group", nil))
	hidden["title"] = says("Hidden group")
	maps.Copy(hidden, when("kind", "b"))
	s := step(t, form(
		group(
			input("select", "kind", object{"options": []any{
				object{"id": "a", "label": says("A")}, object{"id": "b", "label": says("B")},
			}}),
			info("Only b", when("kind", "b")),
		),
		hidden,
		group(input("text", "end", nil)),
		group(submit("send", nil), submit("more", when("kind", "b"))),
	))
	_, it := s.Next()
	require.Equal(t, "kind", it.ID)
	s.Answer("kind", "a")
	parts, it := s.Next()
	assert.Empty(t, parts)
	require.Equal(t, "end", it.ID)
	assert.Len(t, s.Buttons(), 1)
	_, err := s.Check("more")
	require.ErrorIs(t, err, botforms.ErrNoButton)

	s.Answer("kind", "b")
	parts, it = s.Next()
	require.Len(t, parts, 2)
	assert.Equal(t, "Only b", parts[0].Item.Text["en_US"])
	assert.Equal(t, "Hidden group", parts[1].Group.Title["en_US"])
	require.Equal(t, "size", it.ID)
	s.Answer("size", "XL")
	parts, it = s.Next()
	assert.Nil(t, it)
	require.Len(t, parts, 1)
	assert.Equal(t, "In the group", parts[0].Item.Text["en_US"])
	assert.Len(t, s.Buttons(), 2)
	values, err := s.Check("more")
	require.NoError(t, err)
	assert.Equal(t, object{"kind": "b", "size": "XL"}, values)

	s.Answer("kind", "a")
	values, err = s.Check("send")
	require.NoError(t, err)
	assert.Equal(t, object{"kind": "a"}, values, "size is hidden")
	s.Answer("kind", "b")
	values, err = s.Check("send")
	require.NoError(t, err)
	assert.Equal(t, "XL", values["size"], "kept while hidden")
}

func TestPattern(t *testing.T) {
	t.Parallel()
	s := step(t, form(
		group(
			input("text", "code", object{"rules": object{"pattern": "[A-Z]{3}"}}),
			input("text", "other", object{
				"rules": object{"pattern": "[a-z]+"}, "messages": object{"pattern": says("Small\x1b[31m letters")},
			}),
		),
		group(submit("send", nil)),
	))
	for _, c := range [][2]string{{"abcd", "this is not written as expected"}, {"ABC", "Small letters"}} {
		_, it := s.Next()
		rule, err := s.Broken(it, c[0])
		require.NoError(t, err)
		assert.Equal(t, forms.RulePattern, rule)
		assert.Equal(t, c[1], s.Explain(it, rule))
	}
	s.Answer("code", "secret-value")
	_, err := s.Check("send")
	broken, ok := errors.AsType[*botforms.BrokenError](err)
	require.True(t, ok)
	assert.Equal(t, []string{"code: this is not written as expected"}, s.Wrong(broken))
	assert.NotContains(t, err.Error(), "secret-value")
}

func TestRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		lang, kind, typed string
		want              any
	}{
		{"en_US", "text", "  as is ", "  as is "},
		{"en_US", "text", "   ", nil},
		{"en_US", "email", " ada@example.com ", "ada@example.com"},
		{"en_US", "url", " https://example.com ", "https://example.com"},
		{"en_US", "phone", "+33 6 12.34-56 (78)", "+33612345678"},
		{"en_US", "number", "1 234.5", 1234.5},
		{"en_US", "number", "-3", -3.0},
		{"en_US", "number", "1,234", "refused"},
		{"en_US", "number", "0x10", "refused"},
		{"en_US", "number", "NaN", "refused"},
		{"en_US", "number", "1e400", "refused"},
		{"fr_FR", "number", "1\u202f234,5", 1234.5},
		{"fr_FR", "number", "2.5", 2.5},
		{"fr_FR", "number", "1,2,3", "refused"},
		{"en_US", "date", "2027-02-03", "2027-02-03"},
		{"en_US", "date", "tomorrow", "2027-01-05"},
		{"en_US", "date", "2027-02-30", "refused"},
		{"en_US", "date", "2h", "refused"},
		{"en_US", "time", "9:30", "09:30"},
		{"en_US", "time", "9h30", "09:30"},
		{"en_US", "time", "25:00", "refused"},
		{"en_US", "time", "tomorrow", "refused"},
		{"en_US", "time", "2h", "02:00"},
		{"en_US", "datetime", "2027-07-01 09:30", "2027-07-01T09:30:00+02:00"},
		{"en_US", "datetime", "tomorrow 9:30", "2027-01-05T09:30:00+01:00"},
		{"en_US", "datetime", "2027-07-01T09:30:00Z", "2027-07-01T09:30:00Z"},
		{"en_US", "datetime", "2027-07-01", "refused"},
	} {
		s, err := newStep(
			t,
			c.lang,
			"Europe/Paris",
			form(group(input(c.kind, "a", nil)), group(submit("send", nil))))
		require.NoError(t, err)
		at(t, s, "2027-01-04T09:00:00Z")
		_, it := s.Next()
		v, rule := s.Read(it, c.typed)
		if c.want == "refused" {
			assert.Equal(t, forms.RuleFormat, rule, "%s %q gave %v", c.kind, c.typed, v)
			assert.Contains(t, s.Explain(it, rule), s.Expects(it))
			continue
		}
		assert.Empty(t, rule, "%s %q", c.kind, c.typed)
		assert.Equal(t, c.want, v, "%s %q", c.kind, c.typed)
	}
}

// What the integration gave goes back as it was when it isn't changed.
func TestReadUnchanged(t *testing.T) {
	t.Parallel()
	const moment = "2027-07-01T09:30:15+09:00"
	s := step(t, form(group(input("datetime", "at", object{"value": moment})), group(submit("send", nil))))
	_, it := s.Next()
	v, rule := s.Read(it, s.Typed(it, moment))
	assert.Empty(t, rule)
	assert.Equal(t, moment, v)
}

// Opened again, a step has the values sent, and asks only what is wrong.
func TestValuesSent(t *testing.T) {
	t.Parallel()
	f := decoded(t, form(group(
		input("text", "name", object{"value": "Start"}),
		input("text", "note", object{"value": "Start"}),
		input("checkbox", "gift", nil),
		input("text", "to", object{"value": "Ada", "visible_if": object{"input": "gift", "equals": true}}),
	), group(submit("send", nil))))
	s, err := botforms.NewStep(testhelpers.Locale(t, "en_US"), &botforms.State{
		Form: f, TimeZone: "UTC", Values: object{"name": "Bob", "gift": false},
	})
	require.NoError(t, err)
	parts, it := s.Next()
	assert.Empty(t, parts)
	assert.Nil(t, it)
	values, err := s.Check("send")
	require.NoError(t, err)
	assert.Equal(t, object{"name": "Bob", "gift": false}, values, "note was emptied")
	s.Answer("gift", true)
	_, it = s.Next()
	require.NotNil(t, it)
	assert.Equal(t, "to", it.ID)
	assert.Equal(t, "Ada", s.Value(it), "never sent: it starts as the bot says")
	s.Again("name")
	_, it = s.Next()
	assert.Equal(t, "name", it.ID)
}

// A button that checks nothing lets everything be empty while asking; the
// others refuse it when pressed.
func TestUnchecked(t *testing.T) {
	t.Parallel()
	asked := group(input("text", "name", object{"required": true}))
	s := step(t, form(asked, group(submit("send", nil), submit("back", object{"validate": false}))))
	_, it := s.Next()
	rule, err := s.Broken(it, nil)
	require.NoError(t, err)
	assert.Empty(t, rule)
	_, err = s.Check("back")
	require.NoError(t, err)
	_, err = s.Check("send")
	require.Error(t, err)

	s = step(t, form(asked, group(submit("send", nil))))
	_, it = s.Next()
	rule, err = s.Broken(it, nil)
	require.NoError(t, err)
	assert.Equal(t, forms.RuleRequired, rule)
}

// The texts of the form replace bp's, but for what only the server knows.
func TestExplain(t *testing.T) {
	t.Parallel()
	s := step(t, form(group(input("text", "a", nil)), group(submit("send", nil))))
	one, two := 1, 2
	it := forms.Item{Type: forms.TypeNumber, Rules: &forms.Rules{
		MinLength: &one, MaxLength: &two, Min: 1.5, Max: 3.0, Step: 0.5, MinItems: &one, MaxItems: &two,
	}}
	for rule, want := range map[forms.Rule]string{
		forms.RuleRequired: "an answer is required", forms.RuleFormat: "expected a number: 1234.5",
		forms.RuleMinLength: "at least 1 character", forms.RuleMaxLength: "at most 2 characters",
		forms.RuleMin: "1.5 or more", forms.RuleMax: "3 or less",
		forms.RuleStep:     "a multiple of 0.5, counted from 1.5",
		forms.RuleMinItems: "choose at least 1", forms.RuleMaxItems: "choose at most 2",
		"later": "this value is refused (later)",
	} {
		assert.Equal(t, want, s.Explain(&it, rule))
	}
	it.Messages = map[forms.Rule]forms.Text{}
	for _, rule := range []forms.Rule{
		forms.RuleRequired, forms.RuleNotFound, forms.RuleBotAccess, forms.RuleUnknown,
	} {
		it.Messages[rule] = forms.Text{"en_US": "Mine"}
	}
	assert.Equal(t, "Mine", s.Explain(&it, forms.RuleRequired))
	for _, rule := range []forms.Rule{forms.RuleNotFound, forms.RuleBotAccess, forms.RuleUnknown} {
		assert.NotEqual(t, "Mine", s.Explain(&it, rule))
	}
	day := forms.Item{Type: forms.TypeDate, Rules: &forms.Rules{Min: "today", Max: "2027-02-01"}}
	assert.Equal(t, "today or later", s.Explain(&day, forms.RuleMin))
	assert.Equal(t, "2027-02-01 or earlier", s.Explain(&day, forms.RuleMax))
}

func TestSay(t *testing.T) {
	t.Parallel()
	text := map[string]string{"en_US": "Hi\x1b[31m\n\u202ethere", "fr_FR": "Salut"}
	assert.Equal(t, "Hi there", botforms.Say(testhelpers.Locale(t, "en_US"), text))
	assert.Equal(t, "Hi\nthere", botforms.SayLines(testhelpers.Locale(t, "en_US"), text))
	assert.Equal(t, "Salut", botforms.Say(testhelpers.Locale(t, "fr_FR"), text))
	assert.Empty(t, botforms.Say(testhelpers.Locale(t, "fr_FR"), nil))
}
