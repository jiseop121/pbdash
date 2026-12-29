package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func seedUsers(tb testing.TB, n int) string {
	tb.Helper()
	tb.Setenv(superuserKeyEnv, "")
	dir := tb.TempDir()
	key := make([]byte, 32)
	require.NoError(tb, os.WriteFile(filepath.Join(dir, "superusers.key"), []byte(base64.StdEncoding.EncodeToString(key)), 0600))
	users := make([]Superuser, n)
	for i := range users {
		enc, err := encryptPassword(key, fmt.Sprintf("sample %d", i))
		require.NoError(tb, err)
		users[i] = Superuser{DBAlias: "db", Alias: fmt.Sprintf("user-%05d", i), Email: "test@example.com", PasswordEnc: enc}
	}
	data, err := json.MarshalIndent(users, "", "  ")
	require.NoError(tb, err)
	require.NoError(tb, os.WriteFile(filepath.Join(dir, "superusers.json"), data, 0600))
	return dir
}

func BenchmarkConfigList(b *testing.B) {
	for _, n := range []int{1, 100, 1000} {
		b.Run(fmt.Sprintf("users-%d", n), func(b *testing.B) {
			s := NewStore(seedUsers(b, n)).Accounts()
			for b.Loop() {
				users, err := s.ListByDB("db")
				if err != nil || len(users) != n {
					b.Fatalf("list count %d, err %v", len(users), err)
				}
			}
		})
	}
}
