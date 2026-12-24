package app

import (
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/version"
	"busypeople.tech/cli/locales"
)

// Page is a file of the documentation of the commands.
type Page struct {
	// Name is the name of the file.
	Name string
	Text string
}

// Reference returns the reference of bp's commands in Markdown, in
// English whatever --lang says: the global flags, then every command
// with its aliases, usage line, description and flags. It is built from
// the command tree of the running bp, so it always matches it.
func (st *State) Reference() (string, error) {
	loc, root, err := st.englishRoot()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "# bp command reference\n\nbp %s. Every command takes the global flags.\n", version.Full())
	writeFlagTable(&b, loc, "Global flags", root.VisibleFlags())
	for _, cmd := range root.VisibleCommands() {
		writeReference(&b, loc, cmd, Name, "##")
	}
	return b.String(), nil
}

// ReferencePages is the reference as Markdown files, one per top-level
// command and a README.md that lists them. It names no version, so it only
// changes with the commands.
func ReferencePages(commands ...CommandFunc) ([]Page, error) {
	loc, root, err := documentedRoot(commands)
	if err != nil {
		return nil, err
	}
	var index strings.Builder
	index.WriteString(
		"# bp command reference\n\nGenerated from the commands of bp by `make reference`: don't edit it. ",
	)
	index.WriteString(
		"`bp <command> --help` says the same, in your language.\n\n| Command | Alias | Does |\n|---|---|---|\n",
	)
	pages := []Page{{Name: "README.md"}}
	for _, cmd := range root.VisibleCommands() {
		page := Page{Name: Name + "-" + cmd.Name + ".md"}
		_, _ = fmt.Fprintf(&index, "| [`%s %s`](%s) | %s | %s |\n",
			Name, cmd.Name, page.Name, codes(cmd.Aliases), tableCell(cmd.Usage))
		var b strings.Builder
		writeReference(&b, loc, cmd, Name, "#")
		b.WriteString("\n[All the commands and the global flags](README.md)\n")
		page.Text = strings.TrimPrefix(b.String(), "\n")
		pages = append(pages, page)
	}
	index.WriteString("\nEvery command takes the global flags.\n")
	writeFlagTable(&index, loc, "Global flags", root.VisibleFlags())
	pages[0].Text = index.String()
	return pages, nil
}

// documentedRoot is bp with commands, in English, to document it rather
// than run it.
func documentedRoot(commands []CommandFunc) (i18n.Locale, *cli.Command, error) {
	st := &State{Getenv: func(string) string { return "" }, commands: commands}
	return st.englishRoot()
}

// englishRoot is another bp with the commands of st, in English.
func (st *State) englishRoot() (i18n.Locale, *cli.Command, error) {
	loc, err := i18n.Load(locales.Data, i18n.SourceLocale)
	if err != nil {
		return loc, nil, err
	}
	en := &State{
		Locale: loc, Getenv: st.Getenv, Stdin: st.Stdin, Stdout: st.Stdout, Stderr: st.Stderr,
		HTTP: st.HTTP, OpenURL: st.OpenURL, OpenFile: st.OpenFile, Keyring: st.Keyring,
	}
	return loc, New(en, st.commands...), nil
}

// codes are words as code, for a table cell.
func codes(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = "`" + w + "`"
	}
	return strings.Join(out, ", ")
}

// helpName is the name of the help flag and command urfave/cli adds.
const helpName = "help"

// writeReference writes cmd under a heading (its #s), then its subcommands
// under level 2 ones.
func writeReference(b *strings.Builder, loc i18n.Locale, cmd *cli.Command, parent, heading string) {
	path := parent + " " + cmd.Name
	_, _ = fmt.Fprintf(b, "\n%s %s", heading, path)
	if len(cmd.Aliases) > 0 {
		_, _ = fmt.Fprintf(b, " (%s)", strings.Join(cmd.Aliases, ", "))
	}
	_, _ = fmt.Fprintf(b, "\n\n%s\n\n```sh\n%s\n```\n", markdownText(cmd.Usage), usageLine(loc, cmd, path))
	if cmd.Description != "" {
		_, _ = fmt.Fprintf(b, "\n%s\n", markdownText(cmd.Description))
	}
	writeFlagTable(b, loc, "Flags", cmd.VisibleFlags())
	for _, sub := range cmd.VisibleCommands() {
		writeReference(b, loc, sub, path, "##")
	}
}

// writeFlagTable writes flags as a table under a bold title, but help.
func writeFlagTable(b *strings.Builder, loc i18n.Locale, title string, flags []cli.Flag) {
	rows := make([]helpLine, 0, len(flags))
	for _, fl := range flags {
		if fl.Names()[0] != helpName {
			rows = append(rows, flagLine(loc, fl))
		}
	}
	if len(rows) == 0 {
		return
	}
	_, _ = fmt.Fprintf(b, "\n**%s**\n\n| Flag | Does |\n|---|---|\n", title)
	for _, row := range rows {
		_, _ = fmt.Fprintf(b, "| `%s` | %s |\n", row.names, tableCell(row.usage))
	}
}

// tableCell makes text fit a Markdown table cell: one line, no pipes.
func tableCell(text string) string {
	return strings.ReplaceAll(markdownText(strings.Join(strings.Fields(text), " ")), "|", `\|`)
}

// markdownText keeps the <words> of text from being taken for HTML.
func markdownText(text string) string { return strings.ReplaceAll(text, "<", `\<`) }
