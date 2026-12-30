package pocketbase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	pbclient "github.com/mrchypark/pocketbase-client"
)

func (c *Client) GetJSON(ctx context.Context, baseURL, token, endpoint string, query map[string]string) (map[string]any, error) {
	sdk := c.newSDKClient(baseURL)
	if formatted := formatTokenForAuthorization(token); formatted != "" {
		sdk.WithToken(formatted)
	}
	return getJSON(ctx, sdk, endpoint, query, false)
}

func getJSON(ctx context.Context, sdk *pbclient.Client, endpoint string, query map[string]string, single bool) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parsed, err := endpointURL(sdk.BaseURL, endpoint)
	if err != nil {
		return nil, err
	}
	q := parsed.Query()
	for k, v := range query {
		if strings.TrimSpace(v) != "" {
			q.Set(k, v)
		}
	}
	parsed.RawQuery = q.Encode()

	var raw json.RawMessage
	if err := sdk.Send(ctx, http.MethodGet, parsed.String(), nil, &raw); err != nil {
		return nil, mapSDKError(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var parsedBody any
	if err := decoder.Decode(&parsedBody); err != nil {
		return nil, err
	}
	switch body := parsedBody.(type) {
	case map[string]any:
		return body, nil
	case []any:
		if !single {
			return map[string]any{"items": body}, nil
		}
	}
	return nil, errors.New("unsupported pocketbase response body")
}

func project(rows []map[string]any, fields string) {
	allowed := map[string]bool{}
	for _, key := range strings.Split(fields, ",") {
		allowed[key] = true
	}
	for _, row := range rows {
		for key := range row {
			if !allowed[key] {
				delete(row, key)
			}
		}
	}
}

// CollectionFields reads both generations of PocketBase metadata without
// changing the original collection object returned to output renderers.
func CollectionFields(collection map[string]any) []map[string]any {
	fields, ok := collection["fields"]
	if !ok {
		fields = collection["schema"]
	}
	items, _ := fields.([]any)
	rows, _ := objectRows(items) // Optional metadata cannot invalidate the raw collection.
	return rows
}
