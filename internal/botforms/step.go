package botforms

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"busypeople.tech/server/pkg/integration/forms"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"

	_ "time/tzdata" // Windows has no time zones of its own to load.
)

// ErrNoButton is a button the form doesn't show.
var ErrNoButton = errors.New("no such button")

// Step is one step of a form being filled in: its description, and the
// answers so far. It is kept in memory only.
type Step struct {
	// Unsent is that answers were given since the form was last sent.
	Unsent bool

	// Clock is the moment, for the rules that follow it: time.Now.
	Clock func() time.Time

	loc  i18n.Locale
	form *forms.Form
	zone *time.Location
	// marked is form with an id for each item, to tell them apart among
	// those visible; groups are the group of each.
	marked forms.Form
	groups map[string]int
	values map[string]any
	// told are the inputs asked, and the groups and texts shown.
	told map[string]bool
}

// Part is something of a form to show: a group's title and description, or
// an item.
type Part struct {
	Group *forms.Group
	Item  *forms.Item
}

// NewStep reads the step of the form s, with the values last sent. A form of
// another version, or with a type this bp doesn't know, is an error that
// says to update it.
func NewStep(loc i18n.Locale, s *State) (*Step, error) {
	raw, err := json.Marshal(s.Form)
	if err != nil {
		return nil, fmt.Errorf("failed to read the form: %w", err)
	}
	form, err := forms.Parse(raw, forms.MaxFormSize)
	if err != nil {
		return nil, loc.Errorf("this bp can't show this form: update bp to open it, or use the web app")
	}
	zone, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		return nil, loc.Errorf("this bp doesn't know the time zone %s of the form: update bp", s.TimeZone)
	}
	step := &Step{
		Clock: time.Now, loc: loc, form: form, zone: zone, marked: *form, groups: map[string]int{},
		values: map[string]any{}, told: map[string]bool{},
	}
	step.mark()
	shown := map[string]bool{}
	if s.Values != nil {
		if raw, err = json.Marshal(s.Values); err != nil {
			return nil, fmt.Errorf("failed to read the values of the form: %w", err)
		}
		shown = form.Shown(raw)
	}
	for _, it := range step.inputs() {
		v, given := s.Values[it.ID]
		if !shown[it.ID] {
			// Never sent: it starts as the integration says.
			v, given = it.Value, it.Value != nil
		}
		if given {
			step.values[it.ID] = v
		}
	}
	if s.Values != nil {
		step.settle()
		step.Again(slices.Collect(maps.Keys(s.Errors))...)
	}
	return step, nil
}

// Form is the description of the step.
func (s *Step) Form() *forms.Form { return s.form }

// Now is the moment in the time zone of the form.
func (s *Step) Now() time.Time { return s.Clock().In(s.zone) }

// Zone is the name of the time zone of the form.
func (s *Step) Zone() string { return s.zone.String() }

// Visible is the form with only what the answers so far show.
func (s *Step) Visible() forms.Form { return s.form.Visible(s.json()) }

// Next gives what to show, then the input to ask, both in the order of the
// form and once each; no input when all are answered.
func (s *Step) Next() ([]Part, *forms.Item) {
	var parts []Part
	for _, g := range s.marked.Visible(s.json()).Groups {
		for _, it := range g.Items {
			if s.told[it.ID] || it.Type == forms.TypeSubmit || it.Type == forms.TypeCancel {
				continue
			}
			n := s.groups[it.ID]
			if name := groupName(n); !s.told[name] {
				s.told[name] = true
				if len(g.Title)+len(g.Description) > 0 {
					parts = append(parts, Part{Group: &s.form.Groups[n]})
				}
			}
			s.told[it.ID] = true
			if it.Type.Input() && !it.Readonly {
				return parts, &it
			}
			parts = append(parts, Part{Item: &it})
		}
	}
	return parts, nil
}

// Inputs are the inputs shown that the person fills in.
func (s *Step) Inputs() []forms.Item {
	return s.shown(func(it *forms.Item) bool { return it.Type.Input() && !it.Readonly })
}

// Buttons are the buttons shown, but the one that cancels.
func (s *Step) Buttons() []forms.Item {
	return s.shown(func(it *forms.Item) bool { return it.Type == forms.TypeSubmit })
}

// Value is the answer to an input; nil without one.
func (s *Step) Value(it *forms.Item) any {
	if it.Readonly {
		return it.Value
	}
	return s.values[it.ID]
}

// Answer keeps the answer to an input; nil for none.
func (s *Step) Answer(id string, v any) {
	s.Unsent = true
	if v == nil {
		delete(s.values, id)
		return
	}
	s.values[id] = v
}

// Again makes Next ask inputs again.
func (s *Step) Again(ids ...string) {
	for _, id := range ids {
		delete(s.told, id)
	}
}

// Broken gives the first rule that v, the answer to an input, breaks; empty
// for none. An input left empty is only refused when no button takes it so:
// it is asked again when one that checks the answers is pressed.
func (s *Step) Broken(it *forms.Item, v any) (forms.Rule, error) {
	alone := *it
	alone.VisibleIf = nil
	values := map[string]any{}
	if v != nil {
		values[it.ID] = v
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("failed to check an answer: %w", err)
	}
	const button = "send"
	res, err := forms.Form{Groups: []forms.Group{{Items: []forms.Item{
		alone, {Type: forms.TypeSubmit, ID: button},
	}}}}.Check(forms.Submission{Button: button, Values: raw, Now: s.Now()})
	if err != nil {
		return "", s.checkError(err)
	}
	rules := res.Broken[it.ID]
	if len(rules) == 0 || rules[0] == forms.RuleRequired && s.lenient() {
		return "", nil
	}
	return rules[0], nil
}

// Check checks the answers for a button as the server does, and
// gives the values to send: what is hidden, empty or read-only is left out.
// Answers that break the rules are a *BrokenError, a button the form doesn't
// show is ErrNoButton.
func (s *Step) Check(button string) (map[string]any, error) {
	return s.CheckValues(button, s.json())
}

// CheckValues is Check for values given as a JSON object, by input.
func (s *Step) CheckValues(button string, raw []byte) (map[string]any, error) {
	res, err := s.form.Check(forms.Submission{Button: button, Values: raw, Now: s.Now()})
	if err != nil {
		return nil, s.checkError(err)
	}
	if len(res.Broken) > 0 {
		return nil, &BrokenError{Fields: res.Broken}
	}
	for _, it := range s.inputs() {
		if it.Readonly {
			delete(res.Values, it.ID)
		}
	}
	return res.Values, nil
}

// Say is a text of an integration in the language of loc, else in English,
// on one line and safe for a terminal.
func Say(loc i18n.Locale, t map[string]string) string {
	return conversation.Clean(said(loc, t))
}

// SayLines is Say, its lines kept.
func SayLines(loc i18n.Locale, t map[string]string) string {
	return conversation.CleanLines(said(loc, t))
}

func (s *Step) checkError(err error) error {
	if errors.Is(err, forms.ErrNoSuchButton) {
		return ErrNoButton
	}
	return s.loc.Errorf("the values must be a JSON object, by input, of at most %d KiB", forms.MaxValuesSize>>10)
}

// mark gives an id to the items that have none, which no input can have.
func (s *Step) mark() {
	s.marked.Groups = slices.Clone(s.form.Groups)
	for n := range s.marked.Groups {
		g := &s.marked.Groups[n]
		g.Items = slices.Clone(g.Items)
		for i := range g.Items {
			if g.Items[i].ID == "" {
				g.Items[i].ID = groupName(n) + "." + strconv.Itoa(i)
			}
			s.groups[g.Items[i].ID] = n
		}
	}
}

// settle takes all that is shown as told and answered.
func (s *Step) settle() {
	for {
		if _, it := s.Next(); it == nil {
			return
		}
	}
}

// lenient tells whether a button of the form takes answers unchecked.
func (s *Step) lenient() bool {
	for _, g := range s.form.Groups {
		for _, it := range g.Items {
			if it.Validate != nil && !*it.Validate {
				return true
			}
		}
	}
	return false
}

func (s *Step) inputs() []forms.Item {
	var list []forms.Item
	for _, g := range s.form.Groups {
		for _, it := range g.Items {
			if it.Type.Input() {
				list = append(list, it)
			}
		}
	}
	return list
}

func (s *Step) shown(keep func(it *forms.Item) bool) []forms.Item {
	var list []forms.Item
	for _, g := range s.Visible().Groups {
		for i := range g.Items {
			if keep(&g.Items[i]) {
				list = append(list, g.Items[i])
			}
		}
	}
	return list
}

func (s *Step) json() []byte {
	raw, err := json.Marshal(s.values)
	if err != nil {
		return nil // Never: they are texts, numbers, booleans and lists.
	}
	return raw
}

func groupName(n int) string { return "#" + strconv.Itoa(n) }

func said(loc i18n.Locale, t map[string]string) string {
	if text := t[loc.Code()]; text != "" {
		return text
	}
	return t[i18n.SourceLocale]
}
