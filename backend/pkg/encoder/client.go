package encoder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	endpoint string
	client   *http.Client
}

func Open(ctx context.Context, url string) (*Client, error) {
	c := &Client{endpoint: strings.TrimRight(url, "/") + "/embed", client: &http.Client{
		Timeout:       15 * time.Second,
		Transport:     &http.Transport{MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if _, err := c.Embed(ctx, "task: search result | query: readiness"); err != nil {
		return nil, fmt.Errorf("encoder readiness: %w", err)
	}
	return c, nil
}

func (e *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("create encoder request: %w", err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request embedding: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("encoder: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return nil, fmt.Errorf("read embedding: %w", err)
	}
	var v []float32
	if err = json.Unmarshal(data, &v); err != nil || len(v) != 768 {
		return nil, errors.New("invalid embedding")
	}
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	if norm < 0.99 || norm > 1.01 {
		return nil, errors.New("expected a normalized embedding")
	}
	return v, nil
}
