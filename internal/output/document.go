package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/alecthomas/chroma/v2/quick"
)

// ErrNotJSON is a document that is not JSON.
var ErrNotJSON = errors.New("not JSON")

// Document prints a JSON document as a server sent it (bp api), keeping
// the order of its keys: indented in the JSON and plain modes, colored too
// in the interactive mode, on one line in JSON Lines. --jq filters it.
// Data that is not JSON is an error: the caller prints it as is.
func (p *Printer) Document(data []byte) error {
	if !json.Valid(data) {
		return ErrNotJSON
	}
	if p.jq != nil {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return fmt.Errorf("failed to decode the result: %w", err)
		}
		return p.json(value)
	}
	var b bytes.Buffer
	var err error
	if p.mode == JSONL {
		err = json.Compact(&b, data)
	} else {
		err = json.Indent(&b, data, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("failed to format the result: %w", err)
	}
	b.WriteByte('\n')
	if p.mode != Interactive {
		_, err = p.out.Write(b.Bytes())
	} else {
		style := "github"
		if p.Theme().Dark {
			style = "github-dark"
		}
		// The writer brings the colors down to what the terminal shows.
		err = quick.Highlight(p.styled(), b.String(), "json", "terminal16m", style)
	}
	if err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}

// Bytes writes data to stdout as is, in every mode: an answer that is not
// JSON, or bp api --raw.
func (p *Printer) Bytes(data []byte) error {
	if _, err := p.out.Write(data); err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}

// Stream copies r to stdout as is, in every mode: Bytes for content too
// large to hold (a file downloaded to stdout).
func (p *Printer) Stream(r io.Reader) error {
	if _, err := io.Copy(p.out, r); err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}
