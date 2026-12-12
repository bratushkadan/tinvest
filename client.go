package tinvest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://invest-public-api.tbank.ru/rest"
	contractPath   = "/tinkoff.public.invest.api.contract.v1."
)

// Client calls the T-Invest REST API.
type Client struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient copies the client's configuration. Redirects are disabled.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) { c.httpClient = client }
}

// WithBaseURL sets the REST base URL, including any path prefix.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = baseURL }
}

// NewClient creates a T-Invest REST client authenticated with token.
func NewClient(token string, opts ...Option) (*Client, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("tinvest: token is required")
	}
	c := &Client{
		token:      token,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient == nil {
		return nil, errors.New("tinvest: HTTP client is required")
	}
	baseURL, err := url.Parse(c.baseURL)
	if err != nil || (baseURL.Scheme != "https" && baseURL.Scheme != "http") ||
		baseURL.Hostname() == "" || baseURL.User != nil || baseURL.ForceQuery ||
		baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, errors.New("tinvest: invalid REST base URL")
	}
	c.baseURL = strings.TrimRight(baseURL.String(), "/")
	httpClient := *c.httpClient
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	c.httpClient = &httpClient
	return c, nil
}

// APIError reports a failed HTTP response from T-Invest.
type APIError struct {
	Method     string
	StatusCode int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tinvest: %s: HTTP %d", e.Method, e.StatusCode)
}

func (c *Client) post(ctx context.Context, method string, req, out any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return requestError(method, "encode request", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+contractPath+method, bytes.NewReader(body))
	if err != nil {
		return requestError(method, "create request", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return requestError(method, "send request", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &APIError{Method: method, StatusCode: response.StatusCode}
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return requestError(method, "read response", err)
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("tinvest: %s: null JSON response", method)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("tinvest: %s: invalid JSON response", method)
	}
	return nil
}

func requestError(method, stage string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("tinvest: %s: could not %s: %w", method, stage, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("tinvest: %s: could not %s: %w", method, stage, context.DeadlineExceeded)
	default:
		return fmt.Errorf("tinvest: %s: could not %s", method, stage)
	}
}

func validatePeriod(from, to time.Time) error {
	if from.IsZero() || to.IsZero() || !from.Before(to) {
		return errors.New("tinvest: period requires nonzero from and to with from before to")
	}
	return nil
}
