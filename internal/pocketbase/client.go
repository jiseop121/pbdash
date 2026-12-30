package pocketbase

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	pbclient "github.com/mrchypark/pocketbase-client"
)

type Client struct {
	httpClient *http.Client
	now        func() time.Time

	mu       sync.Mutex
	sessions map[aliases]*session
	routes   map[string]string
}

func NewClient() *Client {
	// Clone DefaultTransport to preserve TLS, proxy env vars, and other
	// production settings, then disable keep-alives so each request uses a
	// fresh TCP connection. This is required for TCP proxy environments
	// (e.g. kftray Kubernetes port-forwarding) where the proxy closes the
	// connection immediately after each response, causing EOF on reuse.
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableKeepAlives = true
	return &Client{httpClient: &http.Client{
		Timeout:   15 * time.Second,
		Transport: t,
	}}
}

type APIError struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		if strings.TrimSpace(e.Code) != "" {
			return fmt.Sprintf("pocketbase api error (status=%d code=%s): %s", e.Status, e.Code, e.Message)
		}
		return fmt.Sprintf("pocketbase api error (status=%d): %s", e.Status, e.Message)
	}
	return fmt.Sprintf("pocketbase api error (status=%d)", e.Status)
}

func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.Cause != nil {
		return e.Cause
	}
	return nil
}

type AuthError struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

func (e *AuthError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) == "" {
		return "authentication failed"
	}
	return e.Message
}

func (e *AuthError) Unwrap() error {
	if e == nil {
		return nil
	}
	if e.Cause != nil {
		return e.Cause
	}
	return nil
}

func IsNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

func (c *Client) newSDKClient(baseURL string) *pbclient.Client {
	// The SDK installs its auth transport by mutating the HTTP client. Only
	// share the underlying transport so a token belongs to exactly one session.
	httpClient := *c.httpClient
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		// An auth redirect can replay the password or turn an unrelated
		// endpoint's 404 into a second login attempt.
		if via[0].Method == http.MethodPost {
			return errors.New("PocketBase authentication redirect refused")
		}
		origin := via[0].URL
		if !strings.EqualFold(origin.Scheme, req.URL.Scheme) || !strings.EqualFold(origin.Host, req.URL.Host) {
			return errors.New("cross-origin PocketBase redirect refused")
		}
		// A proxy can serve separate PocketBase instances on one host.
		// Permit a trailing slash, but never forward a token to another path.
		if strings.TrimSuffix(origin.EscapedPath(), "/") != strings.TrimSuffix(req.URL.EscapedPath(), "/") {
			return errors.New("PocketBase endpoint redirect refused")
		}
		if len(via) >= 10 {
			return errors.New("too many PocketBase redirects")
		}
		return nil
	}
	return pbclient.NewClient(baseURL, pbclient.WithHTTPClient(&httpClient))
}

func mapSDKError(err error) error {
	if err == nil {
		return nil
	}
	var pbErr *pbclient.Error
	if !errors.As(err, &pbErr) {
		return err
	}
	// The SDK uses the raw body as a fallback message. Only its known
	// message aliases are safe to include in user-facing diagnostics.
	var message string
	if pbErr.Code != "" {
		message = strings.TrimSpace(pbErr.Message)
	}
	if pbErr.IsAuth() || (pbErr.Status == http.StatusBadRequest && pbclient.IsAuthenticationFailed(err)) {
		return &AuthError{
			Status:  pbErr.Status,
			Code:    pbErr.Code,
			Message: message,
			Cause:   err,
		}
	}
	return &APIError{
		Status:  pbErr.Status,
		Code:    pbErr.Code,
		Message: message,
		Cause:   err,
	}
}

func formatTokenForAuthorization(token string) string {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(tok), "bearer ") {
		return tok
	}
	return "Bearer " + tok
}

func joinURL(baseURL, endpoint string) (string, error) {
	u, err := endpointURL(baseURL, endpoint)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func endpointURL(baseURL, endpoint string) (*url.URL, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	// Both pieces may already have escaped slashes. Assigning escaped text
	// to Path directly would send %252F instead of %2F.
	base.RawPath = strings.TrimRight(base.EscapedPath(), "/") + "/" + strings.TrimLeft(endpoint, "/")
	base.Path, err = url.PathUnescape(base.RawPath)
	if err != nil {
		return nil, err
	}
	return base, nil
}
