package objstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
)

// Config holds Toni SDK credentials and public URL base for object keys.
type Config struct {
	AppName       string
	Secret        string
	SDKURL        string
	PublicBaseURL string
	HTTPClient    *http.Client
	// Access must be [Public] or [Private]. In local [Env], both map to
	// .toni-obj-storage/public or .toni-obj-storage/private. Zero value is [Public].
	Access Access
	// Env when set to "local" (case-insensitive), reads and writes use the filesystem under
	// LocalRoot (default ".toni-obj-storage/public" or "…/private" by Access) instead of SDK presign.
	Env string
	// LocalRoot is the base directory for local mode. When empty, defaults to
	// .toni-obj-storage/public (Public) or .toni-obj-storage/private (Private). Ignored when not local.
	LocalRoot string
}

// Client calls Toni SDK for presigned URLs and performs uploads/deletes to object storage.
// In local mode ([Config.Env] == "local") it uses the filesystem under LocalRoot instead.
type Client struct {
	cfg       Config
	client    *http.Client
	sdk       *url.URL // nil in local mode
	public    string
	local     bool
	private   bool
	localRoot string
}

// New validates cfg and returns a [Client].
func New(cfg Config) (*Client, error) {
	acc := cfg.Access
	if acc != Public && acc != Private {
		return nil, fmt.Errorf("objstore: invalid Access (use objstore.Public or objstore.Private)")
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	local := isLocalEnv(cfg.Env)
	appName := strings.TrimSpace(cfg.AppName)
	if appName == "" {
		if local {
			appName = "local"
		} else {
			return nil, fmt.Errorf("objstore: AppName is required")
		}
	}
	cfg = Config{
		AppName:       appName,
		Secret:        cfg.Secret,
		SDKURL:        cfg.SDKURL,
		PublicBaseURL: cfg.PublicBaseURL,
		HTTPClient:    httpClient,
		Access:        acc,
		Env:           cfg.Env,
		LocalRoot:     cfg.LocalRoot,
	}

	localRoot := strings.TrimSpace(cfg.LocalRoot)
	if local {
		if localRoot == "" {
			scope := "public"
			if acc == Private {
				scope = "private"
			}
			localRoot = filepath.Join(".toni-obj-storage", scope)
		}
	}

	pub := strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	needPublicBase := acc == Public
	if needPublicBase && pub == "" {
		if local {
			pub = "http://127.0.0.1"
		} else {
			return nil, fmt.Errorf("objstore: PublicBaseURL is required (set TONI_PUBLIC_STORAGE_BASE_URL)")
		}
	}

	private := !local && acc == Private
	if local {
		localPrivate := acc == Private
		return &Client{
			cfg:       cfg,
			client:    httpClient,
			sdk:       nil,
			public:    pub,
			local:     true,
			private:   localPrivate,
			localRoot: localRoot,
		}, nil
	}
	if strings.TrimSpace(cfg.Secret) == "" {
		return nil, fmt.Errorf("objstore: Secret is required when not in local mode")
	}
	if strings.TrimSpace(cfg.SDKURL) == "" {
		return nil, fmt.Errorf("objstore: SDKURL is required when not in local mode")
	}
	sdk, err := url.Parse(strings.TrimSpace(cfg.SDKURL))
	if err != nil || sdk.Scheme == "" || sdk.Host == "" {
		return nil, fmt.Errorf("objstore: invalid SDKURL %q", cfg.SDKURL)
	}
	return &Client{
		cfg:       cfg,
		client:    httpClient,
		sdk:       sdk,
		public:    pub,
		local:     false,
		private:   private,
		localRoot: "",
	}, nil
}

func (c *Client) sdkEndpoint(rel string) (string, error) {
	if c.sdk == nil {
		return "", fmt.Errorf("objstore: SDK URL not configured (local mode)")
	}
	u := c.sdk.JoinPath(strings.TrimPrefix(rel, "/"))
	return u.String(), nil
}

// Toni SDK HTTP route prefix; must match the server (e.g. /v1/objstore/.../presign-put).
const presignAPIPrefix = "/v1/objstore"

// presignAPIPath returns a path such as /v1/objstore/public/presign-put or
// /v1/objstore/private/presign-put, depending on [Client] access.
// operation is one of: presign-put, presign-get, presign-delete.
func (c *Client) presignAPIPath(operation string) string {
	scope := "public"
	if c.private {
		scope = "private"
	}
	return presignAPIPrefix + "/" + scope + "/" + operation
}

type presignResponse struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Key     string            `json:"key"`
}

func (c *Client) presignPut(ctx context.Context, path, contentType string) (*presignResponse, error) {
	if err := validateRelativePath(path); err != nil {
		return nil, err
	}
	endpoint, err := c.sdkEndpoint(c.presignAPIPath("presign-put"))
	if err != nil {
		return nil, err
	}
	body := map[string]string{
		"path":         path,
		"content_type": contentType,
	}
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
		return nil, fmt.Errorf("objstore: presign-put %s: %w", endpoint, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErrorFromResponse("presign-put", endpoint, resp)
	}
	defer resp.Body.Close()
	var out presignResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("objstore: presign-put %s: decode response: %w", endpoint, err)
	}
	if out.URL == "" || out.Method == "" || out.Key == "" {
		return nil, fmt.Errorf("objstore: presign-put %s: incomplete response (url/method/key)", endpoint)
	}
	return &out, nil
}

func (c *Client) presignDelete(ctx context.Context, path string) (*presignResponse, error) {
	if err := validateRelativePath(path); err != nil {
		return nil, err
	}
	endpoint, err := c.sdkEndpoint(c.presignAPIPath("presign-delete"))
	if err != nil {
		return nil, err
	}
	body := map[string]string{"path": path}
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
		return nil, fmt.Errorf("objstore: presign-delete %s: %w", endpoint, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpErrorFromResponse("presign-delete", endpoint, resp)
	}
	defer resp.Body.Close()
	var out presignResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("objstore: presign-delete %s: decode response: %w", endpoint, err)
	}
	if out.URL == "" || out.Method == "" {
		return nil, fmt.Errorf("objstore: presign-delete %s: incomplete response (url/method)", endpoint)
	}
	return &out, nil
}

// keyToStoragePath strips the app prefix from an object key to yield the path passed to [Client.Put] / the SDK.
func (c *Client) keyToStoragePath(key string) (string, error) {
	prefix := strings.TrimSpace(c.cfg.AppName) + "/"
	if !strings.HasPrefix(key, prefix) {
		return "", fmt.Errorf("objstore: key %q is not under app name %q", key, c.cfg.AppName)
	}
	return key[len(prefix):], nil
}

// KeyToPath returns the relative object path (the string you pass to [Client.Put]) for a full object
// key. It is the inverse of the key returned from Put when the key is under this client's [Config.AppName].
func (c *Client) KeyToPath(key string) (string, error) {
	return c.keyToStoragePath(key)
}

func applyPresignHeaders(h http.Header, from map[string]string) {
	for k, v := range from {
		if k == "" {
			continue
		}
		h.Set(k, v)
	}
}

// Put requests a presigned upload, uploads body to object storage, and returns the object key
// and public URL (see [Client.PublicURL]).
// In local mode it writes under [Config.LocalRoot] (default .toni-obj-storage/public or …/private) without calling the SDK.
func (c *Client) Put(ctx context.Context, path, contentType string, body io.Reader) (key, publicURL string, err error) {
	if strings.TrimSpace(contentType) == "" {
		return "", "", fmt.Errorf("objstore: contentType is required")
	}
	if c.local {
		return c.putLocal(ctx, path, contentType, body)
	}
	// S3/R2 wymagają Content-Length na PUT; strumień bez długości daje chunked encoding → 411 MissingContentLength.
	data, err := io.ReadAll(body)
	if err != nil {
		return "", "", fmt.Errorf("objstore: read upload body: %w", err)
	}
	ps, err := c.presignPut(ctx, path, contentType)
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, ps.Method, ps.URL, bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	req.ContentLength = int64(len(data))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	applyPresignHeaders(req.Header, ps.Headers)
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("objstore: upload %s: %w", ps.URL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", httpErrorFromResponse("upload", ps.URL, resp)
	}
	_ = resp.Body.Close()
	if c.private {
		return ps.Key, "", nil
	}
	return ps.Key, c.PublicURL(ps.Key), nil
}

// Delete removes the object. The key must be the full object key, same as for [Client.Get] and as
// returned from [Client.Put] (e.g. myapp/public/photo.jpg). To turn a key into a Put path, use [Client.KeyToPath].
// In local mode it removes the file under [Config.LocalRoot].
func (c *Client) Delete(ctx context.Context, key string) error {
	if c.local {
		return c.deleteLocal(ctx, key)
	}
	path, err := c.keyToStoragePath(key)
	if err != nil {
		return err
	}
	ps, err := c.presignDelete(ctx, path)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, ps.Method, ps.URL, nil)
	if err != nil {
		return err
	}
	applyPresignHeaders(req.Header, ps.Headers)
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("objstore: delete %s: %w", ps.URL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return httpErrorFromResponse("delete", ps.URL, resp)
	}
	_ = resp.Body.Close()
	return nil
}

// PublicURL returns a stable, unauthenticated URL for key when [Access] is [Public] (or local
// public). For [Private] (remote or local) it returns the empty string — use [Client.Get] to read bytes.
func (c *Client) PublicURL(key string) string {
	if c.private {
		return ""
	}
	k := strings.TrimLeft(key, "/")
	return c.public + "/" + k
}

// URL is an alias for [Client.PublicURL].
func (c *Client) URL(key string) string {
	return c.PublicURL(key)
}
