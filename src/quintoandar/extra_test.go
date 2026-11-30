package quintoandar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A later empty page must not abort earlier pages that are still in flight.
func TestCrawlEmptyPageKeepsSlowEarlierPages(t *testing.T) {
	const real = 30
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Pagination struct{ PageSize, Offset int } `json:"pagination"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if body.Pagination.Offset == 10 {
			time.Sleep(150 * time.Millisecond)
		}
		hits := []map[string]any{}
		for i := body.Pagination.Offset; i < body.Pagination.Offset+body.Pagination.PageSize && i < real; i++ {
			hits = append(hits, map[string]any{"_id": fmt.Sprint(i), "_source": map[string]any{"id": i}})
		}
		json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"total": map[string]any{"value": 100}, "hits": hits}})
	}))
	defer srv.Close()
	c, _ := NewCrawler(Config{BaseURL: srv.URL, Slug: "x", Context: "SALE", PageSize: 10, Workers: 8, Logf: func(string, ...any) {}})
	cards, _, err := c.Crawl(context.Background())
	if err != nil || len(cards) != real {
		t.Fatalf("cards=%d err=%v, want %d and no error", len(cards), err, real)
	}
}

func TestCrawlInterruptReturnsError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 2 {
			cancel()
		}
		json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{
			"total": map[string]any{"value": 1000},
			"hits":  []map[string]any{{"_id": fmt.Sprint(calls.Load()), "_source": map[string]any{}}},
		}})
	}))
	defer srv.Close()
	c, _ := NewCrawler(Config{BaseURL: srv.URL, Slug: "x", Context: "SALE", PageSize: 1, Workers: 2, Logf: func(string, ...any) {}})
	if _, _, err := c.Crawl(ctx); err == nil {
		t.Fatal("expected an error after interrupt, got success")
	}
}
