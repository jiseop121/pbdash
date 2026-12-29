package pocketbase

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	pbclient "github.com/mrchypark/pocketbase-client"

	"github.com/jiseop121/pbdash/internal/alias"
)

// Target is a snapshot of one resolved account. Revision must change with
// its credentials. The client never caches the password or the callback.
type Target struct {
	DBAlias, SuperuserAlias, BaseURL, Email, Revision string
	Password                                          func() (string, error)
}

type aliases struct{ db, user string }

func (t Target) aliases() aliases {
	return aliases{alias.Key(t.DBAlias), alias.Key(t.SuperuserAlias)}
}

type session struct {
	baseURL, email, revision string
	ready                    chan struct{}
	sdk                      *pbclient.Client
	expires                  time.Time
}

// Invalidate forgets one account, or all accounts on a DB when user is blank.
func (c *Client) Invalidate(dbAlias, superuserAlias string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.sessions {
		if strings.EqualFold(key.db, dbAlias) && (superuserAlias == "" || strings.EqualFold(key.user, superuserAlias)) {
			delete(c.sessions, key)
		}
	}
}

// A delayed 401 from a previous session must not evict a newer token.
func (c *Client) discard(key aliases, stale *session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sessions[key] == stale {
		delete(c.sessions, key)
	}
}

func (c *Client) currentTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *Client) sessionFor(ctx context.Context, target Target) (*session, error) {
	key := target.aliases()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.mu.Lock()
		s := c.sessions[key]
		if s == nil || s.baseURL != target.BaseURL || s.email != target.Email || s.revision != target.Revision {
			if c.sessions == nil {
				c.sessions = make(map[aliases]*session)
			}
			s = &session{
				baseURL:  target.BaseURL,
				email:    target.Email,
				revision: target.Revision,
				ready:    make(chan struct{}),
			}
			c.sessions[key] = s
			c.mu.Unlock()

			err := c.login(ctx, target, s)
			if err != nil {
				c.discard(key, s)
			}
			close(s.ready)
			return s, err
		}
		c.mu.Unlock()

		// Wait only on this account. No cache lock spans decryption or HTTP.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ready:
			if s.sdk != nil && s.expires.After(c.currentTime().Add(30*time.Second)) {
				return s, nil
			}
			c.discard(key, s)
		}
	}
}

func (c *Client) login(ctx context.Context, target Target, s *session) error {
	if target.Password == nil {
		return &AuthError{Message: "missing password provider"}
	}
	password, err := target.Password()
	if err != nil {
		return err
	}
	sdk := c.newSDKClient(target.BaseURL)
	token, err := c.authenticate(ctx, sdk, target.Email, password)
	if err != nil {
		return err
	}
	sdk.WithToken(formatTokenForAuthorization(token))
	s.sdk = sdk
	exp, ok := parseTokenExpiry(token)
	if !ok {
		exp = c.currentTime().Add(15 * time.Minute)
	}
	s.expires = exp
	return nil
}

func (c *Client) Authenticate(ctx context.Context, baseURL, email, password string) (string, error) {
	return c.authenticate(ctx, c.newSDKClient(baseURL), email, password)
}

const (
	superuserAuth = "/api/collections/_superusers/auth-with-password"
	adminAuth     = "/api/admins/auth-with-password"
)

func (c *Client) authenticate(ctx context.Context, sdk *pbclient.Client, email, password string) (string, error) {
	base, err := url.Parse(sdk.BaseURL)
	if err != nil {
		return "", err
	}
	origin := base.Scheme + "://" + strings.ToLower(base.Host) + strings.TrimRight(base.EscapedPath(), "/")
	routes := [2]string{superuserAuth, adminAuth}
	c.mu.Lock()
	if c.routes[origin] == adminAuth {
		routes[0], routes[1] = routes[1], routes[0]
	}
	c.mu.Unlock()

	payload := map[string]string{"identity": email, "password": password}
	for i, endpoint := range routes {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		u, err := joinURL(sdk.BaseURL, endpoint)
		if err != nil {
			return "", err
		}
		var result struct {
			Token string `json:"token"`
		}
		if err = sdk.Send(ctx, http.MethodPost, u, payload, &result); err != nil {
			if errors.Is(err, pbclient.StatusNotFound) {
				c.mu.Lock()
				if c.routes[origin] == endpoint {
					delete(c.routes, origin)
				}
				c.mu.Unlock()
				if i == 0 {
					continue
				}
			}
			return "", mapSDKError(err)
		}
		token := strings.TrimSpace(result.Token)
		if token == "" {
			return "", &AuthError{Message: "authentication token is empty"}
		}
		c.mu.Lock()
		if c.routes == nil {
			c.routes = make(map[string]string)
		}
		c.routes[origin] = endpoint
		c.mu.Unlock()
		return token, nil
	}
	return "", &AuthError{}
}
