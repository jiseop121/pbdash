//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	email    = "root@example.com"
	password = "pass123456"
	firstID  = "post00000000001"
	secondID = "post00000000002"
)

func startPocketBase(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("POCKETBASE_BIN")
	if bin == "" {
		bin = "pocketbase"
	}
	bin, err := exec.LookPath(bin)
	require.NoError(t, err, "set POCKETBASE_BIN to a PocketBase executable")
	bin, err = filepath.Abs(bin)
	require.NoError(t, err)

	// PocketBase defaults to paths next to its executable, even with cmd.Dir set.
	dir := t.TempDir()
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), bin, append(args,
			"--dir="+filepath.Join(dir, "pb_data"),
			"--hooksDir="+filepath.Join(dir, "pb_hooks"),
			"--migrationsDir="+filepath.Join(dir, "pb_migrations"),
			"--publicDir="+filepath.Join(dir, "pb_public"),
		)...)
		cmd.Dir = dir
		return cmd
	}

	version, err := command("--version").Output()
	require.NoError(t, err)
	t.Log(strings.TrimSpace(string(version)))
	var major, minor int
	_, err = fmt.Sscanf(string(version), "pocketbase version %d.%d", &major, &minor)
	require.NoError(t, err)
	legacy := major == 0 && minor < 23
	account := "superuser"
	if legacy {
		account = "admin"
		// Legacy admin create reports success even on an uninitialized database.
		out, err := command("migrate", "up").CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	out, err := command(account, "create", email, password).CombinedOutput()
	require.NoError(t, err, "%s", out)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())

	var logs bytes.Buffer
	server := command("serve", "--http="+addr)
	server.Stdout, server.Stderr = &logs, &logs
	require.NoError(t, server.Start())
	t.Cleanup(func() {
		// t.Context is canceled before cleanups run.
		_ = server.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	})

	baseURL := "http://" + addr
	client := &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	require.Eventually(t, func() bool {
		resp, err := client.Get(baseURL + "/api/health")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 20*time.Second, 50*time.Millisecond)
	seedPosts(t, client, baseURL, legacy)
	return baseURL
}

// Only this fixture writes to the freshly started loopback server. pbdash
// receives no token and has to authenticate independently for every process.
func seedPosts(t *testing.T, client *http.Client, baseURL string, legacy bool) {
	t.Helper()
	authPath, fields := "/api/collections/_superusers/auth-with-password", "fields"
	if legacy {
		authPath, fields = "/api/admins/auth-with-password", "schema"
	}
	var auth struct{ Token string }
	post := func(path string, payload any) []byte {
		t.Helper()
		body, err := json.Marshal(payload)
		require.NoError(t, err)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+path, bytes.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if auth.Token != "" {
			req.Header.Set("Authorization", auth.Token)
		}
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, "seeding %s: %s", path, data)
		return data
	}
	data := post(authPath, map[string]string{"identity": email, "password": password})
	require.NoError(t, json.Unmarshal(data, &auth))
	require.NotEmpty(t, auth.Token)
	post("/api/collections", map[string]any{
		"name": "posts", "type": "base",
		fields: []map[string]any{
			{"name": "title", "type": "text"},
			{"name": "status", "type": "text"},
			{"name": "score", "type": "number"},
			{"name": "active", "type": "bool"},
			{"name": "details", "type": "json", "options": map[string]int{"maxSize": 2048}},
		},
	})
	for _, row := range []map[string]any{
		{"id": firstID, "title": "Alpha", "status": "open", "score": 10, "active": true, "details": map[string]any{"tags": []string{"sample"}, "note": nil}},
		{"id": secondID, "title": "Beta", "status": "open", "score": 20},
		{"id": "post00000000003", "title": "Gamma", "status": "closed", "score": 30},
	} {
		post("/api/collections/posts/records", row)
	}
}
