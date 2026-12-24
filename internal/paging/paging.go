// Package paging fetches the lists of the API page by page, through the
// Range and Content-Range headers (items=0-99/250), for the list commands'
// --limit and --all.
package paging

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// MaxPageSize is the most items the server sends in one page.
const MaxPageSize = 100

// unit is the unit of the Range headers.
const unit = "items"

// Options are how many items a list command wants.
type Options struct {
	// Limit is the most items to fetch; ignored with All.
	Limit int
	// All fetches every page.
	All bool
}

// Page is one answer of a list route: its items, and its Content-Range
// header, empty when the answer holds the whole list.
type Page[T any] struct {
	Items        []T
	ContentRange string
}

// ContentRange is a parsed Content-Range header: the items [Start, End] of
// Total.
type ContentRange struct {
	Start int
	End   int
	Total int
}

// Range returns the Range header asking for count items from start.
func Range(start, count int) string {
	return fmt.Sprintf("%s=%d-%d", unit, start, start+count-1)
}

// ParseContentRange parses a Content-Range header (items=0-99/250); ok is
// false when it is not one.
func ParseContentRange(header string) (ContentRange, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(header), unit+"=")
	if !ok {
		return ContentRange{}, false
	}
	span, total, ok := strings.Cut(rest, "/")
	if !ok {
		return ContentRange{}, false
	}
	first, last, ok := strings.Cut(span, "-")
	if !ok {
		return ContentRange{}, false
	}
	var cr ContentRange
	var err error
	if cr.Start, err = strconv.Atoi(first); err != nil {
		return ContentRange{}, false
	}
	if cr.End, err = strconv.Atoi(last); err != nil {
		return ContentRange{}, false
	}
	if cr.Total, err = strconv.Atoi(total); err != nil {
		return ContentRange{}, false
	}
	if cr.Start < 0 || cr.End < cr.Start || cr.Total < 0 {
		return ContentRange{}, false
	}
	return cr, true
}

// Raw returns the answer of a list route whose 206 the API spec does not
// declare, so the generated client leaves it in raw: ok when there, else
// raw decoded, else an empty answer.
func Raw[R any](ok *R, raw []byte) (*R, error) {
	if ok != nil {
		return ok, nil
	}
	out := new(R)
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("unreadable list: %w", err)
	}
	return out, nil
}

// Body returns the answer of a list route: the server answers 200 when
// the whole list fits, 206 with a part of it otherwise, and the generated
// client fills JSON200 or JSON206 accordingly. An empty answer when
// neither is there.
func Body[R any](ok, partial *R) *R {
	switch {
	case ok != nil:
		return ok
	case partial != nil:
		return partial
	default:
		return new(R)
	}
}

// Fetch calls fetch with the Range header of each page, until it has
// Limit items or, with All, until the last page, and hands each item to
// add as soon as its page arrives (for --jsonl, or a table that fills).
func Fetch[T any](
	ctx context.Context,
	opts Options,
	fetch func(ctx context.Context, rangeHeader string) (Page[T], error),
	add func(T) error,
) error {
	start, remaining := 0, opts.Limit
	for {
		size := MaxPageSize
		if !opts.All {
			size = min(size, remaining)
		}
		if size <= 0 {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("list interrupted: %w", err)
		}
		page, err := fetch(ctx, Range(start, size))
		if err != nil {
			return err
		}
		for _, item := range page.Items {
			if err = add(item); err != nil {
				return err
			}
		}
		cr, ok := ParseContentRange(page.ContentRange)
		if !ok || len(page.Items) == 0 || cr.End+1 >= cr.Total {
			return nil
		}
		start = cr.End + 1
		remaining -= len(page.Items)
	}
}
