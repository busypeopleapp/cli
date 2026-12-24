package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/i18n"
)

// ManPages is the manual of bp, in English: bp.1, then one page per
// top-level command (bp-tasks.1) with its subcommands. version and date
// (2026-12-24) are those of the release.
func ManPages(version, date string, commands ...CommandFunc) ([]Page, error) {
	loc, root, err := documentedRoot(commands)
	if err != nil {
		return nil, err
	}
	m := &manual{loc: loc, version: version, date: date}
	top := root.VisibleCommands()
	pages := []Page{{Name: Name + ".1", Text: m.root(root, top)}}
	for _, cmd := range top {
		pages = append(pages, Page{Name: manName(cmd) + ".1", Text: m.command(cmd)})
	}
	return pages, nil
}

type manual struct {
	loc           i18n.Locale
	version, date string
}

func manName(cmd *cli.Command) string { return strings.Join([]string{Name, cmd.Name}, "-") }

func (m *manual) root(root *cli.Command, top []*cli.Command) string {
	var b strings.Builder
	m.header(&b, Name, root)
	_, _ = fmt.Fprintf(&b, ".SH COMMANDS\n")
	for _, cmd := range top {
		_, _ = fmt.Fprintf(&b, ".TP\n.BR %s (1)\n%s\n", roff(manName(cmd)), roffLines(cmd.Usage))
	}
	m.flags(&b, ".SH GLOBAL OPTIONS\n", root.VisibleFlags())
	_, _ = fmt.Fprintf(&b, ".SH SEE ALSO\nGuides and examples: %s\n", roff(docsURL(m.loc)))
	return b.String()
}

func (m *manual) command(cmd *cli.Command) string {
	var b strings.Builder
	m.header(&b, manName(cmd), cmd)
	m.flags(&b, ".SH OPTIONS\n", cmd.VisibleFlags())
	if subs := cmd.VisibleCommands(); len(subs) > 0 {
		b.WriteString(".SH COMMANDS\n")
		for _, sub := range subs {
			m.subcommand(&b, sub, strings.Join([]string{Name, cmd.Name}, " "))
		}
	}
	_, _ = fmt.Fprintf(&b, ".SH SEE ALSO\n.BR %s (1),\nfor the global options, which every command takes.\n", Name)
	return b.String()
}

// header writes the title of the page name, about cmd, up to its
// description.
func (m *manual) header(b *strings.Builder, name string, cmd *cli.Command) {
	path := strings.Replace(name, "-", " ", 1)
	_, _ = fmt.Fprintf(
		b,
		".TH \"%s\" \"1\" \"%s\" \"bp %s\" \"BusyPeople\"\n",
		strings.ToUpper(roff(name)),
		m.date,
		m.version,
	)
	// No hyphenation, no justified lines: names and flags stay as typed.
	b.WriteString(".nh\n.ad l\n")
	_, _ = fmt.Fprintf(b, ".SH NAME\n%s \\- %s\n", roff(name), roff(strings.Join(strings.Fields(cmd.Usage), " ")))
	_, _ = fmt.Fprintf(b, ".SH SYNOPSIS\n.B %s\n", roff(usageLine(m.loc, cmd, path)))
	if len(cmd.Aliases) > 0 {
		_, _ = fmt.Fprintf(b, ".PP\nShort: %s\n", roff(aliasesOf(Name, cmd)))
	}
	if cmd.Description != "" {
		_, _ = fmt.Fprintf(b, ".SH DESCRIPTION\n%s\n", roffLines(cmd.Description))
	}
}

func (m *manual) subcommand(b *strings.Builder, cmd *cli.Command, parent string) {
	path := strings.Join([]string{parent, cmd.Name}, " ")
	_, _ = fmt.Fprintf(b, ".SS \"%s\"\n%s\n", quoted(roff(path)), roffLines(cmd.Usage))
	_, _ = fmt.Fprintf(b, ".PP\n.B %s\n", roff(usageLine(m.loc, cmd, path)))
	if len(cmd.Aliases) > 0 {
		_, _ = fmt.Fprintf(b, ".PP\nShort: %s\n", roff(aliasesOf(parent, cmd)))
	}
	if cmd.Description != "" {
		_, _ = fmt.Fprintf(b, ".PP\n%s\n", roffLines(cmd.Description))
	}
	m.flags(b, "", cmd.VisibleFlags())
	for _, sub := range cmd.VisibleCommands() {
		m.subcommand(b, sub, path)
	}
}

// flags writes flags, but help, under heading when there are any.
func (m *manual) flags(b *strings.Builder, heading string, flags []cli.Flag) {
	flags = slices.DeleteFunc(slices.Clone(flags), func(f cli.Flag) bool { return f.Names()[0] == helpName })
	if len(flags) == 0 {
		return
	}
	b.WriteString(heading)
	for _, f := range flags {
		line := flagLine(m.loc, f)
		_, _ = fmt.Fprintf(b, ".TP\n.B %s\n%s\n", roff(line.names), roffLines(line.usage))
	}
}

// aliasesOf are the other ways to type cmd, after parent.
func aliasesOf(parent string, cmd *cli.Command) string {
	out := make([]string, len(cmd.Aliases))
	for i, a := range cmd.Aliases {
		out[i] = strings.Join([]string{parent, a}, " ")
	}
	return strings.Join(out, ", ")
}

// roff escapes text for a man page.
func roff(text string) string {
	return strings.NewReplacer(`\`, `\e`, "-", `\-`, "`", `\(ga`, "'", `\(aq`, "^", `\(ha`, "~", `\(ti`).Replace(text)
}

// quoted escapes the quotes of roff text in an argument between quotes.
func quoted(text string) string { return strings.ReplaceAll(text, `"`, `\(dq`) }

// roffLines are the lines of text in a man page, none of which is taken
// for a request, and its paragraphs.
func roffLines(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, l := range lines {
		l = roff(strings.TrimSpace(l))
		switch {
		case l == "":
			l = ".PP"
		case strings.HasPrefix(l, "."):
			l = `\&` + l
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
