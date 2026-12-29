package cli

import (
	"strings"

	"github.com/jiseop121/pbdash/internal/pocketbase"
)

type RecordsQueryState struct {
	Collection string
	Page       int
	PerPage    int
	Sort       string
	Filter     string
	Fields     []string
}

func (s RecordsQueryState) QueryParams() map[string]string {
	return pocketbase.RecordsParams(s.Page, s.PerPage, s.Sort, s.Filter, s.Fields)
}

func normalizeColumns(cols []string) []string {
	set := map[string]struct{}{}
	cleaned := make([]string, 0, len(cols))
	for _, col := range cols {
		col = strings.TrimSpace(col)
		if col == "" {
			continue
		}
		if _, ok := set[col]; ok {
			continue
		}
		set[col] = struct{}{}
		cleaned = append(cleaned, col)
	}
	return cleaned
}
