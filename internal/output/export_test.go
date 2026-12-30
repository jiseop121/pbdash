package output

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestExportPreservesBytesAndPropagatesFailures(t *testing.T) {
	cols := []string{"id", "title"}
	rows := []map[string]any{{"id": 1, "title": "one, two | three"}}
	for format, want := range map[string]string{
		"csv":      "id,title\n1,\"one, two | three\"\n",
		"markdown": "| id | title |\n| --- | --- |\n| 1 | one, two \\| three |\n",
	} {
		var output strings.Builder
		require.NoError(t, writeRows(&output, format, cols, rows))
		require.Equal(t, want, output.String())
		require.ErrorIs(t, writeRows(brokenWriter{}, format, cols, rows), io.ErrClosedPipe)
		dir := t.TempDir()
		target := filepath.Join(dir, "preserved")
		require.NoError(t, os.Mkdir(target, 0700))
		var pathErr *os.LinkError
		require.True(t, errors.As(export(target, format, cols, rows), &pathErr))
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.True(t, entries[0].IsDir())
	}
}
