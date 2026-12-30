package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCredentialCostIntegration(t *testing.T) {
	for _, n := range []int{1, 100, 1000} {
		t.Run(fmt.Sprintf("users-%d", n), func(t *testing.T) {
			dir := seedUsers(t, n)
			s := NewStore(dir)
			reads := map[string]int{}
			var encrypted, decrypted int
			s.readFile = func(path string) ([]byte, error) {
				reads[filepath.Base(path)]++
				return os.ReadFile(path)
			}
			s.encrypt = func(key []byte, plain string) (string, error) {
				encrypted++
				return encryptPassword(key, plain)
			}
			s.decrypt = func(key []byte, enc string) (string, error) {
				decrypted++
				return decryptPassword(key, enc)
			}

			var password func() (string, error)
			err := s.View(t.Context(), func(tx *Tx) error {
				all, err := tx.SU.List()
				require.NoError(t, err)
				users, err := tx.SU.ListByDB("db")
				require.NoError(t, err)
				require.Len(t, users, n)
				assert.Equal(t, all, users)
				assert.Empty(t, users[0].Password)
				assert.Empty(t, users[0].PasswordEnc)
				assert.Zero(t, reads[keyFile])
				_, password, _, err = tx.Credential("db", users[0].Alias)
				return err
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]int{keyFile: 1, userFile: 1}, reads)
			assert.Zero(t, decrypted)
			got, err := password()
			require.NoError(t, err)
			assert.Equal(t, "sample 0", got)
			assert.Equal(t, 1, decrypted)

			clear(reads)
			decrypted = 0
			err = s.Update(t.Context(), func(tx *Tx) error {
				added, err := tx.SU.AddReturning("db", "new", "new@example.com", "pw")
				require.NoError(t, err)
				assert.Equal(t, Superuser{DBAlias: "db", Alias: "new", Email: "new@example.com"}, added)
				return nil
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]int{keyFile: 1, userFile: 1}, reads)
			assert.Equal(t, 1, encrypted)
			assert.Equal(t, n, decrypted)
		})
	}
}
