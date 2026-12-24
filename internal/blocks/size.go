package blocks

import (
	"math"
	"strconv"
	"strings"

	"busypeople.tech/cli/internal/i18n"
)

// Size is a file's size, in B, KB, MB or GB.
func Size(loc i18n.Locale, n int64) string {
	units := []string{loc.Get("KB"), loc.Get("MB"), loc.Get("GB")}
	if n < kibi {
		return loc.Get("%d B", n)
	}
	value := float64(n)
	unit := ""
	for _, u := range units {
		value /= kibi
		unit = u
		if value < kibi {
			break
		}
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + " " + unit
}

// sizeUnits are the units ParseSize takes, each 1024 times the one before.
const sizeUnits = "kmgt"

// ParseSize reads a size a user writes: a number of bytes, or one with a
// unit (500MB, 1.5 GB, 2T), French ones included (10 Go).
func ParseSize(text string) (int64, bool) {
	text = strings.ToLower(strings.ReplaceAll(text, " ", ""))
	digits := strings.TrimRight(text, "abcdefghijklmnopqrstuvwxyz")
	unit := strings.TrimSuffix(strings.TrimSuffix(text[len(digits):], "b"), "o")
	factor := 1.0
	if unit != "" {
		i := strings.Index(sizeUnits, unit)
		if i < 0 || len(unit) != 1 {
			return 0, false
		}
		factor = math.Pow(kibi, float64(i+1))
	}
	if n, err := strconv.ParseInt(digits, 10, 64); err == nil && factor == 1 {
		return n, n >= 0
	}
	n, err := strconv.ParseFloat(strings.Replace(digits, ",", ".", 1), 64)
	if err != nil || n < 0 || n*factor >= math.MaxInt64 || (factor == 1 && n != math.Trunc(n)) {
		return 0, false
	}
	return int64(math.Round(n * factor)), true
}

// ExactSize writes n so that ParseSize reads it back: with the largest
// unit that divides it.
func ExactSize(n int64) string {
	unit := ""
	for _, u := range []string{"KB", "MB", "GB", "TB"} {
		if n == 0 || n%kibi != 0 {
			break
		}
		n /= kibi
		unit = u
	}
	return strconv.FormatInt(n, 10) + unit
}
