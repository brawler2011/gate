package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/brawler2011/gate/backend/internal/postgres/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
)

type Encoder struct {
	endpoint string
	client   *http.Client
}

func NewEncoder(url string) *Encoder {
	return &Encoder{endpoint: strings.TrimRight(url, "/") + "/embed", client: &http.Client{
		Timeout:       15 * time.Second,
		Transport:     &http.Transport{MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (e *Encoder) embed(ctx context.Context, text string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, strings.NewReader(text))
	if err != nil {
		return "", fmt.Errorf("create encoder request: %w", err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := e.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request embedding: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("encoder: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return "", fmt.Errorf("read embedding: %w", err)
	}
	var v []float32
	if err = json.Unmarshal(data, &v); err != nil || len(v) != 768 {
		return "", errors.New("invalid embedding")
	}
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	if norm < 0.99 || norm > 1.01 {
		return "", errors.New("expected a normalized embedding")
	}
	return pgvector.NewVector(v).String(), nil
}

func (e *Encoder) query(ctx context.Context, text string) *string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	vector, err := e.embed(ctx, "task: search result | query: "+text)
	if err != nil {
		return nil
	}
	return &vector
}

func (r *ProblemsRepo) IndexNext(ctx context.Context) error {
	job, err := r.queries.PendingEmbedding(ctx)
	if err != nil {
		return err
	}
	value, err := r.Encoder.embed(ctx, "title: "+job.Title+" | text: "+job.Body)
	if err != nil {
		return err
	}
	return r.queries.StoreEmbedding(ctx, sqlc.StoreEmbeddingParams{ProblemID: job.ProblemID, Generation: job.Generation, Value: value})
}

func (r *ProblemsRepo) RunIndexer(ctx context.Context) error {
	for ctx.Err() == nil {
		err := r.IndexNext(ctx)
		if err == nil {
			continue
		}
		delay := 2 * time.Second
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			slog.WarnContext(ctx, "problem indexing paused", "error", err)
			delay = 15 * time.Second
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}
