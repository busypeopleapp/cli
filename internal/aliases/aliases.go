// Package aliases expands the user's shortcuts (bp alias): bp mine runs
// what the alias mine stands for, with the words typed after it.
package aliases

import (
	"errors"
	"regexp"
	"strings"
)

// ErrUnclosedQuote is an expansion with a quote left open.
var ErrUnclosedQuote = errors.New("unclosed quote")

// ValidName tells whether name can be an alias: letters, digits, - and _,
// not starting with -.
func ValidName(name string) bool {
	return nameShape.MatchString(name)
}

// Split splits an expansion into words as a shell does: spaces separate
// them, single and double quotes group them, and a backslash escapes the
// next character, except between single quotes.
func Split(s string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escaped {
		return nil, ErrUnclosedQuote
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}

// Expand returns args (os.Args) with the argument at replaced by the words
// of its alias, when it is one and no command has that name (isCommand).
// Only that argument is expanded, and only once.
func Expand(args []string, at int, aliases map[string]string, isCommand func(name string) bool) ([]string, error) {
	if at < 1 || at >= len(args) || isCommand(args[at]) {
		return args, nil
	}
	expansion, ok := aliases[args[at]]
	if !ok {
		return args, nil
	}
	words, err := Split(expansion)
	if err != nil {
		return nil, err
	}
	expanded := make([]string, 0, len(args)+len(words))
	expanded = append(expanded, args[:at]...)
	expanded = append(expanded, words...)
	return append(expanded, args[at+1:]...), nil
}

var nameShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
