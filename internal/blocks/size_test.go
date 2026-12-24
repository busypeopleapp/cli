package blocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/blocks"
)

func TestParseSize(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int64{
		"0": 0, "1024": 1024, "12 B": 12, "500MB": 500 << 20, "1.5 GB": 3 << 29, "1,5 Go": 3 << 29, "2t": 2 << 40,
		"3KB": 3 << 10, "9223372036854775807": 9223372036854775807,
	} {
		n, ok := blocks.ParseSize(text)
		assert.True(t, ok, text)
		assert.Equal(t, want, n, text)
	}
	for _, text := range []string{"", "GB", "ten GB", "-1GB", "-1", "1.5", "10 apples", "10KMB", "9999999999TB", "NaN"} {
		_, ok := blocks.ParseSize(text)
		assert.False(t, ok, text)
	}
}

func TestExactSize(t *testing.T) {
	t.Parallel()
	for n, want := range map[int64]string{
		0: "0", 1000: "1000", 1536: "1536", 2048: "2KB", 10 << 30: "10GB", 3 << 29: "1536MB", 5 << 50: "5120TB",
	} {
		assert.Equal(t, want, blocks.ExactSize(n))
		back, ok := blocks.ParseSize(want)
		assert.True(t, ok)
		assert.Equal(t, n, back)
	}
}
