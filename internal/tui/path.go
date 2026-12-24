package tui

import (
	"os"
	"path/filepath"
	"strings"

	"busypeople.tech/cli/internal/i18n"
)

// separator ends the name of a folder in a path field.
const separator = string(filepath.Separator)

// ExpandHome is path with its leading ~ replaced by the home folder, as a
// shell does; path itself when it has none, or the home is unknown.
func ExpandHome(path string) string {
	if path != "~" && (len(path) < 2 || path[0] != '~' || !os.IsPathSeparator(path[1])) {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return home + path[1:]
}

// pathMatches completes the path typed: the names in its folder that start
// with its last part, folders ending with a separator. Hidden ones only
// show once their dot is typed. Its folder is read once, until it changes.
type pathMatches struct {
	// value is the path in the field the matches are for.
	value   string
	dir     string
	read    bool
	entries []string
	names   []string
	base    string
	// cycling tells that value is the match selected, reached with Tab,
	// while names are still those of what was typed.
	cycling  bool
	selected int
}

// update finds the matches of typed, unless they are there already.
func (m *pathMatches) update(typed string) {
	if m.read && typed == m.value {
		return
	}
	m.value, m.cycling, m.selected = typed, false, 0
	i := len(typed)
	for i > 0 && !os.IsPathSeparator(typed[i-1]) {
		i--
	}
	dir := typed[:i]
	m.base = typed[i:]
	if !m.read || dir != m.dir {
		m.dir, m.read, m.entries = dir, true, readNames(dir)
	}
	m.names = nil
	for _, name := range m.entries {
		hidden := strings.HasPrefix(name, ".") && !strings.HasPrefix(m.base, ".")
		if !hidden && strings.HasPrefix(name, m.base) {
			m.names = append(m.names, name)
		}
	}
	if typed == "~" {
		m.names = []string{"~" + separator}
	}
}

// step is the path Tab (1) or Shift+Tab (-1) puts in the field: first what
// every match starts with, then each match in turn. ok is false when there
// is nothing to complete.
func (m *pathMatches) step(by int) (string, bool) {
	if rest := m.missing(); !m.cycling && by > 0 && rest != "" {
		m.update(m.value + rest)
		return m.value, true
	}
	return m.cycle(by)
}

// cycle is the path the down (1) or up (-1) arrow puts in the field: the
// next match, or the one before. ok is false when there is none to go to.
func (m *pathMatches) cycle(by int) (string, bool) {
	n := len(m.names)
	if n == 0 || (n == 1 && m.names[0] == m.base) {
		return "", false
	}
	switch {
	case m.cycling:
		m.selected = (m.selected + by + n) % n
	case by < 0:
		m.selected = n - 1
	}
	m.cycling = true
	m.value = m.dir + m.names[m.selected]
	return m.value, true
}

// enter goes into the folder selected, listing what it holds; false when
// no folder is.
func (m *pathMatches) enter() bool {
	if !m.cycling || !strings.HasSuffix(m.value, separator) {
		return false
	}
	value := m.value
	m.value = ""
	m.update(value)
	return true
}

// window is the matches to show, n at most, the one selected among them:
// from the first to before the last.
func (m *pathMatches) window(n int) (int, int) {
	first := 0
	if m.cycling {
		first = max(0, min(m.selected-n/2, len(m.names)-n))
	}
	return first, min(first+n, len(m.names))
}

// missing is what every match goes on with after what is typed: the rest
// of the only one.
func (m *pathMatches) missing() string {
	if len(m.names) == 0 {
		return ""
	}
	common := []rune(m.names[0])
	for _, name := range m.names[1:] {
		runes := []rune(name)
		n := 0
		for n < len(common) && n < len(runes) && common[n] == runes[n] {
			n++
		}
		common = common[:n]
	}
	rest, _ := strings.CutPrefix(string(common), m.base)
	return rest
}

// readNames are the names in dir, those of folders ending with a
// separator; none when it can't be read.
func readNames(dir string) []string {
	path := ExpandHome(dir)
	if path == "" {
		path = "."
	}
	entries, _ := os.ReadDir(path)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		folder := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			info, err := os.Stat(filepath.Join(path, e.Name()))
			folder = err == nil && info.IsDir()
		}
		if folder {
			names = append(names, e.Name()+separator)
			continue
		}
		names = append(names, e.Name())
	}
	return names
}

// checkFile refuses a path that is not a file bp can upload.
func checkFile(loc i18n.Locale, path string) error {
	info, err := os.Stat(ExpandHome(strings.TrimSpace(path)))
	switch {
	case err != nil:
		return loc.Errorf("no such file")
	case info.IsDir():
		return loc.Errorf("this is a folder: choose a file in it")
	default:
		return nil
	}
}
