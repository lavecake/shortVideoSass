package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"inspoflow/internal/reqctx"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(url string) *Client {
	return &Client{
		baseURL: url,
		httpClient: &http.Client{
			Timeout: 300 * time.Second, // Long timeout for large script processing
		},
	}
}

// ProcessScript calls the synchronous processing endpoint.
func (c *Client) ProcessScript(ctx context.Context, req ProcessRequest) (*ProcessResponse, error) {
	url := fmt.Sprintf("%s/api/v1/process", c.baseURL)
	start := time.Now()

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if rid, ok := reqctx.RequestIDFromContext(ctx); ok {
		httpReq.Header.Set("X-Request-ID", rid)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		slog.Error("ai service request failed", "op", "process", "err", err, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("ai service unexpected status", "op", "process", "status", resp.StatusCode, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var result ProcessResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		slog.Error("ai service decode failed", "op", "process", "err", err, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("decode response: %w", err)
	}

	slog.Info("ai service ok", "op", "process", "took_ms", time.Since(start).Milliseconds())
	return &result, nil
}

// ProcessScriptFromURL calls the upload processing endpoint.
func (c *Client) ProcessScriptFromURL(ctx context.Context, fileURL string, genre string) (*ProcessResponse, error) {
	apiURL := fmt.Sprintf("%s/api/v1/process/upload", c.baseURL)
	start := time.Now()

	httpReq, err := http.NewRequestWithContext(ctx, "POST", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if rid, ok := reqctx.RequestIDFromContext(ctx); ok {
		httpReq.Header.Set("X-Request-ID", rid)
	}

	q := httpReq.URL.Query()
	q.Add("url", fileURL)
	if genre != "" {
		q.Add("genre", genre)
	}
	q.Add("shot_style", "faithful")
	q.Add("include_prompts", "true")
	httpReq.URL.RawQuery = q.Encode()

	httpReq.Header.Set("Accept", "application/json")

	redacted := redactURL(fileURL)
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		slog.Error("ai service request failed", "op", "process_upload", "file_url", redacted, "err", err, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("ai service unexpected status", "op", "process_upload", "file_url", redacted, "status", resp.StatusCode, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var result ProcessResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		slog.Error("ai service decode failed", "op", "process_upload", "file_url", redacted, "err", err, "took_ms", time.Since(start).Milliseconds())
		return nil, fmt.Errorf("decode response: %w", err)
	}

	slog.Info("ai service ok", "op", "process_upload", "file_url", redacted, "took_ms", time.Since(start).Milliseconds())
	return &result, nil
}

// ProcessScriptAsync calls the async processing endpoint.
func (c *Client) ProcessScriptAsync(ctx context.Context, req ProcessAsyncRequest) error {
	apiURL := fmt.Sprintf("%s/api/v1/process/async", c.baseURL)
	start := time.Now()

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", apiURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if rid, ok := reqctx.RequestIDFromContext(ctx); ok {
		httpReq.Header.Set("X-Request-ID", rid)
	}

	redacted := redactURL(req.Text)
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		slog.Error("ai service request failed", "op", "process_async", "file_url", redacted, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("ai service unexpected status", "op", "process_async", "status", resp.StatusCode, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	slog.Info("ai service async scheduled", "op", "process_async", "took_ms", time.Since(start).Milliseconds())
	return nil
}

func redactURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
