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
	"strconv"
	"strings"
	"time"
)

const (
	defaultRequestTimeout  = 60 * time.Second
	uploadRequestTimeout   = 30 * time.Minute
	maxErrorBodyBytes      = 64 << 10
	maxSuccessBodyBytes    = 64 << 20
	maxAPIErrorTitleRunes  = 256
	maxAPIErrorDetailRunes = 1024
	defaultMaxRetries      = 3
	defaultRetryBaseDelay  = 200 * time.Millisecond
	maxRetryDelay          = 30 * time.Second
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
	endpoint       string
	apiKey         string
	httpClient     *http.Client
	userAgent      string
	maxRetries     int
	retryBaseDelay time.Duration
	sleepFn        func(context.Context, time.Duration) error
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

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyFromEnvironment
	transport.TLSClientConfig = tlsConfig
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
		userAgent:      "terraform-provider-latticeve/" + cfg.ProviderVersion,
		maxRetries:     defaultMaxRetries,
		retryBaseDelay: defaultRetryBaseDelay,
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, headers map[string]string) (map[string]any, http.Header, error) {
	return c.doWithTimeout(ctx, method, path, query, body, headers, defaultRequestTimeout)
}

type requestBody struct {
	data          []byte
	upload        *uploadBody
	seeker        io.ReadSeeker
	offset        int64
	contentType   string
	contentLength int64
	replayable    bool
}

func prepareRequestBody(body any) (*requestBody, error) {
	if body == nil {
		return &requestBody{contentLength: -1, replayable: true}, nil
	}
	switch value := body.(type) {
	case uploadBody:
		if value.Reader == nil {
			return nil, fmt.Errorf("upload body is nil")
		}
		out := &requestBody{
			upload:        &value,
			contentType:   "application/octet-stream",
			contentLength: value.Size,
		}
		if seeker, ok := value.Reader.(io.ReadSeeker); ok {
			if offset, err := seeker.Seek(0, io.SeekCurrent); err == nil {
				out.seeker = seeker
				out.offset = offset
				out.replayable = true
			}
		}
		return out, nil
	case []byte:
		return &requestBody{
			data:          value,
			contentType:   "application/octet-stream",
			contentLength: int64(len(value)),
			replayable:    true,
		}, nil
	default:
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		return &requestBody{
			data:          encoded,
			contentType:   "application/json",
			contentLength: int64(len(encoded)),
			replayable:    true,
		}, nil
	}
}

func (b *requestBody) reader() (io.Reader, error) {
	if b == nil {
		return nil, nil
	}
	if b.upload != nil {
		if b.seeker != nil {
			if _, err := b.seeker.Seek(b.offset, io.SeekStart); err != nil {
				return nil, err
			}
		}
		return b.upload.Reader, nil
	}
	if b.data != nil {
		return bytes.NewReader(b.data), nil
	}
	return nil, nil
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

	payload, err := prepareRequestBody(body)
	if err != nil {
		return nil, nil, fmt.Errorf("encode %s %s request: %w", method, path, err)
	}
	retryable := payload.replayable && (isIdempotentMethod(method) || hasIdempotencyKey(headers))
	attempts := 1
	if retryable && c.maxRetries > 0 {
		attempts += c.maxRetries
	}

	for attempt := 0; attempt < attempts; attempt++ {
		reader, err := payload.reader()
		if err != nil {
			return nil, nil, fmt.Errorf("prepare %s %s request: %w", method, path, err)
		}
		req, err := http.NewRequestWithContext(ctx, method, target, reader)
		if err != nil {
			return nil, nil, err
		}
		if payload.contentLength >= 0 {
			req.ContentLength = payload.contentLength
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.userAgent)
		if c.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.apiKey)
		}
		if payload.contentType != "" {
			req.Header.Set("Content-Type", payload.contentType)
		}
		for name, value := range headers {
			if name == "Content-Type" && value == "" {
				continue
			}
			req.Header.Set(name, value)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if attempt+1 < attempts && ctx.Err() == nil && isRetryableTransportError(err) {
				if sleepErr := c.sleep(ctx, c.retryDelay(attempt, nil)); sleepErr != nil {
					return nil, nil, fmt.Errorf("%s %s: %w", method, path, sleepErr)
				}
				continue
			}
			return nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
		}

		if attempt+1 < attempts && ctx.Err() == nil && isRetryableStatus(resp.StatusCode) {
			delay := c.retryDelay(attempt, resp.Header)
			drainAndClose(resp.Body)
			if err := c.sleep(ctx, delay); err != nil {
				return nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			continue
		}
		return c.readResponse(method, path, resp)
	}
	return nil, nil, fmt.Errorf("%s %s: retry attempts exhausted", method, path)
}

func (c *Client) readResponse(method, path string, resp *http.Response) (map[string]any, http.Header, error) {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _, err := readLimitedBody(resp.Body, maxErrorBodyBytes)
		if err != nil {
			return nil, resp.Header, fmt.Errorf("read %s %s response: %w", method, path, err)
		}
		return nil, resp.Header, parseAPIError(resp.StatusCode, raw)
	}

	raw, truncated, err := readLimitedBody(resp.Body, maxSuccessBodyBytes)
	if err != nil {
		return nil, resp.Header, fmt.Errorf("read %s %s response: %w", method, path, err)
	}
	if truncated {
		return nil, resp.Header, fmt.Errorf("%s %s response exceeds maximum size of %d bytes", method, path, maxSuccessBodyBytes)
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

func readLimitedBody(r io.Reader, limit int64) ([]byte, bool, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(raw)) > limit {
		return raw[:limit], true, nil
	}
	return raw, false, nil
}

func parseAPIError(status int, raw []byte) *APIError {
	apiErr := &APIError{Status: status, Title: http.StatusText(status)}
	var problem struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(raw, &problem) == nil {
		apiErr.Type = sanitizeErrorText(problem.Type, maxAPIErrorTitleRunes)
		if title := sanitizeErrorText(problem.Title, maxAPIErrorTitleRunes); title != "" {
			apiErr.Title = title
		}
		apiErr.Detail = sanitizeErrorText(problem.Detail, maxAPIErrorDetailRunes)
	}
	return apiErr
}

func sanitizeErrorText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if value == "" || maxRunes <= 0 {
		return ""
	}
	var out strings.Builder
	written := 0
	lastSpace := false
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		if r == ' ' {
			if lastSpace || written == 0 {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		if written >= maxRunes {
			break
		}
		out.WriteRune(r)
		written++
	}
	return strings.TrimSpace(out.String())
}

func isIdempotentMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func hasIdempotencyKey(headers map[string]string) bool {
	for name, value := range headers {
		if strings.EqualFold(name, "Idempotency-Key") && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isRetryableTransportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var certVerificationErr *tls.CertificateVerificationError
	if errors.As(err, &certVerificationErr) {
		return false
	}
	var unknownAuthorityErr x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthorityErr) {
		return false
	}
	var hostnameErr x509.HostnameError
	if errors.As(err, &hostnameErr) {
		return false
	}
	var certificateInvalidErr x509.CertificateInvalidError
	if errors.As(err, &certificateInvalidErr) {
		return false
	}
	return true
}

func parseRetryAfter(raw string) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		if seconds < 0 {
			return 0, false
		}
		delay := time.Duration(seconds) * time.Second
		if delay > maxRetryDelay {
			delay = maxRetryDelay
		}
		return delay, true
	}
	if when, err := http.ParseTime(raw); err == nil {
		delay := time.Until(when)
		if delay < 0 {
			delay = 0
		}
		if delay > maxRetryDelay {
			delay = maxRetryDelay
		}
		return delay, true
	}
	return 0, false
}

func (c *Client) retryDelay(attempt int, header http.Header) time.Duration {
	if header != nil {
		if delay, ok := parseRetryAfter(header.Get("Retry-After")); ok {
			return delay
		}
	}
	delay := c.retryBaseDelay
	if delay <= 0 {
		delay = defaultRetryBaseDelay
	}
	for i := 0; i < attempt; i++ {
		if delay >= maxRetryDelay/2 {
			delay = maxRetryDelay
			break
		}
		delay *= 2
	}
	if delay > maxRetryDelay {
		delay = maxRetryDelay
	}
	return delay
}

func (c *Client) sleep(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	if c.sleepFn != nil {
		return c.sleepFn(ctx, delay)
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxErrorBodyBytes))
	_ = body.Close()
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
