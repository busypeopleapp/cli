// Package download writes what bp downloads to this computer: under a safe
// name, never over a file without asking, and only once whole.
package download

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"busypeople.tech/cli/internal/app"
)

// File is what is downloaded: its name for the user, its size for the
// progress, and its SHA-256 in hexadecimal when it is known.
type File struct {
	Name string
	Size int64
	Hash string
}

// SafeName is the name to save a file named name under: anyone in the
// workspace chose it, so it never leaves its folder, hides, or holds what
// a file name can't on some system.
func SafeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) || unicode.Is(unicode.Cf, r) {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(name, "_"))
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "-") {
		name = "_" + name[1:]
	}
	if len(name) > maxName {
		ext := filepath.Ext(name)
		if len(ext) > maxName/2 {
			ext = ""
		}
		name = strings.ToValidUTF8(name[:maxName-len(ext)], "") + ext
	}
	if name == "" {
		return "file"
	}
	return name
}

// Destination is where a file named name goes with --output out.
func Destination(out, name string) string {
	switch {
	case out == "":
		return name
	case IsDir(out):
		return filepath.Join(out, name)
	default:
		return filepath.Clean(out)
	}
}

// IsDir tells whether path is a folder.
func IsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Replace asks before replacing what is at path, when something is: with
// confirm, such as the Confirm of st.
func Replace(st *app.State, path string, confirm func(question string) error) error {
	info, err := os.Lstat(path)
	if err != nil {
		return nil //nolint:nilerr // Nothing there; writing tells what is wrong otherwise.
	}
	if info.IsDir() {
		return app.UsageError{Err: st.Locale.Errorf("%s is a folder", path)}
	}
	if _, views := st.Printer.Views(); !views && !st.Yes {
		return app.UsageError{Err: st.Locale.Errorf("%s is already there: add --yes to replace it", path)}
	}
	return confirm(st.Locale.Get("%s is already there. Replace it?", path))
}

// Save writes body, the content of f, to path, its progress shown. The file
// is there once whole and checked, never a part of it. refused gives the
// error of a transfer that failed.
func Save(st *app.State, f File, path string, body io.Reader, refused func(error) error) error {
	loc := st.Locale
	part, err := os.CreateTemp(filepath.Dir(path), ".bp-download-*")
	if err != nil {
		return loc.Errorf("can't write to %s: %v", filepath.Dir(path), err)
	}
	defer func() {
		_ = part.Close()
		_ = os.Remove(part.Name()) // Gone already once renamed.
	}()
	progress := st.Printer.Progress(loc.Get("Downloading %s", f.Name), f.Size)
	defer progress.Done()
	hash := sha256.New()
	if _, err = io.Copy(io.MultiWriter(part, hash, progress), body); err != nil {
		return refused(err)
	}
	if f.Hash != "" && !strings.EqualFold(f.Hash, hex.EncodeToString(hash.Sum(nil))) {
		return loc.Errorf("%s arrived damaged and was not kept: try again", f.Name)
	}
	if err = part.Close(); err != nil {
		return loc.Errorf("can't write %s: %v", path, err)
	}
	if err = os.Rename(part.Name(), path); err != nil {
		return loc.Errorf("can't write %s: %v", path, err)
	}
	return nil
}

// maxName is the most bytes of a file name.
const maxName = 255
