package pocketbase

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	modern = "/api/collections/_superusers/auth-with-password"
	legacy = "/api/admins/auth-with-password"
)

func testTarget() Target {
	return Target{
		DBAlias: "dev", SuperuserAlias: "root", BaseURL: "https://example.test/pb",
		Email: "root@example.test", Revision: "1",
		Password: func() (string, error) { return "password", nil },
	}
}

func testClient(send transportFunc) *Client {
	c := NewClient()
	c.httpClient.Transport = send
	return c
}

func TestOnlyAuth404SwitchesRoutes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
	}{
		{"400", 400, "", nil}, {"401", 401, "", nil}, {"403", 403, "", nil}, {"429", 429, "", nil}, {"5xx", 503, "", nil},
		{"malformed", 200, "{", nil}, {"empty", 200, `{"token":" "}`, nil},
		{"timeout", 0, "", context.DeadlineExceeded}, {"cancelled", 0, "", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			c := testClient(func(r *http.Request) (*http.Response, error) {
				paths = append(paths, r.URL.Path)
				if tc.err != nil {
					return nil, tc.err
				}
				return response(tc.status, tc.body), nil
			})
			_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
			require.Error(t, err)
			if tc.err != nil {
				assert.ErrorIs(t, err, tc.err)
			}
			assert.Equal(t, []string{"/pb" + modern}, paths)
		})
	}
}

func TestAuthRoutesFollowServerPrefixAndForget404(t *testing.T) {
	const oldBase = "https://example.test/old"
	var paths []string
	supported := "/old" + legacy
	c := testClient(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != supported && r.URL.Path != "/new"+modern {
			return response(404, ""), nil
		}
		return response(200, `{"token":"tok"}`), nil
	})
	check := func(base string, expected ...string) {
		t.Helper()
		paths = nil
		_, err := c.authenticate(t.Context(), c.newSDKClient(base), "email", "pw")
		if supported == "" {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
		assert.Equal(t, expected, paths)
	}
	check(oldBase+"/", "/old"+modern, "/old"+legacy)
	check("https://EXAMPLE.test/old", "/old"+legacy)
	check("https://example.test/new", "/new"+modern)
	supported = "/old" + modern
	check(oldBase, "/old"+legacy, "/old"+modern)
	supported = ""
	check(oldBase, "/old"+modern, "/old"+legacy)
	supported = "/old" + modern
	check(oldBase, "/old"+modern)
}

func TestQueryRequestBudgets(t *testing.T) {
	for _, tc := range []struct {
		name          string
		old, separate bool
		posts, reads  int
	}{
		{"modern", false, false, 1, 1},
		{"legacy", true, false, 2, 1},
		{"modern independent", false, true, 10, 10},
		{"legacy independent", true, true, 20, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts, gets, reads int
			target := testTarget()
			target.Password = func() (string, error) { reads++; return "p", nil }
			send := func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodPost:
					posts++
					assert.Empty(t, r.Header.Get("Authorization"))
					if tc.old && r.URL.Path == "/pb"+modern {
						return response(404, ""), nil
					}
					return response(200, `{"token":"tok"}`), nil
				case http.MethodGet:
					gets++
					assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
					return response(200, fmt.Sprintf(`{"items":[{"id":"%d"}]}`, gets)), nil
				default:
					return nil, errors.New("unexpected method")
				}
			}
			c := testClient(send)
			for i := range 10 {
				if tc.separate {
					c = testClient(send)
				}
				result, err := c.Query(t.Context(), target, BuildCollectionsEndpoint(), nil, false)
				require.NoError(t, err)
				require.Len(t, result.Rows, 1)
				assert.Equal(t, fmt.Sprint(i+1), result.Rows[0]["id"])
			}
			assert.Equal(t, 10, gets)
			assert.Equal(t, tc.posts, posts)
			assert.Equal(t, tc.reads, reads)
		})
	}
}

func TestQueryRetryLimit(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var posts int
			var tokens []string
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					posts++
					return response(200, fmt.Sprintf(`{"token":"t%d"}`, posts)), nil
				}
				tokens = append(tokens, r.Header.Get("Authorization"))
				return response(status, `{"message":"Failed to authenticate."}`), nil
			})
			query := func() error {
				_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
				return err
			}
			err := query()
			require.Error(t, err)
			if status == 401 {
				var authErr *AuthError
				require.ErrorAs(t, err, &authErr)
				assert.Equal(t, 2, posts)
				assert.Equal(t, []string{"Bearer t1", "Bearer t2"}, tokens)
				require.Error(t, query())
				assert.Equal(t, 4, posts)
			} else {
				assert.Equal(t, 1, posts)
				assert.Equal(t, []string{"Bearer t1"}, tokens)
				if status != 400 {
					var apiErr *APIError
					require.ErrorAs(t, err, &apiErr)
					assert.Equal(t, status, apiErr.Status)
				}
			}
		})
	}
}

func TestQueryCancellationAndPasswordFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var requests, reads int
	c := testClient(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Method == http.MethodGet {
			cancel()
			return response(401, ""), nil
		}
		return response(200, `{"token":"a"}`), nil
	})
	target := testTarget()
	want := errors.New("key unavailable")
	target.Password = func() (string, error) {
		reads++
		if reads == 1 {
			return "", want
		}
		return "pw", nil
	}
	_, err := c.Query(ctx, target, BuildCollectionsEndpoint(), nil, false)
	require.ErrorIs(t, err, want)
	assert.Zero(t, requests)
	_, err = c.Query(ctx, target, BuildCollectionsEndpoint(), nil, false)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 2, requests)
	assert.Equal(t, 2, reads)
}

func TestQueryCacheIsolationAndInvalidation(t *testing.T) {
	var posts int
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			posts++
			return response(200, fmt.Sprintf(`{"token":"%s-%d"}`, r.URL.Host, posts)), nil
		}
		return response(200, fmt.Sprintf(`{"id":"%s"}`, r.Header.Get("Authorization"))), nil
	})
	check := func(target Target, token int) {
		t.Helper()
		res, err := c.Query(t.Context(), target, BuildCollectionEndpoint("posts"), nil, true)
		require.NoError(t, err)
		require.Len(t, res.Rows, 1)
		assert.Equal(t, fmt.Sprintf("Bearer %s-%d", strings.Split(target.BaseURL, "/")[2], token), res.Rows[0]["id"])
	}
	a, b, other := testTarget(), testTarget(), testTarget()
	b.DBAlias, b.BaseURL = "prod", "https://b.test"
	other.SuperuserAlias = "other"
	check(a, 1)
	check(b, 2)
	check(other, 3)
	check(a, 1)
	a.Email = "new@example.test"
	check(a, 4)
	a.Revision = "2"
	check(a, 5)
	a.BaseURL = "https://c.test"
	check(a, 6)
	c.Invalidate("DEV", "Root")
	check(a, 7)
	check(other, 3)
	c.Invalidate("Dev", "")
	check(other, 8)
	check(a, 9)
	check(b, 2)
}

func TestTokenRefreshBoundary(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, token string
		ttl         time.Duration
	}{
		{"jwt", makeJWT(t, now.Add(time.Hour).Unix()), time.Hour},
		{"opaque", "token", 15 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := now
			var posts int
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					posts++
					return response(200, fmt.Sprintf(`{"token":"%s"}`, tc.token)), nil
				}
				return response(200, `[]`), nil
			})
			c.now = func() time.Time { return start }
			for i, elapsed := range []time.Duration{0, tc.ttl - 30*time.Second - time.Nanosecond, tc.ttl - 30*time.Second} {
				start = now.Add(elapsed)
				_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
				require.NoError(t, err)
				assert.Equal(t, []int{1, 1, 2}[i], posts)
			}
		})
	}
}

func TestRedirectDoesNotForwardCredentials(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		t.Run(method, func(t *testing.T) {
			var hosts []string
			c := testClient(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				if r.URL.Host != "example.test" {
					return response(200, `[]`), nil
				}
				if r.Method == method {
					res := response(http.StatusTemporaryRedirect, "")
					res.Header = http.Header{"Location": {"https://other.test/auth"}}
					return res, nil
				}
				return response(200, `{"token":"a"}`), nil
			})
			_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
			require.Error(t, err)
			assert.NotContains(t, hosts, "other.test")
		})
	}
}

func TestClientTransportSettings(t *testing.T) {
	c := NewClient()
	assert.Equal(t, 15*time.Second, c.httpClient.Timeout)
	transport, ok := c.httpClient.Transport.(*http.Transport)
	require.True(t, ok)
	require.True(t, transport.DisableKeepAlives)
	_ = c.newSDKClient("https://example.test")
	assert.Same(t, transport, c.httpClient.Transport)
}

func TestDelayed401CannotEvictNewerSession(t *testing.T) {
	var posts atomic.Int32
	arrived, release := make(chan struct{}), make(chan struct{})
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return response(200, fmt.Sprintf(`{"token":"t%d"}`, posts.Add(1))), nil
		}
		if r.Header.Get("Authorization") == "Bearer t1" {
			close(arrived)
			<-release
			return response(401, ""), nil
		}
		return response(200, `{"items":[]}`), nil
	})

	ctx := t.Context()
	target := testTarget()
	query := func() error {
		_, err := c.Query(ctx, target, BuildCollectionsEndpoint(), nil, false)
		return err
	}
	done := make(chan error, 1)
	go func() { done <- query() }()
	<-arrived
	c.Invalidate(target.DBAlias, target.SuperuserAlias)
	err := query()
	close(release)
	require.NoError(t, err)
	require.NoError(t, <-done)
	require.NoError(t, query())
	assert.EqualValues(t, 2, posts.Load())
}

func TestServerDiagnosticsDoNotEchoCredentials(t *testing.T) {
	for _, status := range []int{401, 403, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			c := testClient(func(r *http.Request) (*http.Response, error) {
				return response(status, `{"message":"unknown error, password=pw, token=secret"}`), nil
			})
			_, err := c.authenticate(t.Context(), c.newSDKClient("https://example.test"), "user@example.test", "pw")
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "password")
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}

func TestRetrySucceedsWithRefreshedTokenAndReusesSession(t *testing.T) {
	var posts, reads int
	var headers []string
	send := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			posts++
			return response(200, fmt.Sprintf(`{"token":"Bearer t%d"}`, posts)), nil
		}
		headers = append(headers, r.Header.Get("Authorization"))
		if len(headers) == 1 {
			return response(401, ""), nil
		}
		return response(200, `{"items":[]}`), nil
	})
	c := &Client{httpClient: &http.Client{Transport: send}}
	target := testTarget()
	target.Password = func() (string, error) { reads++; return "p", nil }
	for range 2 {
		_, err := c.Query(t.Context(), target, BuildCollectionsEndpoint(), nil, false)
		require.NoError(t, err)
	}
	assert.Equal(t, 2, posts)
	assert.Equal(t, 2, reads)
	assert.Equal(t, []string{"Bearer t1", "Bearer t2", "Bearer t2"}, headers)
}

func TestAuthNeverFollowsSameOriginRedirects(t *testing.T) {
	for _, code := range []int{301, 302, 303, 307, 308} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var calls []string
			c := testClient(func(r *http.Request) (*http.Response, error) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				if len(calls) > 1 {
					return response(404, ""), nil
				}
				res := response(code, "")
				res.Header = http.Header{"Location": {"/pb" + legacy}}
				return res, nil
			})
			_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
			require.Error(t, err)
			assert.Equal(t, []string{"POST /pb" + modern}, calls)
		})
	}
}

func TestAuthenticatedGetStaysOnItsEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name, location string
		allowed        bool
	}{
		{"sibling mount", "/other/api/collections", false},
		{"similar prefix", "/pb2/api/collections", false},
		{"encoded traversal", "/pb/%2e%2e/other/api/collections", false},
		{"different port", "https://example.test:8443/pb/api/collections", false},
		{"trailing slash", "/pb/api/collections/", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPost {
					return response(200, `{"token":"only-for-pb"}`), nil
				}
				requests = append(requests, r.URL.EscapedPath())
				assert.Equal(t, "Bearer only-for-pb", r.Header.Get("Authorization"))
				if len(requests) == 1 {
					res := response(http.StatusFound, "")
					res.Header = http.Header{"Location": {tc.location}}
					return res, nil
				}
				return response(200, `{"items":[]}`), nil
			})
			_, err := c.Query(t.Context(), testTarget(), BuildCollectionsEndpoint(), nil, false)
			if tc.allowed {
				require.NoError(t, err)
				assert.Equal(t, []string{"/pb/api/collections", "/pb/api/collections/"}, requests)
				return
			}
			assert.Error(t, err)
			assert.Equal(t, []string{"/pb/api/collections"}, requests)
		})
	}
}

func TestUnicodeSessionKeysMatchAliasLookup(t *testing.T) {
	var logins int
	var tokens []string
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			logins++
			return response(200, fmt.Sprintf(`{"token":"t%d"}`, logins)), nil
		}
		tokens = append(tokens, r.Header.Get("Authorization"))
		return response(200, `{"items":[]}`), nil
	})
	fetch := func(db, account string) {
		target := testTarget()
		target.DBAlias, target.SuperuserAlias = db, account
		_, err := c.Query(t.Context(), target, BuildCollectionsEndpoint(), nil, false)
		require.NoError(t, err)
	}
	fetch("i", "Σ")
	fetch("I", "ς")
	fetch("İ", "Σ")
	fetch("İ", "i")
	fetch("İ", "İ")
	c.Invalidate("İ", "I")
	fetch("İ", "i")
	fetch("İ", "İ")
	assert.Equal(t, []string{"Bearer t1", "Bearer t1", "Bearer t2", "Bearer t3", "Bearer t4", "Bearer t5", "Bearer t4"}, tokens)
}
