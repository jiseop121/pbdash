package pocketbase

import (
	"fmt"
	"net/url"
)

type PageMeta struct {
	Page       int
	PerPage    int
	TotalItems int
	TotalPages int
}

type QueryResult struct {
	Rows []map[string]any
	Meta *PageMeta
}

func ParseItemsResult(payload map[string]any) QueryResult {
	rows := extractRows(payload)
	return QueryResult{Rows: rows, Meta: extractMeta(payload)}
}

func ParseSingleResult(payload map[string]any) QueryResult {
	if payload == nil {
		return QueryResult{Rows: []map[string]any{}}
	}
	return QueryResult{Rows: []map[string]any{payload}}
}

func BuildCollectionsEndpoint() string {
	return "/api/collections"
}

func BuildCollectionEndpoint(name string) string {
	return fmt.Sprintf("/api/collections/%s", url.PathEscape(name))
}

func BuildRecordsEndpoint(collection string) string {
	return fmt.Sprintf("/api/collections/%s/records", url.PathEscape(collection))
}

func BuildRecordEndpoint(collection, id string) string {
	return fmt.Sprintf("/api/collections/%s/records/%s", url.PathEscape(collection), url.PathEscape(id))
}

func extractRows(payload map[string]any) []map[string]any {
	if payload == nil {
		return []map[string]any{}
	}

	if items, ok := payload["items"].([]any); ok {
		rows := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		return rows
	}

	if records, ok := payload["records"].([]any); ok {
		rows := make([]map[string]any, 0, len(records))
		for _, item := range records {
			if row, ok := item.(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		return rows
	}

	if len(payload) == 0 {
		return []map[string]any{}
	}

	return []map[string]any{payload}
}

func extractMeta(payload map[string]any) *PageMeta {
	if payload == nil {
		return nil
	}
	meta := &PageMeta{
		Page:       intFromAny(payload["page"]),
		PerPage:    intFromAny(payload["perPage"]),
		TotalItems: intFromAny(payload["totalItems"]),
		TotalPages: intFromAny(payload["totalPages"]),
	}
	if meta.Page == 0 && meta.PerPage == 0 && meta.TotalItems == 0 && meta.TotalPages == 0 {
		return nil
	}
	return meta
}

func intFromAny(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	default:
		return 0
	}
}
