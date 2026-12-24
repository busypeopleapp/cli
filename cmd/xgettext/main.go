// Package main contains the xgettext pot generator.
package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/tools/go/packages"

	"busypeople.tech/cli/internal/i18n"
)

var (
	i18nPkgPath     = "busypeople.tech/cli/internal/i18n"
	localeInterface = fmt.Sprintf("%s.Locale", i18nPkgPath)
	directory       string
	messages        = make(map[string][]*message)
	// [domain, context, msgID, msgPlural].
	paramsSpecs = map[string][]int{
		"Get":       {-1, -1, 0, -1},
		"GetC":      {-1, 0, 1, -1},
		"GetN":      {-1, -1, 0, 1},
		"GetD":      {0, -1, 1, -1},
		"GetCN":     {-1, 0, 1, 2},
		"GetDC":     {0, 1, 2, -1},
		"GetDN":     {0, -1, 1, 2},
		"GetDCN":    {0, 1, 2, 3},
		"Errorf":    {-1, -1, 0, -1},
		"ErrorfC":   {-1, 0, 1, -1},
		"ErrorfN":   {-1, -1, 0, 1},
		"ErrorfD":   {0, -1, 1, -1},
		"ErrorfCN":  {-1, 0, 1, 2},
		"ErrorfDC":  {0, 1, 2, -1},
		"ErrorfDN":  {0, -1, 1, 2},
		"ErrorfDCN": {0, 1, 2, 3},
	}
)

type message struct {
	ctx       string
	msgID     string
	plural    string
	locations []string
	comments  []string
	flags     []string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: go tool xgettext project_directory")
		os.Exit(1)
	}
	var err error
	directory, err = filepath.Abs(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get absolute path of source directory: %s\n", err.Error())
		os.Exit(1)
	}
	if err = findLocaleCalls(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse go files: %s\n", err.Error())
		os.Exit(1)
	}
	if err = generatePOTs(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse generate POT files: %s\n", err.Error())
		os.Exit(1)
	}
}

func findLocaleCalls() error {
	cfg := &packages.Config{
		Mode: packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:  directory,
	}

	pkgs, err := packages.Load(cfg, "busypeople.tech/cli/...")
	if err != nil {
		return err
	}

	for _, pkg := range pkgs {
		for _, file := range pkg.Syntax {
			parseFile(pkg.Fset, file, pkg.TypesInfo)
		}
	}

	return nil
}

func parseFile(fset *token.FileSet, file *ast.File, info *types.Info) {
	comments, flags := parseComments(fset, file.Comments)
	ast.Inspect(file, func(n ast.Node) bool {
		call, okExpr := n.(*ast.CallExpr)
		if !okExpr {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pos := fset.Position(call.Pos())
		if isLocaleMethod(info, sel) {
			appendMessage(
				sel.Sel.Name,
				call.Args,
				pos.Filename,
				uint64(pos.Line),
				comments[pos.Line],
				flags[pos.Line],
			)
		}
		return true
	})
}

//nolint:gocognit // It's ok for a tool
func parseComments(fset *token.FileSet, comments []*ast.CommentGroup) (map[int][]string, map[int][]string) {
	resComments := make(map[int][]string)
	resFlags := make(map[int][]string)
	for _, comment := range comments {
		if !comment.Pos().IsValid() {
			continue
		}
		lineNbr := fset.Position(comment.End()).Line + 1
		for line := range strings.SplitSeq(comment.Text(), "\n") {
			v := strings.TrimSpace(line)
			if after, ok := strings.CutPrefix(v, "@gettext:"); ok {
				v = strings.TrimSpace(after)
				if v != "" && !slices.Contains(resComments[lineNbr], v) {
					resComments[lineNbr] = append(resComments[lineNbr], v)
				}
				continue
			}
			if after, ok := strings.CutPrefix(v, "@gettext-flags:"); ok {
				v = strings.TrimSpace(after)
				for flag := range strings.SplitSeq(v, ",") {
					flag = strings.TrimSpace(flag)
					if flag != "" && !slices.Contains(resFlags[lineNbr], flag) {
						resFlags[lineNbr] = append(resFlags[lineNbr], flag)
					}
				}
			}
		}
	}
	return resComments, resFlags
}

func isLocaleMethod(info *types.Info, sel *ast.SelectorExpr) bool {
	if info == nil || sel == nil {
		return false
	}

	selType, ok := info.Types[sel.X]
	if !ok {
		return false
	}

	named, ok := selType.Type.(*types.Named)
	if !ok {
		return false
	}

	if named.String() != localeInterface {
		return false
	}

	_, ok = named.Underlying().(*types.Interface)
	if !ok {
		return false
	}

	obj := named.Obj()
	if obj == nil {
		return false
	}

	pkg := obj.Pkg()
	if pkg == nil {
		return false
	}

	if pkg.Path() != i18nPkgPath {
		return false
	}
	return true
}

func appendMessage(
	fun string,
	args []ast.Expr,
	file string,
	line uint64,
	comments []string,
	flags []string,
) {
	specs, ok := paramsSpecs[fun]
	if !ok {
		return
	}

	domain, ok := getStaticStringArg(args, specs[0])
	if !ok {
		return
	}
	ctx, ok := getStaticStringArg(args, specs[1])
	if !ok {
		return
	}
	msgID, ok := getStaticStringArg(args, specs[2])
	if !ok {
		return
	}
	plural, ok := getStaticStringArg(args, specs[3])
	if !ok {
		return
	}
	mergeMessages(domain, &message{
		ctx:    ctx,
		msgID:  msgID,
		plural: plural,
		locations: []string{fmt.Sprintf(
			"%s:%d",
			strings.Replace(file, directory+"/", "", 1),
			line,
		)},
		comments: comments,
		flags:    flags,
	})
}

func mergeMessages(domain string, msg *message) {
	po, ok := messages[domain]
	if !ok {
		po = make([]*message, 0)
	}
	for _, m := range po {
		if m.ctx != msg.ctx || m.msgID != msg.msgID || m.plural != msg.plural {
			continue
		}
		m.locations = append(m.locations, msg.locations...)
		m.comments = append(m.comments, msg.comments...)
		m.flags = append(m.flags, msg.flags...)
		return
	}
	messages[domain] = append(po, msg)
}

// allowedConstants are the constants the i18n methods may receive instead
// of a literal: xgettext reads their value here.
var allowedConstants = map[string]string{}

func getStaticStringArg(args []ast.Expr, pos int) (string, bool) {
	if pos < 0 || pos >= len(args) {
		return "", true
	}
	sel, okExpr := args[pos].(*ast.SelectorExpr)
	if okExpr && sel != nil && sel.Sel != nil {
		v, ok := allowedConstants[sel.Sel.Name]
		if ok {
			return v, true
		}
	}
	ident, okIndent := args[pos].(*ast.Ident)
	if okIndent && ident != nil {
		v, ok := allowedConstants[ident.Name]
		if ok {
			return v, true
		}
	}
	basicLit, ok := args[pos].(*ast.BasicLit)
	if !ok || basicLit.Kind != token.STRING {
		return "", false
	}

	// Unquote the string literal
	unquoted, err := strconv.Unquote(basicLit.Value)
	if err != nil {
		return "", false
	}
	return unquoted, true
}

//nolint:gocognit,funlen,nestif // It's ok for a tool
func generatePOTs() error {
	dir := filepath.Join(directory, "locales")
	fToClose := make([]io.Closer, 0, len(messages))
	defer func(fToClose *[]io.Closer) {
		for _, f := range *fToClose {
			//nolint:gosec // It's ok for a tool
			f.Close()
		}
	}(&fToClose)
	for domain, msgs := range messages {
		if domain == "" {
			domain = "default"
		}
		fileName, err := i18n.POFileForDomain(domain)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(
			path.Join(
				dir,
				fileName+"t",
			),
			os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
			0o600,
		)
		if err != nil {
			return err
		}
		fToClose = append(fToClose, f)
		// Write header
		if _, err = fmt.Fprintf(
			f,
			`# BusyPeople gettext template.
# Copyright (C) %d BusyPeople
# This file is distributed under the same license as the busypeople.tech/cli package.
# BusyPeople <contact@busypeople.email>, %d.
#
msgid ""
msgstr ""
"Project-Id-Version: bp\n"
"Report-Msgid-Bugs-To: \n"
"POT-Creation-Date: %s\n"
"PO-Revision-Date: YEAR-MO-DA HO:MI+ZONE\n"
"Last-Locale: Nobody <nobody@nomail.com>\n"
"Language-Team: LANGUAGE <i18n@busypeople.email>\n"
"Language: \n"
"MIME-Version: 1.0\n"
"Content-Type: text/plain; charset=UTF-8\n"
"Content-Transfer-Encoding: 8bit\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"
"X-BusyPeople-Domain: %s\n"

`,
			time.Now().Year(),
			time.Now().Year(),
			time.Now().Format("2006-01-02 15:04-0700"),
			domain,
		); err != nil {
			return err
		}

		// Sort messages for consistent output
		sort.Slice(msgs, func(i, j int) bool {
			if msgs[i].ctx != msgs[j].ctx {
				return msgs[i].ctx < msgs[j].ctx
			}
			return msgs[i].msgID < msgs[j].msgID
		})

		// Write messages
		for _, msg := range msgs {
			// Write locations
			for _, loc := range msg.locations {
				if _, err = fmt.Fprintf(f, "#: %s\n", loc); err != nil {
					return err
				}
			}

			// Write flags
			if len(msg.flags) > 0 {
				if _, err = fmt.Fprintf(f, "#, %s\n", strings.Join(msg.flags, ",")); err != nil {
					return err
				}
			}

			// Write comments
			for _, comm := range msg.comments {
				if _, err = fmt.Fprintf(f, "#. %s\n", comm); err != nil {
					return err
				}
			}

			// Write context if present
			if msg.ctx != "" {
				if _, err = fmt.Fprintf(f, "msgctxt %s\n", formatString(msg.ctx)); err != nil {
					return err
				}
			}

			// Write msgid
			if _, err = fmt.Fprintf(f, "msgid %s\n", formatString(msg.msgID)); err != nil {
				return err
			}

			// Write plural form if present
			if msg.plural != "" {
				if _, err = fmt.Fprintf(f, "msgid_plural %s\n", formatString(msg.plural)); err != nil {
					return err
				}
				if _, err = f.WriteString("msgstr[0] \"\"\n"); err != nil {
					return err
				}
				if _, err = f.WriteString("msgstr[1] \"\"\n"); err != nil {
					return err
				}
			} else {
				if _, err = f.WriteString("msgstr \"\"\n"); err != nil {
					return err
				}
			}

			// Add a blank line between entries
			if _, err = f.WriteString("\n"); err != nil {
				return err
			}
		}
	}
	return nil
}

func formatString(s string) string {
	if !strings.Contains(s, "\n") {
		// escapeString already escapes for PO: quoting again with %q would
		// escape twice, and `"` would read back as `\"`.
		return "\"" + escapeString(s) + "\""
	}
	lines := strings.Split(s, "\n")
	var sb strings.Builder
	sb.WriteString("\"\"\n")
	for i, line := range lines {
		fmt.Fprintf(&sb, "\"%s", escapeString(line))
		if i < len(lines)-1 {
			sb.WriteString("\\n\"\n")
		} else {
			sb.WriteString("\"")
		}
	}
	return sb.String()
}

func escapeString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\t", "\\t")
	s = strings.ReplaceAll(s, "\r", "\\r")
	return s
}
