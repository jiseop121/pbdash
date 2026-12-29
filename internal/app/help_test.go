package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMachineHelpDefaultsRoundTrip(t *testing.T) {
	t.Setenv("PBDASH_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			fmt.Fprint(w, `{"token":"test"}`)
		case strings.HasSuffix(r.URL.Path, "/records") || strings.HasSuffix(r.URL.Path, "/collections"):
			fmt.Fprint(w, `{"items":[]}`)
		default:
			fmt.Fprint(w, `{"id":"one"}`)
		}
	}))
	defer srv.Close()
	machine(t, 0, "pw", "setup", "--db", "dev", "--url", srv.URL, "--email", "bot@example.org", "--password-stdin", "--default")
	result := machine(t, 0, "", "help")
	var batch []string
	for _, raw := range result["data"].(map[string]any)["commands"].([]any) {
		command := raw.(map[string]any)
		path := command["path"].(string)
		args := strings.Fields(path)
		for _, v := range command["options"].([]any) {
			option := v.(map[string]any)
			name := option["name"].(string)
			if cond, ok := option["requiredWhen"]; ok {
				conditions, ok := cond.([]any)
				require.True(t, ok, "%s %s requires structured conditions", path, name)
				for _, c := range conditions {
					require.IsType(t, map[string]any{}, c)
				}
			}
			if conflicts, ok := option["conflicts"]; ok {
				for _, key := range conflicts.([]any) {
					require.Regexp(t, `^--[a-z-]+$`, key)
				}
			}
			if !strings.HasPrefix(path, "api ") {
				continue
			}
			switch name {
			case "--format":
				require.Nil(t, option["default"])
				require.NotContains(t, option["values"], "table")
				require.Equal(t, map[string]any{"text": "table", "json": nil, "jsonl": nil}, option["defaults"])
			case "--out":
				require.Equal(t, []any{map[string]any{"option": "--format", "values": []any{"csv", "markdown"}}}, option["requiredWhen"])
			case "--view":
				require.NotContains(t, option["values"], "tui")
			}
			if value := option["default"]; value != nil {
				args = append(args, name, fmt.Sprint(value))
			} else if option["required"] == true {
				args = append(args, name, "posts")
			}
		}
		if !strings.HasPrefix(path, "api ") {
			continue
		}
		machine(t, 0, "", args...)
		batch = append(batch, strings.Join(args, " "))
	}
	require.Len(t, batch, 4)
	out, diag := runCLI(t, 0, "", "--jsonl", scriptFile(t, strings.Join(batch, "\n")))
	require.Empty(t, diag)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 4)
	for _, line := range lines {
		var item struct{ OK bool }
		require.NoError(t, json.Unmarshal([]byte(line), &item))
		require.True(t, item.OK)
	}
}
