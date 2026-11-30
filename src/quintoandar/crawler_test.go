package quintoandar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeAPI serves `total` synthetic listings; offsets past the end return an empty page.
func fakeAPI(t *testing.T, total int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Pagination struct{ PageSize, Offset int } `json:"pagination"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		hits := []map[string]any{}
		for i := body.Pagination.Offset; i < body.Pagination.Offset+body.Pagination.PageSize && i < total; i++ {
			hits = append(hits, map[string]any{
				"_id": fmt.Sprint(1000 + i), "origin": "TRANSACTIONAL",
				"_source": map[string]any{
					"id": 1000 + i, "salePrice": 500000 + i, "address": "Rua, \"A\"", "city": "Rio de Janeiro",
					"imageList": []any{"a.jpg", "b.jpg"}, "amenities": []any{"X", "Y"}, "isFurnished": i%2 == 0,
					"newField": "kept",
				},
			})
		}
		json.NewEncoder(w).Encode(map[string]any{
			"search_id": "s1",
			"hits":      map[string]any{"total": map[string]any{"value": total}, "hits": hits},
		})
	}))
}

func TestCrawlParallelOrderedAndDeduped(t *testing.T) {
	srv := fakeAPI(t, 50)
	defer srv.Close()
	c, err := NewCrawler(Config{
		BaseURL: srv.URL, Slug: "x", Context: "SALE", Types: []string{"APARTMENT"},
		PageSize: 12, Workers: 5, Retries: 1, Logf: func(string, ...any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	cards, total, err := c.Crawl(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if total != 50 || len(cards) != 50 {
		t.Fatalf("total=%d cards=%d, want 50/50", total, len(cards))
	}
	for i, cd := range cards {
		if cd.ID != fmt.Sprint(1000+i) {
			t.Fatalf("card %d has id %s: output not in crawl order", i, cd.ID)
		}
	}
}

func TestCrawlMaxPages(t *testing.T) {
	srv := fakeAPI(t, 100)
	defer srv.Close()
	c, _ := NewCrawler(Config{BaseURL: srv.URL, Slug: "x", Context: "SALE", PageSize: 10, Workers: 3, MaxPages: 3, Logf: func(string, ...any) {}})
	cards, _, err := c.Crawl(context.Background())
	if err != nil || len(cards) != 30 {
		t.Fatalf("cards=%d err=%v, want 30", len(cards), err)
	}
}

func TestBlockedStopsWithClearError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer srv.Close()
	c, _ := NewCrawler(Config{BaseURL: srv.URL, Slug: "x", Context: "SALE", PageSize: 10, Workers: 2, Retries: 0, Logf: func(string, ...any) {}})
	if _, _, err := c.Crawl(context.Background()); err != ErrBlocked {
		t.Fatalf("err=%v, want ErrBlocked", err)
	}
}

func TestFetchPageRejectsIncompleteResponses(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"client error", "bad request", "HTTP 400", http.StatusBadRequest},
		{"rate limit", "", "HTTP 429", http.StatusTooManyRequests},
		{"server error", "", "HTTP 500", http.StatusInternalServerError},
		{"invalid JSON", "{", "decoding response", http.StatusOK},
		{"engine timeout", `{"engine_timed_out":true}`, "engine timed out", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c, err := NewCrawler(Config{BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.fetchPage(context.Background(), 0); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestStoreMergesDuplicateMetadataAndSkipsMissingIDs(t *testing.T) {
	c, err := NewCrawler(Config{PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	var response listResponse
	if err := json.Unmarshal([]byte(`{"search_id":"search","hits":{"hits":[
			{"_id":"1","_source":{"area":60}},
			{"_id":"1","_source":{"area":70,"bedrooms":2}},
			{"_source":{"id":2,"area":80}},
			{"_source":{"area":90}}
		]}}`), &response); err != nil {
		t.Fatal(err)
	}
	if added := c.store(0, &response); added != 2 {
		t.Fatalf("added %d cards, want 2", added)
	}
	cards := c.sorted()
	if cards[0].ID != "1" || cards[0].Source["area"] != 60.0 || cards[0].Source["bedrooms"] != 2.0 ||
		cards[1].ID != "2" || c.searchID != "search" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
}

func TestPublicURLs(t *testing.T) {
	if got := ImageURL("photo.jpg"); got != imageBase+"photo.jpg" {
		t.Fatalf("relative image URL: %q", got)
	}
	if got := ImageURL("https://example.com/photo.jpg"); got != "https://example.com/photo.jpg" {
		t.Fatalf("absolute image URL: %q", got)
	}
	if got := ImageURL(""); got != "" {
		t.Fatalf("empty image URL: %q", got)
	}
	if got := ListingURL("rent")("123"); got != "https://www.quintoandar.com.br/imovel/123/alugar" {
		t.Fatalf("rent URL: %q", got)
	}
}
