package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultRequestTimeout = 60 * time.Second
	uploadRequestTimeout  = 30 * time.Minute
)

// APIError is a Problem Details response from the LatticeVE controller.
type APIError struct {
	Status int
	Type   string
	Title  string
	Detail string
}

func (e *APIError) Error() string {
	message := e.Title
	if message == "" {
		message = http.StatusText(e.Status)
	}
	if e.Detail != "" {
		message += ": " + e.Detail
	}
	return fmt.Sprintf("LatticeVE API returned %d (%s)", e.Status, message)
}

func isNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

func isConflict(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict
}

// Client is a small JSON client for the LatticeVE controller API.
type Client struct {
	endpoint   string
	apiKey     string
	httpClient *http.Client
	userAgent  string
}

// ClientConfig configures a controller API client.
type ClientConfig struct {
	Endpoint          string
	APIKey            string
	Insecure          bool
	AllowInsecureHTTP bool
	CACertPEM         string
	ProviderVersion   string
}

type uploadBody struct {
	Reader io.Reader
	Size   int64
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isNonLoopbackHTTP(endpoint string) bool {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "http") && !isLoopbackHost(parsed.Hostname())
}

func NewClient(cfg ClientConfig) (*Client, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid LatticeVE endpoint: expected an absolute http(s) URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return nil, fmt.Errorf("invalid LatticeVE endpoint: userinfo, query, and fragment are not supported")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("invalid LatticeVE endpoint: only http and https are supported")
	}
	if scheme == "http" && !isLoopbackHost(parsed.Hostname()) && !cfg.AllowInsecureHTTP {
		return nil, fmt.Errorf("LatticeVE endpoint must use https for non-loopback hosts; set allow_insecure_http or LATTICEVE_ALLOW_INSECURE_HTTP to allow plaintext HTTP")
	}
	if cfg.Insecure && cfg.CACertPEM != "" {
		return nil, fmt.Errorf("insecure cannot be combined with ca_cert")
	}

	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.Insecure, //nolint:gosec // explicitly opted in by the provider configuration
	}
	if cfg.CACertPEM != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(cfg.CACertPEM)) {
			return nil, fmt.Errorf("ca_cert does not contain valid PEM certificates")
		}
		tlsConfig.RootCAs = pool
	}

	transport := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: tlsConfig,
	}
	if cfg.ProviderVersion == "" {
		cfg.ProviderVersion = "dev"
	}
	return &Client{
		endpoint: endpoint,
		apiKey:   strings.TrimSpace(cfg.APIKey),
		httpClient: &http.Client{
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		userAgent: "terraform-provider-latticeve/" + cfg.ProviderVersion,
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, headers map[string]string) (map[string]any, http.Header, error) {
	return c.doWithTimeout(ctx, method, path, query, body, headers, defaultRequestTimeout)
}

func (c *Client) doWithTimeout(ctx context.Context, method, path string, query url.Values, body any, headers map[string]string, timeout time.Duration) (map[string]any, http.Header, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	target := c.endpoint + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var reader io.Reader
	contentType := ""
	contentLength := int64(-1)
	if body != nil {
		switch value := body.(type) {
		case uploadBody:
			reader = value.Reader
			contentType = "application/octet-stream"
			contentLength = value.Size
		case []byte:
			reader = bytes.NewReader(value)
			contentType = "application/octet-stream"
		default:
			encoded, err := json.Marshal(body)
			if err != nil {
				return nil, nil, fmt.Errorf("encode %s %s request: %w", method, path, err)
			}
			reader = bytes.NewReader(encoded)
			contentType = "application/json"
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, nil, err
	}
	if contentLength >= 0 {
		req.ContentLength = contentLength
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range headers {
		if name == "Content-Type" && value == "" {
			continue
		}
		req.Header.Set(name, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, resp.Header, fmt.Errorf("read %s %s response: %w", method, path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode}
		var problem struct {
			Type   string `json:"type"`
			Title  string `json:"title"`
			Detail string `json:"detail"`
		}
		if json.Unmarshal(raw, &problem) == nil {
			apiErr.Type = problem.Type
			apiErr.Title = problem.Title
			apiErr.Detail = problem.Detail
		}
		if apiErr.Title == "" {
			apiErr.Title = strings.TrimSpace(string(raw))
		}
		return nil, resp.Header, apiErr
	}

	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, resp.Header, nil
	}

	var data map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return nil, resp.Header, fmt.Errorf("decode %s %s response: %w", method, path, err)
	}
	return data, resp.Header, nil
}

func (c *Client) Get(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	data, _, err := c.do(ctx, http.MethodGet, path, query, nil, nil)
	return data, err
}

func (c *Client) Post(ctx context.Context, path string, body any, headers map[string]string) (map[string]any, error) {
	data, _, err := c.do(ctx, http.MethodPost, path, nil, body, headers)
	return data, err
}

func (c *Client) Put(ctx context.Context, path string, body any) (map[string]any, error) {
	data, _, err := c.do(ctx, http.MethodPut, path, nil, body, nil)
	return data, err
}

func (c *Client) Send(ctx context.Context, method, path string, body any) (map[string]any, error) {
	data, _, err := c.do(ctx, method, path, nil, body, nil)
	return data, err
}

func (c *Client) Patch(ctx context.Context, path string, body any) (map[string]any, error) {
	data, _, err := c.do(ctx, http.MethodPatch, path, nil, body, nil)
	return data, err
}

func (c *Client) Delete(ctx context.Context, path string) error {
	_, _, err := c.do(ctx, http.MethodDelete, path, nil, nil, nil)
	return err
}

func (c *Client) Upload(ctx context.Context, path string, src io.Reader, size int64) (map[string]any, error) {
	if src == nil || size < 0 {
		return nil, fmt.Errorf("invalid upload source")
	}
	data, _, err := c.doWithTimeout(ctx, http.MethodPost, path, nil, uploadBody{Reader: src, Size: size}, map[string]string{"Content-Type": "application/octet-stream"}, uploadRequestTimeout)
	return data, err
}

// newIdempotencyKey returns a random UUIDv4 suitable for the Idempotency-Key header.
func newIdempotencyKey() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}
