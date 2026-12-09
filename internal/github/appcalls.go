package github

// The calls #1657 needs (docs/superpowers/specs/2026-12-09-github-app-reuse-design.md):
// where GitHub sends the app's webhooks, the app as GitHub describes it, a
// check of a client secret, and every installation of the app.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// HookConfig is the app's webhook as GitHub keeps it. GitHub answers with
// the secret masked; Secret is sent only to set a new one.
type HookConfig struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
	Secret      string `json:"secret,omitempty"`
}

// HookConfig reads where GitHub sends the app's webhooks.
func (c *Client) HookConfig(ctx context.Context, appJWT string) (HookConfig, error) {
	var out HookConfig
	err := c.do(ctx, http.MethodGet, "/app/hook/config", bearer(appJWT), nil, &out)
	return out, err
}

// SetHookConfig changes where GitHub sends the app's webhooks (and its
// secret, when Secret is set).
func (c *Client) SetHookConfig(ctx context.Context, appJWT string, h HookConfig) error {
	return c.do(ctx, http.MethodPatch, "/app/hook/config", bearer(appJWT), h, nil)
}

// AppInfo is the app as GitHub describes it to the app itself.
type AppInfo struct {
	ID       int64  `json:"id"`
	Slug     string `json:"slug"`
	ClientID string `json:"client_id"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Permissions map[string]string `json:"permissions"`
	Events      []string          `json:"events"`
}

// AppInfo reads the app the JWT stands for.
func (c *Client) AppInfo(ctx context.Context, appJWT string) (AppInfo, error) {
	var out AppInfo
	err := c.do(ctx, http.MethodGet, "/app", bearer(appJWT), nil, &out)
	return out, err
}

// ClientSecretOK reports whether secret is the app's client secret: GitHub's
// token check answers 404 for a good secret and a made-up token, and 401
// for a bad secret.
func (c *Client) ClientSecretOK(ctx context.Context, clientID, secret string) (bool, error) {
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(clientID+":"+secret))
	err := c.do(ctx, http.MethodPost, "/applications/"+url.PathEscape(clientID)+"/token", auth,
		map[string]string{"access_token": "0000000000000000000000000000000000000000"}, nil)
	var e *Error
	switch {
	case errors.As(err, &e) && e.Status == http.StatusNotFound:
		return true, nil
	case errors.As(err, &e) && e.Status == http.StatusUnauthorized:
		return false, nil
	case err != nil:
		return false, err
	}
	return false, errors.New("GitHub accepted a made-up token, so the client secret could not be checked")
}

// AppInstallations lists every installation of the app, every page.
func (c *Client) AppInstallations(ctx context.Context, appJWT string) ([]Installation, error) {
	var all []Installation
	for page := 1; ; page++ {
		var got []Installation
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/app/installations?per_page=100&page=%d", page), bearer(appJWT), nil, &got); err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) < 100 {
			return all, nil
		}
	}
}

// StatusOf is GitHub's HTTP status in err, or 0.
func StatusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}
