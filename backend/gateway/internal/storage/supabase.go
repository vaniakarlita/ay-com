package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const LocalUploadDir = "/tmp/ay-uploads"

type Client struct {
	baseURL  string
	key      string
	bucket   string
	localDir string
	http     *http.Client
}

func New(baseURL, key, bucket string) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		key:      key,
		bucket:   bucket,
		localDir: LocalUploadDir,
		http:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) Enabled() bool {
	return true
}

func (c *Client) Upload(ctx context.Context, objectPath, contentType string, data []byte) (string, error) {
	if c.baseURL != "" && c.key != "" {
		if url, err := c.uploadSupabase(ctx, objectPath, contentType, data); err == nil {
			return url, nil
		}
	}
	return c.saveLocal(objectPath, data)
}

func (c *Client) uploadSupabase(ctx context.Context, objectPath, contentType string, data []byte) (string, error) {
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", c.baseURL, c.bucket, objectPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("apikey", c.key)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "false")

	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", fmt.Errorf("storage returned %d: %s", res.StatusCode, string(body))
	}

	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", c.baseURL, c.bucket, objectPath), nil
}

func (c *Client) saveLocal(objectPath string, data []byte) (string, error) {
	clean := strings.TrimLeft(path.Clean("/"+objectPath), "/")
	if clean == "" || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid upload path")
	}
	fullPath := filepath.Join(c.localDir, filepath.FromSlash(clean))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", fmt.Errorf("create upload dir: %w", err)
	}
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return "", fmt.Errorf("write local upload: %w", err)
	}
	return "/api/uploads/files/" + clean, nil
}