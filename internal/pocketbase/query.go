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
			result, err = ParseItemsResult(payload)
			if err != nil {
				return QueryResult{}, err
			}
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

func ParseItemsResult(payload map[string]any) (QueryResult, error) {
	raw, present := payload["items"]
	if !present {
		raw = payload["records"]
	}
	items, ok := raw.([]any)
	if !ok {
		return QueryResult{}, errors.New("invalid PocketBase list response")
	}
	rows, err := objectRows(items)
	if err != nil {
		return QueryResult{}, err
	}
	return QueryResult{Rows: rows, Meta: extractMeta(payload)}, nil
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

func objectRows(items []any) ([]map[string]any, error) {
	rows := make([]map[string]any, len(items))
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok || row == nil {
			return nil, errors.New("invalid PocketBase list item")
		}
		rows[i] = row
	}
	return rows, nil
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
