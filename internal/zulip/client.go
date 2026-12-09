// Package zulip is a small client for the parts of the Zulip REST API the
// provider uses: bots, users, channels and subscriptions. It uses only the
// standard library.
package zulip

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Client talks to one Zulip server as one user (a human admin or a bot).
type Client struct {
	baseURL *url.URL
	email   string
	apiKey  string
	http    *http.Client
	// UserAgent is sent on every request.
	UserAgent string
}

// Config is what NewClient needs.
type Config struct {
	// URL is the server's base URL, such as https://chat.example.com.
	URL    string
	Email  string
	APIKey string
	// CACertFile, if set, is a PEM file of certificates to trust in addition
	// to the system roots: for servers with a private or self-signed CA.
	CACertFile string
}

// NewClient checks cfg and returns a Client.
func NewClient(cfg Config) (*Client, error) {
	if cfg.URL == "" || cfg.Email == "" || cfg.APIKey == "" {
		return nil, errors.New("url, email and api_key are all required")
	}
	u, err := url.Parse(strings.TrimSuffix(cfg.URL, "/"))
	if err != nil {
		return nil, fmt.Errorf("parsing url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("url %q must start with https://", cfg.URL)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.CACertFile != "" {
		pem, err := os.ReadFile(cfg.CACertFile)
		if err != nil {
			return nil, fmt.Errorf("reading ca_cert_file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("ca_cert_file %s holds no PEM certificates", cfg.CACertFile)
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}

	return &Client{
		baseURL:   u,
		email:     cfg.Email,
		apiKey:    cfg.APIKey,
		http:      &http.Client{Transport: transport, Timeout: 60 * time.Second},
		UserAgent: "terraform-provider-zulip",
	}, nil
}

// WithCredentials returns a copy of c that authenticates as another user,
// such as a bot, against the same server.
func (c *Client) WithCredentials(email, apiKey string) *Client {
	cp := *c
	cp.email = email
	cp.apiKey = apiKey
	return &cp
}

// APIError is an error response from the server.
type APIError struct {
	StatusCode int
	// Code is Zulip's machine-readable error code, such as BAD_REQUEST.
	Code string
	Msg  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("zulip: %s (HTTP %d, %s)", e.Msg, e.StatusCode, e.Code)
}

// IsNotFound reports whether err is a 404 from the server, or Zulip's
// "no such ..." errors that it returns as 400s.
func IsNotFound(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.StatusCode == http.StatusNotFound {
		return true
	}
	msg := strings.ToLower(apiErr.Msg)
	return strings.HasPrefix(msg, "no such") || strings.HasPrefix(msg, "invalid channel") ||
		strings.HasPrefix(msg, "invalid stream")
}

type envelope struct {
	Result string `json:"result"`
	Msg    string `json:"msg"`
	Code   string `json:"code"`
}

// do sends one request. params go in the query for GET and in a form body
// otherwise. out, if not nil, receives the decoded JSON response.
func (c *Client) do(ctx context.Context, method, path string, params url.Values, out any) error {
	u := c.baseURL.JoinPath("/api/v1", path)
	var body io.Reader
	if method == http.MethodGet {
		u.RawQuery = params.Encode()
	} else if params != nil {
		body = strings.NewReader(params.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, c.apiKey)
	req.Header.Set("User-Agent", c.UserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("zulip: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("zulip: reading response to %s %s: %w", method, path, err)
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return &APIError{StatusCode: resp.StatusCode, Code: "NOT_JSON",
			Msg: fmt.Sprintf("%s %s returned non-JSON: %.200s", method, path, raw)}
	}
	if resp.StatusCode >= 300 || env.Result != "success" {
		return &APIError{StatusCode: resp.StatusCode, Code: env.Code, Msg: env.Msg}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("zulip: decoding response to %s %s: %w", method, path, err)
		}
	}
	return nil
}

// jsonParam encodes v the way Zulip expects list and object parameters.
func jsonParam(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		// Only called with slices of strings, ints and string maps.
		panic(err)
	}
	return string(b)
}
