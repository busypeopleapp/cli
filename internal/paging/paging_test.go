package paging_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/paging"
)

func TestParseContentRange(t *testing.T) {
	t.Parallel()
	cr, ok := paging.ParseContentRange("items=0-99/250")
	require.True(t, ok)
	assert.Equal(t, paging.ContentRange{Start: 0, End: 99, Total: 250}, cr)
	for _, bad := range []string{"", "bytes=0-1/2", "items=5-1/9", "items=a-1/2", "items=0-1", "items=0/2"} {
		_, ok = paging.ParseContentRange(bad)
		assert.False(t, ok, bad)
	}
}

func TestRange(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "items=100-199", paging.Range(100, 100))
}

// server serves a list of total ints like the server: the whole list
// without Content-Range when it fits, pages of MaxPageSize at most.
func server(t *testing.T, total int, ranges *[]string) func(context.Context, string) (paging.Page[int], error) {
	t.Helper()
	return func(_ context.Context, rangeHeader string) (paging.Page[int], error) {
		*ranges = append(*ranges, rangeHeader)
		var start, end int
		_, err := fmt.Sscanf(rangeHeader, "items=%d-%d", &start, &end)
		require.NoError(t, err)
		require.LessOrEqual(t, end-start+1, paging.MaxPageSize)
		if start == 0 && end+1 >= total {
			items := make([]int, total)
			for i := range items {
				items[i] = i
			}
			return paging.Page[int]{Items: items}, nil
		}
		end = min(end, total-1)
		items := make([]int, 0, end-start+1)
		for i := start; i <= end; i++ {
			items = append(items, i)
		}
		return paging.Page[int]{Items: items, ContentRange: fmt.Sprintf("items=%d-%d/%d", start, end, total)}, nil
	}
}

func TestFetch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		total  int
		opts   paging.Options
		want   int
		ranges []string
	}{
		{
			name:   "limit within one page",
			total:  250,
			opts:   paging.Options{Limit: 30},
			want:   30,
			ranges: []string{"items=0-29"},
		},
		{name: "small list", total: 5, opts: paging.Options{Limit: 30}, want: 5, ranges: []string{"items=0-29"}},
		{
			name: "limit over pages", total: 250, opts: paging.Options{Limit: 150}, want: 150,
			ranges: []string{"items=0-99", "items=100-149"},
		},
		{
			name: "all", total: 250, opts: paging.Options{Limit: 30, All: true}, want: 250,
			ranges: []string{"items=0-99", "items=100-199", "items=200-299"},
		},
		{name: "all of nothing", total: 0, opts: paging.Options{All: true}, want: 0, ranges: []string{"items=0-99"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ranges []string
			var got []int
			err := paging.Fetch(t.Context(), tt.opts, server(t, tt.total, &ranges), func(i int) error {
				got = append(got, i)
				return nil
			})
			require.NoError(t, err)
			assert.Len(t, got, tt.want)
			for i, v := range got {
				assert.Equal(t, i, v)
			}
			assert.Equal(t, tt.ranges, ranges)
		})
	}
}

func TestFetchErrors(t *testing.T) {
	t.Parallel()
	errBoom := errors.New("boom")
	var ranges []string
	err := paging.Fetch(t.Context(), paging.Options{All: true}, server(t, 250, &ranges), func(i int) error {
		if i == 120 {
			return errBoom
		}
		return nil
	})
	require.ErrorIs(t, err, errBoom)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = paging.Fetch(ctx, paging.Options{All: true}, server(t, 250, &ranges), func(int) error { return nil })
	require.ErrorIs(t, err, context.Canceled)
}

func TestBody(t *testing.T) {
	t.Parallel()
	ok, partial := &struct{ N int }{1}, &struct{ N int }{2}
	assert.Equal(t, 1, paging.Body(ok, partial).N)
	assert.Equal(t, 2, paging.Body(nil, partial).N)
	assert.Equal(t, 0, paging.Body[struct{ N int }](nil, nil).N)
}

func TestRaw(t *testing.T) {
	t.Parallel()
	type list struct {
		List []int `json:"list"`
	}
	ok := &list{List: []int{1}}
	got, err := paging.Raw(ok, []byte(`{"list":[2]}`))
	require.NoError(t, err)
	assert.Same(t, ok, got)

	got, err = paging.Raw[list](nil, []byte(`{"list":[2,3]}`))
	require.NoError(t, err)
	assert.Equal(t, []int{2, 3}, got.List, "a 206 the client left raw")

	got, err = paging.Raw[list](nil, nil)
	require.NoError(t, err)
	assert.Empty(t, got.List)

	_, err = paging.Raw[list](nil, []byte(`{`))
	assert.Error(t, err)
}
