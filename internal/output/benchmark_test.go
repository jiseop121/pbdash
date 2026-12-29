package output

import (
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/jiseop121/pbdash/internal/pocketbase"
)

func BenchmarkOutput(b *testing.B) {
	for _, n := range []int{20, 1000} {
		rows := make([]map[string]any, n)
		for i := range rows {
			rows[i] = map[string]any{"id": fmt.Sprint(i), "title": "example | post", "active": true, "score": i}
		}
		for _, format := range []string{"table", "csv", "markdown"} {
			b.Run(fmt.Sprintf("%s/%d", format, n), func(b *testing.B) {
				path := ""
				if format != "table" {
					path = b.TempDir() + "/out"
				}
				for b.Loop() {
					if _, err := Render(format, path, pocketbase.QueryResult{Rows: rows}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkRecordsPage(b *testing.B) {
	rows := make([]map[string]any, 1000)
	for i := range rows {
		rows[i] = map[string]any{"id": strconv.Itoa(i), "title": "post", "active": true, "score": json.Number(strconv.Itoa(i))}
	}
	result := pocketbase.QueryResult{
		Rows: rows,
		Meta: &pocketbase.PageMeta{Page: 1, PerPage: len(rows), TotalItems: len(rows), TotalPages: 1},
	}
	for b.Loop() {
		if _, err := Render("table", "", result); err != nil {
			b.Fatal(err)
		}
	}
}
