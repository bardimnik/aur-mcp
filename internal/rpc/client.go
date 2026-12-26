// Package rpc is a client for the AUR RPC v5 API.
package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the base URL of the AUR RPC v5 API.
const DefaultBaseURL = "https://aur.archlinux.org/rpc/v5"

// maxResponseBytes limits the size of a response body read by do.
const maxResponseBytes = 8 << 20

// envelope is the JSON envelope shared by all RPC v5 responses.
type envelope struct {
	Version     int       `json:"version"`
	Type        string    `json:"type"`
	ResultCount int       `json:"resultcount"`
	Results     []Package `json:"results"`
	Error       string    `json:"error"`
}

// Client queries the AUR RPC v5 API.
type Client struct {
	BaseURL   string
	HTTP      *http.Client
	UserAgent string
}

// New returns a Client for the default AUR RPC v5 base URL with a
// 15 second timeout and User-Agent "aur-mcp/<version>".
func New(version string) *Client {
	if version == "" {
		version = "dev"
	}
	return &Client{
		BaseURL:   DefaultBaseURL,
		HTTP:      &http.Client{Timeout: 15 * time.Second},
		UserAgent: "aur-mcp/" + version,
	}
}

// httpClient returns the configured HTTP client or a default one with
// the same 15 second timeout as New.
func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Search returns packages matching keyword in the field named by by.
func (c *Client) Search(ctx context.Context, keyword, by string) ([]Package, error) {
	u := strings.TrimRight(c.BaseURL, "/") + "/search/" + url.PathEscape(keyword) + "?by=" + url.QueryEscape(by)
	return c.do(ctx, u)
}

// Info returns packages with the given names.
func (c *Client) Info(ctx context.Context, names []string) ([]Package, error) {
	q := url.Values{"arg[]": names}.Encode()
	return c.do(ctx, strings.TrimRight(c.BaseURL, "/")+"/info?"+q)
}

// do performs a GET request against u and decodes the RPC envelope,
// returning its results (never nil).
func (c *Client) do(ctx context.Context, u string) ([]Package, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	userAgent := c.UserAgent
	if userAgent == "" {
		userAgent = "aur-mcp/dev"
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("aur rpc: unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("aur rpc: response too large")
	}

	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	if env.Type == "error" || env.Error != "" {
		if env.Error == "" {
			return nil, fmt.Errorf("aur rpc: server returned error")
		}
		return nil, fmt.Errorf("aur rpc: %s", env.Error)
	}
	if env.Results == nil {
		return []Package{}, nil
	}
	return env.Results, nil
}
