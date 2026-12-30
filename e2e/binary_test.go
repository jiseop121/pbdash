//go:build integration || e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func cliBinary(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("PBDASH_TEST_BIN"); path != "" {
		bin, err := filepath.Abs(path)
		require.NoError(t, err)
		require.FileExists(t, bin)
		return bin
	}
	bin := filepath.Join(t.TempDir(), "pbdash")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/pbdash").CombinedOutput()
	require.NoError(t, err, "%s", out)
	return bin
}
