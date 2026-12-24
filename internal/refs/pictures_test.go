package refs_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

const (
	photoID = "01a2935a-960c-7367-9495-69a09007c770"
	plainID = "01a2935a-960c-7367-9495-69a09007c771"
	photo   = "x-busypeople:file:team.example.com:0199a000-0000-7000-8000-000000000001:" + photoID
)

// pngOf is a w×h PNG.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))))
	return buf.Bytes()
}

func TestPicture(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	file := func(id, mime string, variants ...int) map[string]any {
		list := make([]any, 0, len(variants))
		for _, w := range variants {
			list = append(list, map[string]any{
				"kind": "thumbnail", "width": w, "height": w / 2, "mime_type": "image/png", "size": 10,
			})
		}
		return map[string]any{
			"id": id, "name": "shot.png", "mime_type": mime, "size": 100, "status": "ready",
			"created_at": "2026-12-01T10:00:00Z", "uploaded_at": nil, "width": 1200, "height": 600,
			"variants": list,
		}
	}
	answer := func(pattern string, out any) {
		f.in.Handle(pattern, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		})
	}
	answer("GET /files/"+photoID, file(photoID, "image/png", 200, 400, 800))
	answer("GET /files/"+plainID, file(plainID, "text/plain"))
	var thumbnails atomic.Int32
	f.in.Handle("GET /files/"+photoID+"/variants/thumbnail/400", func(w http.ResponseWriter, _ *http.Request) {
		thumbnails.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngOf(t, 400, 200))
	})

	// 300 pixels asked: the 400 one, the narrowest wide enough.
	for range 2 {
		code, stdout, stderr := f.run(t, "--json", "resolve", "picture", photo)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.JSONEq(t, `{"width": 400, "height": 200}`, stdout)
	}
	assert.Equal(t, int32(1), thumbnails.Load(), "the second one comes from the cache")
	_, err := os.Stat(filepath.Join(f.env["BP_CACHE_DIR"], "images", photoID+"-thumbnail-400"))
	require.NoError(t, err)

	code, _, stderr := f.run(t, "resolve", "picture", plainID)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "not a picture")

	_, err = refs.FileID("x-busypeople:file:team.example.com:ws:nope")
	require.ErrorIs(t, err, refs.ErrNotPicture)
}

func TestPictureDrawn(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var drawn atomic.Int32
	var asked map[string]any
	f.in.Handle("POST /documents/render", func(w http.ResponseWriter, r *http.Request) {
		drawn.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&asked)
		if asked["kind"] == "math" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code": "NoRenderer", "message": "no renderer"}`))
			return
		}
		if asked["source"] == "flowchart" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"code": "InvalidRequest", "message": "invalid request"}`))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngOf(t, 120, 60))
	})

	for range 2 {
		code, stdout, stderr := f.run(t, "--json", "resolve", "picture", output.DiagramPrefix+"flowchart LR\n  a --> b")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.JSONEq(t, `{"width": 120, "height": 60}`, stdout)
	}
	assert.Equal(t, int32(1), drawn.Load(), "the second one comes from the cache")
	assert.Equal(t, "mermaid", asked["kind"])
	assert.Equal(t, "flowchart LR\n  a --> b", asked["source"])
	assert.NotContains(t, asked, "width", "a diagram is drawn at its natural size")

	code, _, _ := f.run(t, "resolve", "picture", output.MathPrefix+"x^2")
	assert.Equal(t, exitcode.Failure, code, "an instance that doesn't draw math: the block shows its source")
	assert.Equal(t, "math", asked["kind"])

	code, _, stderr := f.run(t, "resolve", "picture", output.DiagramPrefix+"flowchart")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "the source can't be drawn")
}
