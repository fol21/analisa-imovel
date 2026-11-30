package quintoandar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Offsets past the API's window return HTTP 400; that is the end of reachable results, not a failure.
func TestCrawlPaginationLimitIsCleanEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Pagination struct{ PageSize, Offset int } `json:"pagination"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if body.Pagination.Offset+body.Pagination.PageSize > 30 {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"code":400,"message":"Validation failed: [pagination: Pagination exceeds the maximum limit]"}`)
			return
		}
		hits := []map[string]any{}
		for i := 0; i < body.Pagination.PageSize; i++ {
			id := body.Pagination.Offset + i
			hits = append(hits, map[string]any{"_id": fmt.Sprint(id), "_source": map[string]any{"id": id}})
		}
		json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"total": map[string]any{"value": 500}, "hits": hits}})
	}))
	defer srv.Close()
	c, _ := NewCrawler(Config{BaseURL: srv.URL, Slug: "x", Context: "SALE", PageSize: 10, Workers: 4, Logf: func(string, ...any) {}})
	cards, _, err := c.Crawl(context.Background())
	if !errors.Is(err, ErrPageLimit) || len(cards) != 30 {
		t.Fatalf("cards=%d err=%v, want 30 cards and an ErrPageLimit partial-result error", len(cards), err)
	}
}
