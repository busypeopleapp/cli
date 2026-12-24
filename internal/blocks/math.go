package blocks

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// mathFence is the line before and after a math block.
const mathFence = "$$"

// mathCloses matches a text holding the end of a math block.
var mathCloses = regexp.MustCompile(`(?m)^[ \t]*\$\$[ \t]*\r?$`)

// inlineMath writes the formulas of s, $x^2$, in Unicode: x². One that
// Unicode can't write keeps its LaTeX. As the server reads them, a formula
// has no space inside its dollars and no digit after them, so that prices
// stay text.
func inlineMath(s string) string {
	if strings.Count(s, "$") < 2 {
		return s
	}
	var b strings.Builder
	for {
		start, end, ok := nextFormula(s)
		if !ok {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		if text, known := unicodeMath(s[start+1 : end]); known {
			b.WriteString(text)
		} else {
			b.WriteString(s[start : end+1])
		}
		s = s[end+1:]
	}
}

// nextFormula finds the first formula of s: where its dollars are.
func nextFormula(s string) (int, int, bool) {
	for start := 0; start < len(s); start++ {
		if s[start] == '\\' {
			start++
			continue
		}
		if s[start] != '$' || !opensFormula(s, start) {
			continue
		}
		for end := start + 1; end < len(s); end++ {
			if s[end] == '\\' {
				end++
				continue
			}
			if s[end] == '$' {
				if closesFormula(s, end) {
					return start, end, true
				}
				break
			}
		}
	}
	return 0, 0, false
}

// opensFormula tells whether the dollar at i may start a formula: not one
// of a word or a link's address, nor followed by a space or a dollar.
func opensFormula(s string, i int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	after, _ := utf8.DecodeRuneInString(s[i+1:])
	return i+1 < len(s) && !unicode.IsSpace(after) && after != '$' &&
		(i == 0 || !unicode.IsLetter(before) && !unicode.IsDigit(before) && !strings.ContainsRune("$/=&?", before))
}

// closesFormula tells whether the dollar at i may end a formula.
func closesFormula(s string, i int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	after, _ := utf8.DecodeRuneInString(s[i+1:])
	return !unicode.IsSpace(before) && !unicode.IsDigit(after) && after != '$'
}

// unicodeMath is the LaTeX formula tex in Unicode, as Markdown text; ok is
// false when it holds anything Unicode can't write on a line.
func unicodeMath(tex string) (string, bool) {
	m := &mathReader{rest: tex, ok: true}
	text := strings.Join(strings.Fields(m.until("")), " ")
	return mathEscaper.Replace(text), m.ok && text != ""
}

// mathEscaper keeps the characters of Markdown's syntax a formula may hold
// as text.
var mathEscaper = strings.NewReplacer("_", `\_`, "<", `\<`, "[", `\[`, "]", `\]`, "`", "\\`")

// mathReader reads a formula; ok turns false at what it can't write.
type mathReader struct {
	rest string
	ok   bool
}

// until reads up to end, which it takes, or up to the end of the formula
// when end is empty.
func (m *mathReader) until(end string) string {
	var b strings.Builder
	for m.ok && m.rest != "" {
		if end != "" && strings.HasPrefix(m.rest, end) {
			m.rest = m.rest[len(end):]
			return b.String()
		}
		b.WriteString(m.next())
	}
	if end != "" {
		m.ok = false
	}
	return b.String()
}

// next reads one item: a character, a group, a command, or a script.
func (m *mathReader) next() string {
	r, size := utf8.DecodeRuneInString(m.rest)
	m.rest = m.rest[size:]
	switch r {
	case '{':
		return m.until("}")
	case '\\':
		return m.command()
	case '^':
		return m.script(superscripts)
	case '_':
		return m.script(subscripts)
	case '}', '&', '#', '%', '$':
		m.ok = false
	case '-':
		return "−"
	case '*':
		return "∗"
	case '|':
		// A bar of its own, which no table takes for its own.
		return "∣"
	case '~':
		return " "
	case '\'':
		return "′"
	}
	return string(r)
}

// argument reads a command's argument: a group or one item.
func (m *mathReader) argument() string {
	m.rest = strings.TrimLeft(m.rest, " ")
	if m.rest == "" {
		m.ok = false
		return ""
	}
	return strings.TrimSpace(m.next())
}

// script reads an exponent or index, each of its characters in letters.
func (m *mathReader) script(letters map[rune]rune) string {
	var b strings.Builder
	arg := m.argument()
	for _, r := range arg {
		small, ok := letters[r]
		if !ok {
			m.ok = false
			return ""
		}
		b.WriteRune(small)
	}
	if arg == "" {
		m.ok = false
	}
	return b.String()
}

// command reads what follows a backslash.
func (m *mathReader) command() string {
	n := strings.IndexFunc(m.rest, func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) })
	if n < 0 {
		n = len(m.rest)
	}
	if n == 0 {
		return m.symbol()
	}
	name := m.rest[:n]
	m.rest = m.rest[n:]
	if s, ok := mathSymbols[name]; ok {
		return s
	}
	if mathFunctions[name] {
		return name + m.spaceAfter()
	}
	if mark, ok := mathAccents[name]; ok {
		arg := m.argument()
		if utf8.RuneCountInString(arg) != 1 {
			m.ok = false
		}
		return arg + mark
	}
	switch name {
	case "left", "right", "displaystyle", "textstyle", "limits", "big", "Big":
		return ""
	case "text", "textrm", "mathrm", "operatorname", "mathbf", "mathit":
		return m.verbatim(name)
	case "mathbb":
		return m.script(doubleStruck)
	case "frac", "dfrac", "tfrac":
		over := grouped(m.argument())
		return over + "/" + grouped(m.argument())
	case "sqrt":
		return m.root()
	}
	m.ok = false
	return ""
}

// symbol reads a command that is no word: an escaped character, a space.
func (m *mathReader) symbol() string {
	if m.rest == "" {
		m.ok = false
		return ""
	}
	r, size := utf8.DecodeRuneInString(m.rest)
	m.rest = m.rest[size:]
	switch r {
	case ',', ';', ':', ' ':
		return " "
	case '!':
		return ""
	case '{', '}', '%', '$', '#', '&', '_':
		return string(r)
	case '|':
		return "‖"
	}
	m.ok = false
	return ""
}

// verbatim reads the group of a text command, its characters as they are
// but in the commands that hold math.
func (m *mathReader) verbatim(name string) string {
	if !strings.HasPrefix(name, "text") {
		return m.argument()
	}
	text, rest, ok := strings.Cut(strings.TrimPrefix(m.rest, "{"), "}")
	if !strings.HasPrefix(m.rest, "{") || !ok || strings.ContainsAny(text, `\{$*|`) {
		m.ok = false
		return ""
	}
	m.rest = rest
	return text
}

// root reads a square root, or one of an index 3 or 4.
func (m *mathReader) root() string {
	sign := "√"
	if index, rest, ok := strings.Cut(m.rest, "]"); ok && strings.HasPrefix(index, "[") {
		if sign, ok = map[string]string{"[2": "√", "[3": "∛", "[4": "∜"}[index]; !ok {
			m.ok = false
		}
		m.rest = rest
	}
	return sign + grouped(m.argument())
}

// spaceAfter is the space between a function's name and a letter or digit.
func (m *mathReader) spaceAfter() string {
	r, _ := utf8.DecodeRuneInString(m.rest)
	if r == '\\' || unicode.IsLetter(r) || unicode.IsDigit(r) {
		return " "
	}
	return ""
}

// grouped is s in parentheses, unless it is one number or letter with its
// scripts and marks.
func grouped(s string) string {
	letters, digits, others := 0, 0, 0
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r), isScript(r):
		case unicode.IsLetter(r):
			letters++
		case unicode.IsDigit(r), r == '.':
			digits++
		default:
			others++
		}
	}
	if others == 0 && (letters <= 1 && digits == 0 || letters == 0) {
		return s
	}
	return "(" + s + ")"
}

// isScript tells whether r is an exponent or an index.
func isScript(r rune) bool {
	return scriptRunes[r]
}
