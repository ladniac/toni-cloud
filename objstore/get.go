package objstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MaxPresignGetTTL is the upper bound for a presigned GET URL (SigV4 limit; matches the Toni SDK).
const MaxPresignGetTTL = 7 * 24 * time.Hour

// GetOptions configures private reads that use the presign-get endpoint.
type GetOptions struct {
	// PresignTTL sets ttl_seconds on the presign-get request. If nil, the SDK server default is used.
	// If set, it must be in (0, MaxPresignGetTTL].
	PresignTTL *time.Duration
}

// PresignGetResult is the SDK presign-get response. Use [Client.PresignGet] when you need the
// URL (e.g. redirect) without loading object bytes in-process.
type PresignGetResult struct {
	URL     string
	Method  string
	Headers map[string]string
	Key     string
}

// Get downloads object bytes: public URL GET, or private presign-get then GET, or local file read.
// Equivalent to [Client.GetWithOptions] with empty options.
func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	return c.GetWithOptions(ctx, key, GetOptions{})
}

// GetWithOptions is like [Client.Get] but allows a custom presign-get [GetOptions.PresignTTL] for
// private (remote) clients. Options are ignored for public and local clients.
func (c *Client) GetWithOptions(ctx context.Context, key string, opts GetOptions) ([]byte, error) {
	if c.local {
		return c.getLocal(ctx, key)
	}
	if c.private {
		return c.getPrivate(ctx, key, opts)
	}
	u := c.PublicURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("objstore: get %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErrorFromResponse("get", u, resp)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("objstore: get %s: read body: %w", u, err)
	}
	return data, nil
}

// PresignGet requests a presigned GET URL for key without downloading the object. Only defined for
// private, non-local clients. For local private storage, use [Client.Get] or [Client.GetWithOptions]
// to read from disk.
func (c *Client) PresignGet(ctx context.Context, key string, opts GetOptions) (*PresignGetResult, error) {
	if c.local {
		return nil, fmt.Errorf("objstore: PresignGet is not available in local mode; use Get / GetWithOptions")
	}
	if !c.private {
		return nil, fmt.Errorf("objstore: PresignGet requires a client with objstore.Private")
	}
	path, err := c.keyToStoragePath(key)
	if err != nil {
		return nil, err
	}
	ps, err := c.presignGet(ctx, path, opts)
	if err != nil {
		return nil, err
	}
	return &PresignGetResult{
		URL:     ps.URL,
		Method:  ps.Method,
		Headers: ps.Headers,
		Key:     ps.Key,
	}, nil
}

type presignGetRequestBody struct {
	Path       string `json:"path"`
	TTLSeconds *int   `json:"ttl_seconds,omitempty"`
}

func (c *Client) getPrivate(ctx context.Context, key string, opts GetOptions) ([]byte, error) {
	path, err := c.keyToStoragePath(key)
	if err != nil {
		return nil, err
	}
	ps, err := c.presignGet(ctx, path, opts)
	if err != nil {
		return nil, err
	}
	method := ps.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, ps.URL, nil)
	if err != nil {
		return nil, err
	}
	applyPresignHeaders(req.Header, ps.Headers)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("objstore: get (private) %s: %w", ps.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErrorFromResponse("get-private", ps.URL, resp)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("objstore: get (private) %s: read body: %w", ps.URL, err)
	}
	return data, nil
}

func (c *Client) presignGet(ctx context.Context, path string, opts GetOptions) (*presignResponse, error) {
	if err := validateRelativePath(path); err != nil {
		return nil, err
	}
	var ttlSec *int
	if opts.PresignTTL != nil {
		sec, err := presignGetTTLToSeconds(*opts.PresignTTL)
		if err != nil {
			return nil, err
		}
		ttlSec = &sec
	}
	endpoint, err := c.sdkEndpoint(c.presignAPIPath("presign-get"))
	if err != nil {
		return nil, err
	}
	body := presignGetRequestBody{Path: path, TTLSeconds: ttlSec}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.cfg.Secret))
	req.Header.Set("X-Toni-App-Name", strings.TrimSpace(c.cfg.AppName))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("objstore: presign-get %s: %w", endpoint, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErrorFromResponse("presign-get", endpoint, resp)
	}
	defer resp.Body.Close()
	var out presignResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("objstore: presign-get %s: decode response: %w", endpoint, err)
	}
	if out.URL == "" || out.Method == "" {
		return nil, fmt.Errorf("objstore: presign-get %s: incomplete response (url/method)", endpoint)
	}
	return &out, nil
}

func presignGetTTLToSeconds(d time.Duration) (int, error) {
	if d <= 0 {
		return 0, fmt.Errorf("objstore: PresignTTL must be positive")
	}
	if d > MaxPresignGetTTL {
		return 0, fmt.Errorf("objstore: PresignTTL exceeds maximum (%s)", MaxPresignGetTTL)
	}
	sec := int(d / time.Second)
	if sec == 0 {
		return 0, fmt.Errorf("objstore: PresignTTL must be at least 1s")
	}
	return sec, nil
}
