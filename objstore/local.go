package objstore

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func isLocalEnv(env string) bool {
	return strings.EqualFold(strings.TrimSpace(env), "local")
}

func (c *Client) localObjectPath(key string) (string, error) {
	k := strings.TrimLeft(strings.TrimSpace(key), "/")
	if k == "" {
		return "", fmt.Errorf("objstore: invalid object key %q", key)
	}
	for _, seg := range strings.Split(k, "/") {
		if seg == ".." {
			return "", fmt.Errorf("objstore: invalid object key %q", key)
		}
	}
	rel := filepath.FromSlash(k)
	joined := filepath.Join(c.localRoot, rel)
	absRoot, err := filepath.Abs(c.localRoot)
	if err != nil {
		return "", fmt.Errorf("objstore: local root %q: %w", c.localRoot, err)
	}
	absJoined, err := filepath.Abs(joined)
	if err != nil {
		return "", fmt.Errorf("objstore: local path %q: %w", joined, err)
	}
	relOut, err := filepath.Rel(absRoot, absJoined)
	if err != nil || relOut == ".." || strings.HasPrefix(relOut, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("objstore: key %q escapes local root", key)
	}
	return joined, nil
}

func (c *Client) localKeyForPath(path string) string {
	p := strings.Trim(path, "/")
	return strings.TrimSpace(c.cfg.AppName) + "/" + p
}

func (c *Client) putLocal(ctx context.Context, path, contentType string, body io.Reader) (key, publicURL string, err error) {
	_ = contentType
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if err := validateRelativePath(path); err != nil {
		return "", "", err
	}
	key = c.localKeyForPath(path)
	dest, err := c.localObjectPath(key)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", "", fmt.Errorf("objstore: local mkdir %q: %w", filepath.Dir(dest), err)
	}
	f, err := os.Create(dest)
	if err != nil {
		return "", "", fmt.Errorf("objstore: local create %q: %w", dest, err)
	}
	if _, err := io.Copy(f, body); err != nil {
		_ = f.Close()
		return "", "", fmt.Errorf("objstore: local write %q: %w", dest, err)
	}
	if err := f.Close(); err != nil {
		return "", "", fmt.Errorf("objstore: local close %q: %w", dest, err)
	}
	return key, c.PublicURL(key), nil
}

func (c *Client) deleteLocal(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateRelativePath(path); err != nil {
		return err
	}
	key := c.localKeyForPath(path)
	dest, err := c.localObjectPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("objstore: local remove %q: %w", dest, err)
	}
	return nil
}

func (c *Client) getLocal(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dest, err := c.localObjectPath(key)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return nil, fmt.Errorf("objstore: local read %q: %w", dest, err)
	}
	return data, nil
}
