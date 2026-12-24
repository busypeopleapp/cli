package app

import (
	"io"
	"strings"
	"sync"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/i18n"
)

// metaLocale is the key of the root command's Metadata holding the locale,
// which the help printer reads: urfave/cli's printer is process-wide, the
// locale is per run.
const metaLocale = "locale"

// helpIndent is the indent of the lines under a help heading.
const helpIndent = "   "

// helpMaxColumn is the widest first column of the help: longer flag names
// push their own usage further right without moving the others.
const helpMaxColumn = 40

// installHelp replaces urfave/cli's help printer, process-wide like the
// printer itself, once.
var installHelp sync.Once

// helpLine is one line of a help section: names on the left, usage on the
// right.
type helpLine struct {
	names string
	usage string
}

// useTranslatedHelp makes urfave/cli print help with printHelp, whose
// headings, placeholders and default values are translated.
func useTranslatedHelp() {
	installHelp.Do(func() {
		// urfave/cli documents HelpPrinter as the way to replace its help.
		cli.HelpPrinter = printHelp //nolint:reassign // the documented hook, set once.
	})
}

// printHelp prints the help of a command (data, a *cli.Command) in the
// locale of its root; it ignores urfave/cli's template.
func printHelp(w io.Writer, _ string, data any) {
	cmd, ok := data.(*cli.Command)
	if !ok {
		return
	}
	loc, ok := cmd.Root().Metadata[metaLocale].(i18n.Locale)
	if !ok {
		return
	}
	var sb strings.Builder
	name := cmd.FullName()
	writeSection(&sb, loc.Get("NAME:"), nameLine(name, cmd.Usage))
	writeSection(&sb, loc.Get("USAGE:"), usageLine(loc, cmd, name))
	if cmd.Description != "" {
		writeSection(&sb, loc.Get("DESCRIPTION:"), cmd.Description)
	}
	writeCommands(&sb, loc, cmd)
	isRoot := cmd.Root() == cmd
	if own := flagLines(loc, cmd.VisibleFlags()); len(own) > 0 {
		heading := loc.Get("OPTIONS:")
		if isRoot {
			heading = loc.Get("GLOBAL OPTIONS:")
		}
		writeSection(&sb, heading, columns(own))
	}
	if !isRoot {
		if global := flagLines(loc, cmd.VisiblePersistentFlags()); len(global) > 0 {
			writeSection(&sb, loc.Get("GLOBAL OPTIONS:"), columns(global))
		}
	}
	writeSection(&sb, loc.Get("MORE HELP:"), loc.Get("Guides and examples: %s", docsURL(loc)))
	_, _ = io.WriteString(w, sb.String())
}

// docsURL is the start of bp's guides, on the documentation site of
// BusyPeople, in the language of loc.
func docsURL(loc i18n.Locale) string {
	language, _, _ := strings.Cut(loc.Code(), "_")
	return "https://docs.busypeople.app/" + language + "/cli/what-is-bp"
}

func nameLine(name, usage string) string {
	if usage == "" {
		return name
	}
	return name + " - " + usage
}

func usageLine(loc i18n.Locale, cmd *cli.Command, name string) string {
	if cmd.UsageText != "" {
		return cmd.UsageText
	}
	parts := []string{name}
	if len(cmd.VisibleFlags()) > 0 {
		parts = append(parts, loc.Get("[options]"))
	}
	if len(cmd.VisibleCommands()) > 0 {
		parts = append(parts, loc.Get("[command [command options]]"))
	}
	if cmd.ArgsUsage != "" {
		parts = append(parts, cmd.ArgsUsage)
	}
	return strings.Join(parts, " ")
}

func writeCommands(sb *strings.Builder, loc i18n.Locale, cmd *cli.Command) {
	categories := cmd.VisibleCategories()
	if len(categories) == 0 {
		return
	}
	var lines []helpLine
	var body strings.Builder
	for _, category := range categories {
		lines = lines[:0]
		for _, sub := range category.VisibleCommands() {
			lines = append(lines, helpLine{names: strings.Join(sub.Names(), ", "), usage: sub.Usage})
		}
		if body.Len() > 0 {
			body.WriteString("\n\n")
		}
		if category.Name() != "" {
			writeAll(&body, loc.Get("%s:", category.Name()), "\n")
		}
		body.WriteString(columns(lines))
	}
	writeSection(sb, loc.Get("COMMANDS:"), body.String())
}

func flagLines(loc i18n.Locale, flags []cli.Flag) []helpLine {
	lines := make([]helpLine, 0, len(flags))
	for _, fl := range flags {
		lines = append(lines, flagLine(loc, fl))
	}
	return lines
}

// flagLine writes a flag as --name, -n <placeholder> and its usage, with
// its default value and environment variables. The placeholder is the
// word of the usage between backquotes, like urfave/cli's, or "value".
func flagLine(loc i18n.Locale, fl cli.Flag) helpLine {
	doc, ok := fl.(cli.DocGenerationFlag)
	if !ok {
		return helpLine{names: strings.Join(dashed(fl.Names()), ", ")}
	}
	usage := doc.GetUsage()
	if fl.Names()[0] == helpName {
		usage = loc.Get("show help")
	}
	placeholder := ""
	if doc.TakesValue() {
		placeholder = loc.Get("value")
		if before, word, after, found := cutBackquoted(usage); found {
			placeholder, usage = word, before+word+after
		}
	}
	names := strings.Join(dashed(fl.Names()), ", ")
	if placeholder != "" {
		names += " <" + placeholder + ">"
	}
	if def := defaultText(doc); def != "" {
		usage += " " + loc.Get("(default: %s)", def)
	}
	if envs := doc.GetEnvVars(); len(envs) > 0 {
		usage += " [$" + strings.Join(envs, ", $") + "]"
	}
	return helpLine{names: names, usage: usage}
}

func defaultText(doc cli.DocGenerationFlag) string {
	if !doc.TakesValue() {
		return ""
	}
	if def := doc.GetDefaultText(); def != "" {
		return def
	}
	if v := doc.GetValue(); v != "" && v != `""` && v != "0" && v != "[]" {
		return v
	}
	return ""
}

func dashed(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		if len(name) == 1 {
			out[i] = "-" + name
		} else {
			out[i] = "--" + name
		}
	}
	return out
}

func cutBackquoted(s string) (string, string, string, bool) {
	before, rest, ok := strings.Cut(s, "`")
	if !ok {
		return s, "", "", false
	}
	word, after, ok := strings.Cut(rest, "`")
	if !ok || word == "" {
		return s, "", "", false
	}
	return before, word, after, true
}

// columns aligns lines on two columns, indented.
func columns(lines []helpLine) string {
	width := 0
	for _, l := range lines {
		if n := len([]rune(l.names)); n <= helpMaxColumn {
			width = max(width, n)
		}
	}
	var sb strings.Builder
	for i, l := range lines {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(l.names)
		if l.usage == "" {
			continue
		}
		pad := max(width-len([]rune(l.names)), 0) + 2
		writeAll(&sb, strings.Repeat(" ", pad), l.usage)
	}
	return sb.String()
}

func writeSection(sb *strings.Builder, heading, body string) {
	if sb.Len() > 0 {
		sb.WriteString("\n")
	}
	writeAll(sb, heading, "\n")
	for line := range strings.SplitSeq(body, "\n") {
		if line != "" {
			writeAll(sb, helpIndent, line)
		}
		sb.WriteString("\n")
	}
}

func writeAll(sb *strings.Builder, parts ...string) {
	for _, p := range parts {
		sb.WriteString(p)
	}
}
