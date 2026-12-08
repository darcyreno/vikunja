// Package main is an MCP server that lets agents use a Vikunja instance.
// It never deletes anything: tasks are completed and projects are archived.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type client struct {
	base  string // https://tasks.example.com/api/v1
	token string
	http  *http.Client
}

func newClient(baseURL, token string) *client {
	return &client{base: strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/api/v1", token: strings.TrimSpace(token), http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// do sends one request and decodes the JSON reply into out (if not nil).
func (c *client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("vikunja %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusSeeOther || resp.StatusCode == http.StatusFound {
		return fmt.Errorf("vikunja %s %s: redirected to sign-in; the API route isn't open to bearer keys", method, path)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Message == "" {
			e.Message = strings.TrimSpace(string(data))
			if len(e.Message) > 300 {
				e.Message = e.Message[:300]
			}
		}
		return fmt.Errorf("vikunja %s %s: %d %s", method, path, resp.StatusCode, e.Message)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// Vikunja's update endpoints replace the whole object, so updates read the
// current object as a generic map, change only the given fields and send it back.
func (c *client) patch(ctx context.Context, path string, change map[string]any) (map[string]any, error) {
	var current map[string]any
	if err := c.do(ctx, http.MethodGet, path, nil, nil, &current); err != nil {
		return nil, err
	}
	for k, v := range change {
		current[k] = v
	}
	var updated map[string]any
	if err := c.do(ctx, http.MethodPost, path, nil, current, &updated); err != nil {
		return nil, err
	}
	return updated, nil
}
