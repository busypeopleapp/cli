package botforms

import (
	"maps"
	"slices"

	"busypeople.tech/server/pkg/integration/forms"

	"busypeople.tech/cli/internal/conversation"
)

// Explain says what is wrong with an input, whose rule is broken: with the
// text of the form when it has one, but for the rules only the server knows.
func (s *Step) Explain(it *forms.Item, rule forms.Rule) string {
	loc := s.loc
	switch rule { //nolint:exhaustive // The others are below.
	case forms.RuleNotFound:
		return loc.Get("you can't see what is chosen, or it is gone: choose again")
	case forms.RuleBotAccess:
		return loc.Get("the bot can't see what is chosen: choose something else")
	case forms.RuleUnknown:
		return loc.Get("the form has no such input")
	}
	if text := Say(loc, it.Messages[rule]); text != "" {
		return text
	}
	rules := it.Rules
	if rules == nil {
		rules = &forms.Rules{}
	}
	switch rule { //nolint:exhaustive // The others are above.
	case forms.RuleRequired:
		if it.Type == forms.TypeCheckbox {
			return loc.Get("yes is needed to go on")
		}
		return loc.Get("an answer is required")
	case forms.RuleFormat:
		if expected := s.Expects(it); expected != "" {
			return loc.Get("expected %s", expected)
		}
		return loc.Get("this is not a value it takes")
	case forms.RuleMinLength:
		n := deref(rules.MinLength)
		return loc.GetN("at least %d character", "at least %d characters", n, n)
	case forms.RuleMaxLength:
		n := forms.MaxTextLength
		if rules.MaxLength != nil {
			n = *rules.MaxLength
		}
		return loc.GetN("at most %d character", "at most %d characters", n, n)
	case forms.RulePattern:
		return loc.Get("this is not written as expected")
	case forms.RuleMin:
		return s.least(it, rules.Min)
	case forms.RuleMax:
		return s.most(it, rules.Max)
	case forms.RuleStep:
		from, _ := rules.Min.(float64)
		if from != 0 {
			return loc.Get("a multiple of %s, counted from %s", s.Typed(it, rules.Step), s.Typed(it, from))
		}
		return loc.Get("a multiple of %s", s.Typed(it, rules.Step))
	case forms.RuleMinItems:
		n := deref(rules.MinItems)
		return loc.Get("choose at least %d", n)
	case forms.RuleMaxItems:
		n := forms.MaxOptions
		if rules.MaxItems != nil {
			n = *rules.MaxItems
		}
		return loc.Get("choose at most %d", n)
	}
	return loc.Get("this value is refused (%s)", string(rule))
}

// Wrong says what is wrong with each input of a *BrokenError, by input, in
// the order of the form: "day: an answer is required". It never has the
// values.
func (s *Step) Wrong(broken *BrokenError) []string {
	var lines []string
	left := maps.Clone(broken.Fields)
	for _, it := range s.inputs() {
		if rules := left[it.ID]; len(rules) > 0 {
			lines = append(lines, it.ID+": "+s.Explain(&it, rules[0]))
		}
		delete(left, it.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(left)) {
		for _, rule := range left[id] {
			lines = append(lines, conversation.Clean(id)+": "+
				s.Explain(&forms.Item{}, rule))
		}
	}
	return lines
}

func (s *Step) least(it *forms.Item, bound any) string {
	switch bound {
	case forms.Today:
		return s.loc.Get("today or later")
	case forms.Now:
		return s.loc.Get("now or later")
	}
	if it.Type != forms.TypeNumber {
		return s.loc.Get("%s or later", s.Typed(it, bound))
	}
	return s.loc.Get("%s or more", s.Typed(it, bound))
}

func (s *Step) most(it *forms.Item, bound any) string {
	switch bound {
	case forms.Today:
		return s.loc.Get("today or earlier")
	case forms.Now:
		return s.loc.Get("now or earlier")
	}
	if it.Type != forms.TypeNumber {
		return s.loc.Get("%s or earlier", s.Typed(it, bound))
	}
	return s.loc.Get("%s or less", s.Typed(it, bound))
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
