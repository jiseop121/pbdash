package output

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/pocketbase"
)

func RenderQueryResult(format, outPath string, result pocketbase.QueryResult) (string, error) {
	normalized, err := ValidateOptions(format, outPath)
	if err != nil {
		return "", err
	}

	return Render(normalized, outPath, result)
}

// Render takes the normalized format returned by ValidateOptions.
func Render(normalized, outPath string, result pocketbase.QueryResult) (string, error) {
	columns := CollectColumns(result.Rows)
	if normalized == "table" {
		output := RenderTable(columns, result.Rows)
		if result.Meta != nil {
			output = output + fmt.Sprintf("\npage=%d perPage=%d totalItems=%d totalPages=%d", result.Meta.Page, result.Meta.PerPage, result.Meta.TotalItems, result.Meta.TotalPages)
		}
		return output, nil
	}

	if err := export(outPath, normalized, columns, result.Rows); err != nil {
		return "", apperr.RuntimeErr(fmt.Sprintf("Could not write output file %q.", outPath), "Check directory existence and write permission.", err).WithCode("export_failed")
	}
	return fmt.Sprintf("Exported %d rows to %s (format=%s)", len(result.Rows), outPath, normalized), nil
}

func RenderTableRows(rows []map[string]any) string {
	cols := CollectColumns(rows)
	return RenderTable(cols, rows)
}

func ValidateOptions(format, out string) (string, error) {
	normalized, err := ValidateFormat(format)
	if err != nil {
		return "", apperr.Invalid("Unsupported output format.", "Use one of: table, csv, markdown.")
	}
	if normalized == "table" && strings.TrimSpace(out) != "" {
		return "", apperr.Invalid("`--out` cannot be used when `--format` is `table`.", "Remove `--out` or switch to `csv`/`markdown`.")
	}
	if (normalized == "csv" || normalized == "markdown") && strings.TrimSpace(out) == "" {
		return "", apperr.Invalid("Missing required option `--out` when `--format` is `csv` or `markdown`.", "Example: --format csv --out ./records.csv")
	}
	return normalized, nil
}

func RenderTable(columns []string, rows []map[string]any) string {
	if len(columns) == 0 {
		columns = []string{"result"}
	}

	widths := make([]int, len(columns))
	upper := make([]string, len(columns))
	for i, c := range columns {
		upper[i] = strings.ToUpper(strings.ReplaceAll(c, "_", " "))
		widths[i] = len(upper[i])
	}

	grid := make([][]string, len(rows))
	for i, row := range rows {
		grid[i] = make([]string, len(columns))
		for j, col := range columns {
			cell := FormatValue(row[col])
			grid[i][j] = cell
			if len(cell) > widths[j] {
				widths[j] = len(cell)
			}
		}
	}

	var b strings.Builder
	separator := func() {
		b.WriteString("+")
		for _, w := range widths {
			b.WriteString(strings.Repeat("-", w+2))
			b.WriteString("+")
		}
		b.WriteString("\n")
	}
	rowWriter := func(vals []string) {
		b.WriteString("|")
		for i, v := range vals {
			b.WriteString(" ")
			b.WriteString(v)
			b.WriteString(strings.Repeat(" ", widths[i]-len(v)+1))
			b.WriteString("|")
		}
		b.WriteString("\n")
	}

	separator()
	rowWriter(upper)
	separator()
	for _, row := range grid {
		rowWriter(row)
	}
	separator()
	b.WriteString(fmt.Sprintf("%d rows", len(rows)))
	return b.String()
}

func FormatValue(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		if n, ok := legacyFloat(t); ok {
			return strconv.FormatFloat(n, 'g', -1, 64)
		}
		return t.String()
	case fmt.Stringer:
		return t.String()
	case float64, float32, int, int64, int32, uint, uint64, bool:
		return fmt.Sprintf("%v", t)
	default:
		b, err := json.Marshal(textValue(t))
		if err != nil {
			return fmt.Sprintf("%v", t)
		}
		return string(b)
	}
}

// Text formats historically used float64. Retain that notation in the
// safe integer range, but never round large IDs or mutate the JSON result.
func legacyFloat(n json.Number) (float64, bool) {
	f, err := n.Float64()
	return f, err == nil && f > -(1<<53) && f < 1<<53
}

func textValue(value any) any {
	switch v := value.(type) {
	case json.Number:
		if n, ok := legacyFloat(v); ok {
			return n
		}
	case []any:
		if v == nil {
			return nil
		}
		copy := make([]any, len(v))
		for i, item := range v {
			copy[i] = textValue(item)
		}
		return copy
	case map[string]any:
		if v == nil {
			return nil
		}
		copy := make(map[string]any, len(v))
		for k, item := range v {
			copy[k] = textValue(item)
		}
		return copy
	}
	return value
}

func ValidateFormat(format string) (string, error) {
	if strings.TrimSpace(format) == "" {
		return "table", nil
	}
	format = strings.ToLower(format)
	switch format {
	case "table", "csv", "markdown":
		return format, nil
	default:
		return "", fmt.Errorf("unsupported format %q", format)
	}
}

func CollectColumns(rows []map[string]any) []string {
	keys := map[string]struct{}{}
	for _, row := range rows {
		for k := range row {
			keys[k] = struct{}{}
		}
	}
	cols := make([]string, 0, len(keys))
	for k := range keys {
		cols = append(cols, k)
	}
	sort.Slice(cols, func(i, j int) bool {
		if cols[i] == cols[j] {
			return false
		}
		pi := columnPriority(cols[i])
		pj := columnPriority(cols[j])
		if pi != pj {
			return pi < pj
		}
		return cols[i] < cols[j]
	})
	return cols
}

func columnPriority(col string) int {
	switch col {
	case "id":
		return 0
	case "title":
		return 1
	case "created":
		return 2
	default:
		return 3
	}
}
