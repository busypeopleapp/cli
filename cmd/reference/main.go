// Package main holds the reference tool, which documents the commands of bp
// from its command tree: Markdown pages, and man pages.
package main

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands"
)

func main() {
	markdown := flag.String("markdown", "", "the folder of the Markdown pages")
	man := flag.String("man", "", "the folder of the man pages, compressed")
	version := flag.String("version", "dev", "the version the man pages name")
	date := flag.String("date", "", "the date of the man pages, like 2026-12-24")
	flag.Parse()
	if err := run(*markdown, *man, *version, *date); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(markdown, man, version, date string) error {
	if markdown != "" {
		pages, err := app.ReferencePages(commands.All()...)
		if err != nil {
			return err
		}
		if err = write(markdown, "*.md", pages); err != nil {
			return err
		}
	}
	if man == "" {
		return nil
	}
	pages, err := app.ManPages(version, date, commands.All()...)
	if err != nil {
		return err
	}
	for i, p := range pages {
		if pages[i], err = compressed(p); err != nil {
			return err
		}
	}
	return write(man, "*.1.gz", pages)
}

// write writes pages in dir, in place of the files of pattern there: those
// of the commands bp no longer has go away.
func write(dir, pattern string, pages []app.Page) error {
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // Documentation, for everyone.
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}
	old, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return fmt.Errorf("failed to list %s: %w", dir, err)
	}
	for _, path := range old {
		if err = os.Remove(path); err != nil {
			return fmt.Errorf("failed to remove a page: %w", err)
		}
	}
	for _, p := range pages {
		//nolint:gosec // Documentation, for everyone.
		if err = os.WriteFile(filepath.Join(dir, p.Name), []byte(p.Text), 0o644); err != nil {
			return fmt.Errorf("failed to write a page: %w", err)
		}
	}
	return nil
}

// compressed is p as man pages are installed. The same page always gives the
// same file: gzip gets neither its name nor a time.
func compressed(p app.Page) (app.Page, error) {
	var b bytes.Buffer
	w, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err == nil {
		_, err = w.Write([]byte(p.Text))
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return p, fmt.Errorf("failed to compress %s: %w", p.Name, err)
	}
	return app.Page{Name: p.Name + ".gz", Text: b.String()}, nil
}
