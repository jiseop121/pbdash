package pocketbase

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordResponseProjection(t *testing.T) {
	const rows = `[{"id":"1","n":9007199254740993,"items":[null,true,{"n":12345678901234567890123}],"secret":"x"},{"id":"2"}]`
	const projected = `[{"items":[null,true,{"n":12345678901234567890123}],"n":9007199254740993},{}]`
	for _, tc := range []struct {
		name, body         string
		single             bool
		wantRows, wantMeta string
	}{
		{"page", `{"items":` + rows + `,"page":2,"perPage":2,"totalItems":4,"totalPages":2}`, false, projected, `{"page":2,"perPage":2,"totalItems":4,"totalPages":2}`},
		{"legacy", `{"records":` + rows + `}`, false, projected, "null"},
		{"array", rows, false, projected, "null"},
		{"empty", `{"items":[]}`, false, "[]", "null"},
		{"single", `{"id":"omit","items":[{"secret":"nested"}],"records":[{}],"page":10}`, true, `[{"items":[{"secret":"nested"}]}]`, "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					return response(200, `{"token":"t"}`), nil
				}
				assert.Equal(t, "n,items", r.URL.Query().Get("fields"))
				return response(200, tc.body), nil
			})
			endpoint := BuildRecordsEndpoint("posts")
			if tc.single {
				endpoint = BuildRecordEndpoint("posts", "1")
			}
			result, err := c.Query(t.Context(), testTarget(), endpoint, map[string]string{"fields": "n,items"}, tc.single)
			require.NoError(t, err)
			got, err := json.Marshal(result.Rows)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRows, string(got))
			meta, err := json.Marshal(result.Meta)
			require.NoError(t, err)
			assert.JSONEq(t, tc.wantMeta, string(meta))
		})
	}
}

func TestCollectionFieldsPreservesUnknownKeys(t *testing.T) {
	for _, tc := range []struct{ body, name string }{
		{`{"fields":[{"name":"new"}],"schema":[{"name":"old"}],"extra":42}`, "new"},
		{`{"schema":[{"name":"old"}],"extra":42}`, "old"},
	} {
		c := testClient(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPost {
				return response(200, `{"token":"t"}`), nil
			}
			return response(200, tc.body), nil
		})
		result, err := c.Query(t.Context(), testTarget(), BuildCollectionEndpoint("posts"), nil, true)
		require.NoError(t, err)
		require.Len(t, result.Rows, 1)
		assert.Equal(t, []map[string]any{{"name": tc.name}}, CollectionFields(result.Rows[0]))
		got, err := json.Marshal(result.Rows[0])
		require.NoError(t, err)
		assert.JSONEq(t, tc.body, string(got))
	}
}

func TestQueryEscapesDynamicSegmentsOnce(t *testing.T) {
	params := RecordsParams(2, 10, "+name", `title="a & b"`, []string{"title", "id"})
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			assert.Equal(t, "/pb"+modern, r.URL.EscapedPath())
			return response(200, `{"token":"t"}`), nil
		}
		assert.Equal(t, "/pb/api/collections/a%2Fb%20%25/records/..%2Frec%3F", r.URL.EscapedPath())
		assert.Equal(t, `fields=title%2Cid&filter=title%3D%22a+%26+b%22&page=2&perPage=10&sort=%2Bname`, r.URL.RawQuery)
		return response(200, `{"title":"ok"}`), nil
	})
	_, err := c.Query(t.Context(), testTarget(), BuildRecordEndpoint("a/b %", "../rec?"), params, true)
	require.NoError(t, err)
}

func TestCollectionFieldsAbsent(t *testing.T) {
	assert.Empty(t, CollectionFields(map[string]any{"name": "posts"}))
	assert.Empty(t, CollectionFields(map[string]any{"fields": []any{}, "schema": []any{map[string]any{"name": "old"}}}))
}

func TestDotIDsStayInsideCollectionPath(t *testing.T) {
	c := testClient(func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "/pb/api/collections/%2E/records/%2E%2E", r.URL.EscapedPath())
		return response(200, `{"title":"ok"}`), nil
	})
	_, err := getJSON(t.Context(), c.newSDKClient(testTarget().BaseURL), BuildRecordEndpoint(".", ".."), nil, true)
	require.NoError(t, err)
}

func TestMalformedListsAreNotPartialSuccess(t *testing.T) {
	for _, body := range []string{`{"items":[{"id":"1"},null,{"id":"2"}]}`, `{"items":null,"totalItems":0}`, `{"records":{}}`, `{"items":false,"records":[]}`, `[{},1]`, `{"unexpected":true}`} {
		t.Run(body, func(t *testing.T) {
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					return response(200, `{"token":"ok"}`), nil
				}
				return response(200, body), nil
			})
			res, err := c.Query(t.Context(), testTarget(), BuildRecordsEndpoint("posts"), nil, false)
			require.Error(t, err)
			assert.Empty(t, res.Rows)
		})
	}
}
