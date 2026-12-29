package pocketbase

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Stub the transport only, so SDK URL, header, body and error handling run normally.
type transportFunc func(*http.Request) (*http.Response, error)

func (send transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return send(r) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func BenchmarkTenQueries(b *testing.B) {
	for _, scenario := range []string{"modern", "legacy", "alternating", "401"} {
		b.Run(scenario, func(b *testing.B) {
			ctx := context.Background()
			endpoint := BuildRecordsEndpoint("posts")
			params := map[string]string{"page": "1", "perPage": "20"}
			var gets int
			send := transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					if scenario == "legacy" && strings.Contains(r.URL.Path, "_superusers") {
						return response(404, ""), nil
					}
					return response(200, `{"token":"token-1"}`), nil
				}
				gets++
				if scenario == "401" && gets == 5 {
					return response(401, ""), nil
				}
				return response(200, `{"items":[{"id":"1","title":"Hello"}],"page":1,"perPage":20,"totalItems":1,"totalPages":1}`), nil
			})
			primary := Target{
				DBAlias: "dev", SuperuserAlias: "root", BaseURL: "https://server-a.test/pb", Email: "root@example.com", Revision: "1",
				Password: func() (string, error) { return "pw", nil },
			}
			secondary := primary
			secondary.DBAlias, secondary.BaseURL = "prod", "https://server-b.test/pb"
			b.ReportAllocs()
			for b.Loop() {
				gets = 0
				c := &Client{httpClient: &http.Client{Transport: send}, now: time.Now}
				for i := range 10 {
					target := primary
					if scenario == "alternating" && i%2 != 0 {
						target = secondary
					}
					result, err := c.Query(ctx, target, endpoint, params, false)
					if err != nil {
						b.Fatal(err)
					}
					if len(result.Rows) != 1 {
						b.Fatal("missing row")
					}
				}
			}
		})
	}
}
