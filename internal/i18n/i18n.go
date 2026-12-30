// Package i18n translates bp's messages with the gettext catalogs embedded
// in the locales package.
package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/leonelquinteros/gotext"
)

// SourceLocale is the locale the messages are written in, in the code.
const SourceLocale = "en_US"

// DefaultDomain is the domain of the Get, GetC, GetN and GetCN methods.
const DefaultDomain = "default"

// Locale translates messages. Its methods only ever receive static string
// literals: xgettext extracts them from the code.
type Locale interface {
	// Code is the locale's code, like fr_FR.
	Code() string
	// LocalDates is whether dates and times are written as people of the
	// locale do, rather than in ISO, for scripts: ISO until SetLocalDates.
	LocalDates() bool
	// SetLocalDates sets LocalDates, before anything is written.
	SetLocalDates(local bool)
	// Get translates msgid; vars format it like fmt.Sprintf.
	Get(msgid string, vars ...any) string
	// GetC translates msgid in a context.
	GetC(translationContext, msgid string, vars ...any) string
	// GetN translates msgid or its plural form, for n.
	GetN(msgid, msgidPlural string, n int, vars ...any) string
	// GetCN translates msgid or its plural form, for n, in a context.
	GetCN(translationContext, msgid, msgidPlural string, n int, vars ...any) string
	// GetD translates msgid of a domain.
	GetD(domain, msgid string, vars ...any) string
	// Errorf returns an error with the translated msgid.
	Errorf(msgid string, vars ...any) error
	// ErrorfC returns an error with the translated msgid, in a context.
	ErrorfC(translationContext, msgid string, vars ...any) error
	// ErrorfN returns an error with the translated msgid or its plural form.
	ErrorfN(msgid, msgidPlural string, n int, vars ...any) error
}

// Supported returns the codes of the locales bp is translated in, the
// source locale first.
func Supported() []string {
	return []string{SourceLocale, "fr_FR"}
}

// POFileForDomain returns the catalog's file name of a domain: the domain
// in lower case, every other character than a letter or a digit replaced by
// an underscore, and .po.
func POFileForDomain(domain string) (string, error) {
	if strings.TrimSpace(domain) == "" {
		return "", errors.New("empty domain")
	}
	name := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '_'
	}, strings.ToLower(domain))
	return name + ".po", nil
}

// Load returns the locale of a supported code, its catalogs read from data
// (<code>/<domain>.po). A locale without catalogs returns the source texts.
func Load(data fs.FS, code string) (Locale, error) {
	loc := &locale{code: code, domains: make(map[string]*gotext.Po)}
	entries, err := fs.ReadDir(data, code)
	if errors.Is(err, fs.ErrNotExist) {
		return loc, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the catalogs of %s: %w", code, err)
	}
	for _, entry := range entries {
		domain, ok := strings.CutSuffix(entry.Name(), ".po")
		if !ok || entry.IsDir() {
			continue
		}
		content, errRead := fs.ReadFile(data, path.Join(code, entry.Name()))
		if errRead != nil {
			return nil, fmt.Errorf("failed to read %s/%s: %w", code, entry.Name(), errRead)
		}
		po := gotext.NewPo()
		po.Parse(content)
		loc.domains[domain] = po
	}
	return loc, nil
}

type locale struct {
	code    string
	domains map[string]*gotext.Po
	// localDates is LocalDates.
	localDates bool
}

func (l *locale) Code() string {
	return l.code
}

func (l *locale) LocalDates() bool {
	return l.localDates
}

func (l *locale) SetLocalDates(local bool) {
	l.localDates = local
}

func (l *locale) Get(msgid string, vars ...any) string {
	return l.GetD(DefaultDomain, msgid, vars...)
}

func (l *locale) GetC(translationContext, msgid string, vars ...any) string {
	if po := l.domains[DefaultDomain]; po != nil {
		return po.GetC(msgid, translationContext, vars...)
	}
	return format(msgid, vars)
}

func (l *locale) GetN(msgid, msgidPlural string, n int, vars ...any) string {
	if po := l.domains[DefaultDomain]; po != nil {
		return po.GetN(msgid, msgidPlural, n, vars...)
	}
	return format(plural(msgid, msgidPlural, n), vars)
}

func (l *locale) GetCN(translationContext, msgid, msgidPlural string, n int, vars ...any) string {
	if po := l.domains[DefaultDomain]; po != nil {
		return po.GetNC(msgid, msgidPlural, n, translationContext, vars...)
	}
	return format(plural(msgid, msgidPlural, n), vars)
}

func (l *locale) GetD(domain, msgid string, vars ...any) string {
	if po := l.domains[domain]; po != nil {
		return po.Get(msgid, vars...)
	}
	return format(msgid, vars)
}

func (l *locale) Errorf(msgid string, vars ...any) error {
	return errors.New(l.Get(msgid, vars...))
}

func (l *locale) ErrorfC(translationContext, msgid string, vars ...any) error {
	return errors.New(l.GetC(translationContext, msgid, vars...))
}

func (l *locale) ErrorfN(msgid, msgidPlural string, n int, vars ...any) error {
	return errors.New(l.GetN(msgid, msgidPlural, n, vars...))
}

func format(msg string, vars []any) string {
	if len(vars) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, vars...)
}

func plural(msgid, msgidPlural string, n int) string {
	if n == 1 {
		return msgid
	}
	return msgidPlural
}
