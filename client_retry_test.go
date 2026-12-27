package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func newTestClient(t *testing.T, serverURL string) *Client {
	t.Helper()
	client, err := NewClient(ClientConfig{Endpoint: serverURL, APIKey: "lve_ak_test", ProviderVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	client.retryBaseDelay = time.Millisecond
	client.sleepFn = func(context.Context, time.Duration) error { return nil }
	return client
}

func TestClientRetriesTransientGet(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			writeProblem(w, http.StatusServiceUnavailable, "try later")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	var delays []time.Duration
	client.sleepFn = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	}
	data, err := client.Get(context.Background(), "/api/v1/projects", nil)
	if err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	if data["ok"] != true {
		t.Fatalf("unexpected response: %v", data)
	}
	if attempts.Load() != 3 {
		t.Fatalf("attempts = %d, want 3", attempts.Load())
	}
	if len(delays) != 2 || delays[0] != time.Millisecond || delays[1] != 2*time.Millisecond {
		t.Fatalf("delays = %v, want [1ms 2ms]", delays)
	}
}

func TestClientRetriesRespectRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			writeProblem(w, http.StatusTooManyRequests, "slow down")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	var delays []time.Duration
	client.sleepFn = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	}
	if _, err := client.Get(context.Background(), "/api/v1/projects", nil); err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	if len(delays) != 1 || delays[0] != 2*time.Second {
		t.Fatalf("delays = %v, want [2s]", delays)
	}
}

func TestClientRetryAttemptsAreBounded(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		writeProblem(w, http.StatusBadGateway, "upstream unavailable")
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	client.maxRetries = 2
	_, err := client.Get(context.Background(), "/api/v1/projects", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("error = %T %v", err, err)
	}
	if attempts.Load() != 3 {
		t.Fatalf("attempts = %d, want 3", attempts.Load())
	}
}

func TestClientDoesNotRetryNonIdempotentPost(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		writeProblem(w, http.StatusServiceUnavailable, "unavailable")
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	client.sleepFn = func(context.Context, time.Duration) error {
		t.Fatal("non-idempotent POST must not retry")
		return nil
	}
	_, err := client.Post(context.Background(), "/api/v1/projects", map[string]any{"name": "test"}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if attempts.Load() != 1 {
		t.Fatalf("attempts = %d, want 1", attempts.Load())
	}
}

func TestClientRetriesIdempotentPostWithReplayableBody(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		attempts++
		current := attempts
		bodies = append(bodies, string(raw))
		mu.Unlock()
		if current == 1 {
			writeProblem(w, http.StatusServiceUnavailable, "retry")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	_, err := client.Post(context.Background(), "/api/v1/projects", map[string]any{"name": "test"}, map[string]string{"Idempotency-Key": "key-1"})
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] || !strings.Contains(bodies[0], `"name":"test"`) {
		t.Fatalf("bodies = %v", bodies)
	}
}

func TestClientDoesNotRetryNonSeekableUpload(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		writeProblem(w, http.StatusServiceUnavailable, "unavailable")
	}))
	defer server.Close()

	type readerOnly struct{ io.Reader }
	client := newTestClient(t, server.URL)
	payload := "payload"
	_, err := client.Upload(context.Background(), "/api/v1/templates/id/import", readerOnly{strings.NewReader(payload)}, int64(len(payload)))
	if err == nil {
		t.Fatal("expected error")
	}
	if attempts.Load() != 1 {
		t.Fatalf("attempts = %d, want 1", attempts.Load())
	}
}

func TestClientSanitizesNonJSONErrorBody(t *testing.T) {
	const secret = "SECRET-TOKEN-should-not-leak"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, secret+"\nraw body")
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	_, err := client.Get(context.Background(), "/api/v1/projects", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "raw body") {
		t.Fatalf("error leaked raw response body: %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest {
		t.Fatalf("error = %T %v", err, err)
	}
	if apiErr.Title != http.StatusText(http.StatusBadRequest) {
		t.Fatalf("title = %q", apiErr.Title)
	}
}

func TestClientSanitizesProblemDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "about:blank",
			"title":  "bad\n\n" + strings.Repeat("T", maxAPIErrorTitleRunes+100),
			"status": http.StatusUnprocessableEntity,
			"detail": "detail\x1b[31m" + strings.Repeat("D", maxAPIErrorDetailRunes+100),
		})
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	_, err := client.Get(context.Background(), "/api/v1/projects", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v", err, err)
	}
	if strings.ContainsAny(apiErr.Title, "\n\x1b") || strings.ContainsAny(apiErr.Detail, "\n\x1b") {
		t.Fatalf("control characters not sanitized: title=%q detail=%q", apiErr.Title, apiErr.Detail)
	}
	if utf8.RuneCountInString(apiErr.Title) > maxAPIErrorTitleRunes {
		t.Fatalf("title length = %d", utf8.RuneCountInString(apiErr.Title))
	}
	if utf8.RuneCountInString(apiErr.Detail) > maxAPIErrorDetailRunes {
		t.Fatalf("detail length = %d", utf8.RuneCountInString(apiErr.Detail))
	}
	if !strings.HasPrefix(apiErr.Title, "bad ") || !strings.HasPrefix(apiErr.Detail, "detail") {
		t.Fatalf("unexpected sanitized values: title=%q detail=%q", apiErr.Title, apiErr.Detail)
	}
}

func TestReadLimitedBody(t *testing.T) {
	raw, truncated, err := readLimitedBody(strings.NewReader(strings.Repeat("x", 20)), 10)
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(raw) != 10 {
		t.Fatalf("truncated=%v len=%d", truncated, len(raw))
	}
}

func TestParseRetryAfter(t *testing.T) {
	cases := []struct {
		raw    string
		want   time.Duration
		wantOK bool
	}{
		{raw: "2", want: 2 * time.Second, wantOK: true},
		{raw: "999", want: maxRetryDelay, wantOK: true},
		{raw: "0", want: 0, wantOK: true},
		{raw: "-1", wantOK: false},
		{raw: "not-a-date", wantOK: false},
	}
	for _, tc := range cases {
		got, ok := parseRetryAfter(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseRetryAfter(%q) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestIsRetryableTransportError(t *testing.T) {
	if isRetryableTransportError(context.Canceled) {
		t.Error("context cancellation must not be retried")
	}
	if !isRetryableTransportError(errors.New("connection reset by peer")) {
		t.Error("transient network error should be retryable")
	}
}
