package i18n

import (
	"slices"
	"strings"
)

// Resolve returns the supported locale to use: the first set of lang (the
// --lang flag), then the LC_ALL, LC_MESSAGES and LANG environment variables,
// the standard order. A value names a locale (fr_FR.UTF-8, fr-FR) or a
// language (fr); C, POSIX and unsupported values give the source locale.
func Resolve(lang string, getenv func(string) string) string {
	value := lang
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value != "" {
			break
		}
		value = getenv(name)
	}
	return match(value)
}

func match(value string) string {
	// Drop the encoding and the modifier: fr_FR.UTF-8@euro.
	value, _, _ = strings.Cut(value, ".")
	value, _, _ = strings.Cut(value, "@")
	value = strings.ReplaceAll(value, "-", "_")
	language, country, _ := strings.Cut(value, "_")
	language = strings.ToLower(language)
	country = strings.ToUpper(country)
	if language == "" || language == "c" || language == "posix" {
		return SourceLocale
	}
	supported := Supported()
	if exact := language + "_" + country; slices.Contains(supported, exact) {
		return exact
	}
	for _, code := range supported {
		if strings.HasPrefix(code, language+"_") {
			return code
		}
	}
	return SourceLocale
}
