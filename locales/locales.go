// Package locales embeds the gettext catalogs of bp.
package locales

import "embed"

// Data holds every catalog: <locale>/<domain>.po, and the templates.
//
//go:embed *
var Data embed.FS
