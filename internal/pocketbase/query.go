package pocketbase

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type PageMeta struct {
	Page       int `json:"page"`
	PerPage    int `json:"perPage"`
	TotalItems int `json:"totalItems"`
	TotalPages int `json:"totalPages"`
}

type QueryResult struct {
	Rows []map[string]any
	Meta *PageMeta
}

// Query issues a fresh GET, retrying only the first 401 with a new session.
func (c *Client) Query(ctx context.Context, target Target, endpoint string, params map[string]string, single bool) (QueryResult, error) {
	for attempt := 0; ; attempt++ {
		s, err := c.sessionFor(ctx, target)
		if err != nil {
			return QueryResult{}, err
		}
		payload, err := getJSON(ctx, s.sdk, endpoint, params, single)
		if err != nil {
			var auth *AuthError
			if errors.As(err, &auth) && auth.Status == http.StatusUnauthorized {
				c.discard(target.aliases(), s)
				if attempt == 0 {
					continue
				}
			}
			return QueryResult{}, err
		}
		var result QueryResult
		if single {
			result = ParseSingleResult(payload)
		} else {
			result = ParseItemsResult(payload)
		}
		if fields, ok := params["fields"]; ok {
			project(result.Rows, fields)
		}
		return result, nil
	}
}

func RecordsParams(page, perPage int, sortBy, filter string, fields []string) map[string]string {
	params := map[string]string{}
	if page > 0 {
		params["page"] = strconv.Itoa(page)
	}
	if perPage > 0 {
		params["perPage"] = strconv.Itoa(perPage)
	}
	if strings.TrimSpace(sortBy) != "" {
		params["sort"] = sortBy
	}
	if strings.TrimSpace(filter) != "" {
		params["filter"] = filter
	}
	if len(fields) > 0 {
		params["fields"] = strings.Join(fields, ",")
	}
	return params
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
	return BuildCollectionsEndpoint() + "/" + escapeSegment(name)
}

func BuildRecordsEndpoint(collection string) string {
	return BuildCollectionEndpoint(collection) + "/records"
}

func BuildRecordEndpoint(collection, id string) string {
	return BuildRecordsEndpoint(collection) + "/" + escapeSegment(id)
}

func escapeSegment(s string) string {
	// ResolveReference would collapse dot-only segments.
	if s == "." || s == ".." {
		return strings.Repeat("%2E", len(s))
	}
	return url.PathEscape(s)
}

func extractRows(payload map[string]any) []map[string]any {
	for _, key := range []string{"items", "records"} {
		if items, ok := payload[key].([]any); ok {
			return objectRows(items)
		}
	}
	if len(payload) == 0 {
		return []map[string]any{}
	}
	return []map[string]any{payload}
}

func objectRows(items []any) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if row, ok := item.(map[string]any); ok {
			rows = append(rows, row)
		}
	}
	return rows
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
	case json.Number:
		n, _ := t.Int64()
		return int(n)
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
