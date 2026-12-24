package app

import (
	"io"
	"os"
	"path/filepath"
)

// stdinPath is the path that stands for stdin.
const stdinPath = "-"

// ReadText reads the file a flag gives, - for stdin.
func (st *State) ReadText(path string) (string, error) {
	var data []byte
	var err error
	if path == stdinPath {
		data, err = io.ReadAll(st.Stdin)
	} else {
		data, err = os.ReadFile(filepath.Clean(path))
	}
	if err != nil {
		return "", UsageError{Err: st.Locale.Errorf("can't read %s: %v", path, err)}
	}
	return string(data), nil
}
