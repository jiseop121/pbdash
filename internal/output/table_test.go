package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/pocketbase"
)

func TestRenderQueryResultTableIncludesRows(t *testing.T) {
	result := pocketbase.QueryResult{Rows: []map[string]any{{"id": "1", "title": "hello"}}}
	out, err := Render("table", "", result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "1 rows") {
		t.Fatalf("missing rows suffix: %s", out)
	}
	if !strings.Contains(out, "ID") {
		t.Fatalf("missing table header: %s", out)
	}
}

func TestValidateOptionsCSVRequiresOut(t *testing.T) {
	_, err := ValidateOptions("csv", "")
	if err == nil {
		t.Fatalf("expected error")
	}
	if apperr.ExitCode(err) != 2 {
		t.Fatalf("exit code mismatch: got=%d want=2", apperr.ExitCode(err))
	}
}

func TestRenderQueryResultEmptyTableShowsZeroRows(t *testing.T) {
	out, err := Render("table", "", pocketbase.QueryResult{Rows: []map[string]any{}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "0 rows") {
		t.Fatalf("expected zero rows output: %s", out)
	}
}

func TestRenderQueryResultEmptyCSVUsesFallbackHeader(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "empty.csv")
	msg, err := Render("csv", outPath, pocketbase.QueryResult{Rows: []map[string]any{}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(msg, "Exported 0 rows") {
		t.Fatalf("unexpected export summary: %s", msg)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if !strings.HasPrefix(string(data), "result") {
		t.Fatalf("missing fallback header in csv: %q", string(data))
	}
}

func TestCollectColumnsPriorityOrdering(t *testing.T) {
	rows := []map[string]any{{
		"z":       "v",
		"created": "2026-01-01",
		"title":   "hello",
		"id":      "1",
		"a":       "b",
	}}

	cols := CollectColumns(rows)
	want := []string{"id", "title", "created", "a", "z"}
	if len(cols) != len(want) {
		t.Fatalf("column count mismatch: got=%d want=%d (%v)", len(cols), len(want), cols)
	}
	for i := range want {
		if cols[i] != want[i] {
			t.Fatalf("column order mismatch at %d: got=%q want=%q (%v)", i, cols[i], want[i], cols)
		}
	}
}

func TestTablePreservesSpacingAndPageSummary(t *testing.T) {
	result := pocketbase.QueryResult{
		Rows: []map[string]any{
			{"id": "A", "is_ok": true, "score": -42},
			{"id": "B22", "is_ok": false},
		},
		Meta: &pocketbase.PageMeta{Page: 1, PerPage: 2, TotalItems: 3, TotalPages: 2},
	}
	got, err := Render("table", "", result)
	if err != nil {
		t.Fatal(err)
	}
	const border = "+-----+-------+-------+\n"
	want := border + "| ID  | IS OK | SCORE |\n" + border +
		"| A   | true  | -42   |\n" +
		"| B22 | false |       |\n" + border +
		"2 rows\npage=1 perPage=2 totalItems=3 totalPages=2"
	if got != want {
		t.Fatalf("unexpected table: %q", got)
	}
	if got := RenderTable(nil, nil, nil); got != "+--------+\n| RESULT |\n+--------+\n+--------+\n0 rows" {
		t.Fatalf("unexpected empty table: %q", got)
	}
}

func TestValidateOptionsPreservesFormatRules(t *testing.T) {
	for _, tc := range []struct {
		format, path, want string
	}{
		{"", "", "table"}, {" ", "", "table"}, {"TABLE", "", "table"},
		{"CSV", "posts.csv", "csv"}, {"Markdown", "posts.md", "markdown"},
		{"table", "posts.txt", ""}, {"markdown", " ", ""}, {"json", "", ""},
	} {
		got, err := ValidateOptions(tc.format, tc.path)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("ValidateOptions(%q, %q) = %q, %v", tc.format, tc.path, got, err)
		}
	}
}
