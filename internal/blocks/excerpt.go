package blocks

import (
	"context"
	"regexp"
	"strings"
)

const (
	// excerptMarks are the marks the server puts around the words found.
	excerptMarks = "\u0002\u0003"
	// cut stands for what an excerpt left out of a reference.
	cut = "…"

	// marksHere are marks, maybe: searching "member" puts some in the link
	// of every mention.
	marksHere = `[` + excerptMarks + `]*`
	// excerptKind is the kind of a reference.
	excerptKind = marksHere + `(` + KindMember + `|` + KindGroup + `|` + KindPage + `|` + KindTask + `|` +
		KindProject + `|` + KindFile + `|` + KindMessage + `|` + KindEvent + `)` + marksHere
	// excerptTarget is a kind and a whole id, an occurrence's time after an
	// event's. An excerpt that ends there lacks the parenthesis.
	excerptTarget = excerptKind + `:((?:` + marksHere + `[0-9a-fA-F-]){36}(?:/[^)\s]*)?)` + marksHere + `(?:\)|$)`
)

var (
	// excerptWhole is a reference as the server indexes it, short:
	// [@member](member:<id>).
	excerptWhole = regexp.MustCompile(`!?\[([^\[\]]*)\]\(` + excerptTarget)
	// excerptStart is one whose start is cut: member](member:<id>), or
	// member:<id>).
	excerptStart = regexp.MustCompile(`^(?:([^\[\]()]*)\]\()?` + excerptTarget)
	// excerptIDEnd is the end of an id, all an excerpt starts with of a
	// reference: a539-6ee1e96f0b45).
	excerptIDEnd = regexp.MustCompile(`^(?:` + marksHere + `[0-9a-fA-F-]){12,35}` + marksHere + `\)`)
	// excerptEnd is one whose end is cut: [$task](task, [$task](task:0199.
	excerptEnd = regexp.MustCompile(`!?\[([^\[\]]*)\]\(` + excerptKind + `(?::[^)\s]*)?$`)
	// excerptTextEnd is one cut in its text: [@member.
	excerptTextEnd = regexp.MustCompile(`\[([@#$%])` + excerptKind + `$`)
)

// Excerpts are excerpts, the texts a search found, with the names of what
// they refer to instead of the links to it: @Ada Lovelace, #124 Ship the
// cart. A search cuts its excerpts anywhere: a reference without its whole
// id is @…. The marks around the words found stay, but in references.
func Excerpts(ctx context.Context, src Source, excerpts []string) []string {
	r := &renderer{ctx: ctx, src: src}
	var refs []Ref
	seen := map[Ref]bool{}
	for _, e := range excerpts {
		for _, re := range []*regexp.Regexp{excerptWhole, excerptStart} {
			for _, m := range re.FindAllStringSubmatch(e, -1) {
				ref := Ref{Kind: m[2], ID: Unmarked(m[3])}
				if ref.Kind != KindFile && !seen[ref] {
					seen[ref] = true
					refs = append(refs, ref)
				}
			}
		}
	}
	if len(refs) > 0 {
		src.Prefetch(ctx, refs)
	}
	named := make([]string, len(excerpts))
	for i, e := range excerpts {
		named[i] = r.excerpt(e)
	}
	return named
}

// Unmarked is an excerpt without the marks around the words found.
func Unmarked(excerpt string) string {
	return strings.NewReplacer("\u0002", "", "\u0003", "").Replace(excerpt)
}

// excerpt is an excerpt with its references named.
func (r *renderer) excerpt(e string) string {
	named := func(re *regexp.Regexp) func(string) string {
		return func(found string) string {
			m := re.FindStringSubmatch(found)
			return r.excerptName(Unmarked(m[1]), m[2], Unmarked(m[3]))
		}
	}
	// The start first: naming the others leaves nothing it could match.
	e = excerptStart.ReplaceAllStringFunc(e, named(excerptStart))
	e = excerptIDEnd.ReplaceAllString(e, cut)
	e = excerptWhole.ReplaceAllStringFunc(e, named(excerptWhole))
	e = excerptEnd.ReplaceAllStringFunc(e, func(found string) string {
		text := Unmarked(excerptEnd.FindStringSubmatch(found)[1])
		if !genericTexts[text] {
			return text
		}
		return strings.TrimRight(text, "abcdefghijklmnopqrstuvwxyz") + cut
	})
	return excerptTextEnd.ReplaceAllString(e, "${1}"+cut)
}

// excerptName is what an excerpt shows of a reference: the name of what it
// names, after the text its author gave it, if any; text alone when
// nothing has that id anymore.
func (r *renderer) excerptName(text, kind, id string) string {
	if kind == KindFile {
		if text == "" {
			return cut
		}
		return text
	}
	generic := text == "" || text == kind || genericTexts[text]
	name, found := r.linkName(kind, id)
	switch {
	case !found && generic:
		return triggers[kind] + kind
	case !found:
		return text
	case !generic:
		return text + " (" + name + ")"
	}
	return name
}

// triggers are the characters before the kind in the text of a mention.
var triggers = map[string]string{
	KindMember: "@", KindGroup: "@", KindPage: "#", KindTask: "$", KindProject: "%",
}
