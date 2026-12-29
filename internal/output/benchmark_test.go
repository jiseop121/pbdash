package output

import (
	"fmt"
	"github.com/jiseop121/pbdash/internal/pocketbase"
	"testing"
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
					if _, err := RenderQueryResult(format, path, pocketbase.QueryResult{Rows: rows}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
