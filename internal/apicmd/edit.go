package apicmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/tailscale/hujson"

	"busypeople.tech/cli/internal/i18n"
)

// ErrNothingToSend is an edited body left empty: nothing is sent.
var ErrNothingToSend = errors.New("nothing to send")

// Editing is a body to write in the editor.
type Editing struct {
	// Template is what the file holds first.
	Template string
	// Dir is where the file is made; the system's temporary folder when
	// empty.
	Dir string
	// Open opens the file in the editor and waits for it to quit.
	Open func(ctx context.Context, path string) error
	// Check returns what is wrong in the body, decoded with
	// json.Decoder.UseNumber; nil when it can be sent.
	Check func(value any) []string
	// Locale writes the problems.
	Locale i18n.Locale
}

// Edit has the user write a body in the editor, and returns it as
// compact JSON once it is valid JSON (comments and trailing commas
// allowed) that Check accepts. Otherwise the editor opens again, the
// problems written at the top of the file. A file left without JSON is
// ErrNothingToSend.
func Edit(ctx context.Context, e Editing) ([]byte, error) {
	f, err := os.CreateTemp(e.Dir, "bp-body-*.jsonc")
	if err != nil {
		return nil, fmt.Errorf("failed to create the body's file: %w", err)
	}
	path := f.Name()
	defer func() { _ = os.Remove(path) }()
	_, err = f.WriteString(e.Template)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("failed to write the body's file: %w", err)
	}
	for {
		if err = e.Open(ctx, path); err != nil {
			return nil, err
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read the body's file: %w", readErr)
		}
		text := stripProblems(string(data))
		body, problems, empty := ParseBody(text, e.Check)
		switch {
		case empty:
			return nil, ErrNothingToSend
		case len(problems) == 0:
			return body, nil
		}
		if err = os.WriteFile(path, []byte(e.problemsHeader(problems)+text), 0o600); err != nil {
			return nil, fmt.Errorf("failed to write the body's file: %w", err)
		}
	}
}

// ParseBody reads a body written by the user, in JSON with comments and
// trailing commas: compact JSON, or what is wrong with it (check's
// problems included, check may be nil), or empty when it holds no JSON at
// all.
func ParseBody(text string, check func(value any) []string) ([]byte, []string, bool) {
	value, parseErr := hujson.Parse([]byte(text))
	if parseErr != nil {
		if strings.TrimSpace(stripComments(text)) == "" {
			return nil, nil, true
		}
		return nil, []string{parseErr.Error()}, false
	}
	value.Standardize()
	var compact bytes.Buffer
	if compactErr := json.Compact(&compact, value.Pack()); compactErr != nil {
		return nil, []string{compactErr.Error()}, false
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(compact.Bytes()))
	decoder.UseNumber()
	if decodeErr := decoder.Decode(&decoded); decodeErr != nil {
		return nil, []string{decodeErr.Error()}, false
	}
	if check != nil {
		if problems := check(decoded); len(problems) > 0 {
			return nil, problems, false
		}
	}
	return compact.Bytes(), nil, false
}

// problemPrefix starts the lines Edit writes at the top of the file.
const problemPrefix = "//! "

// problemsHeader writes the problems as the comment lines at the top of
// the file.
func (e Editing) problemsHeader(problems []string) string {
	var b strings.Builder
	b.WriteString(problemPrefix)
	b.WriteString(e.Locale.Get("This body can't be sent yet:"))
	b.WriteString("\n")
	for _, p := range problems {
		b.WriteString(problemPrefix)
		b.WriteString("  - ")
		b.WriteString(strings.ReplaceAll(p, "\n", " "))
		b.WriteString("\n")
	}
	b.WriteString(problemPrefix)
	b.WriteString(e.Locale.Get("Fix it, then save and quit; empty the file to send nothing."))
	b.WriteString("\n")
	return b.String()
}

// stripProblems removes the problems Edit wrote at the top of text.
func stripProblems(text string) string {
	for strings.HasPrefix(text, problemPrefix) {
		_, rest, found := strings.Cut(text, "\n")
		if !found {
			return ""
		}
		text = rest
	}
	return text
}

// stripComments removes the // comment lines of text, to tell whether
// anything else is left.
func stripComments(text string) string {
	var b strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}
