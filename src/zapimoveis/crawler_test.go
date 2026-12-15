package zapimoveis

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testLocationResponse = `{"result":[{"category":"neighborhood","address":{"city":"Rio de Janeiro","zone":"Zona Sul","locationId":"BR>Rio de Janeiro>NULL>Rio de Janeiro>Zona Sul>Botafogo","state":"Rio de Janeiro","neighborhood":"Botafogo","point":{"lon":-43.182741,"lat":-22.947439}},"url":"/venda/apartamentos/rj+rio-de-janeiro+zona-sul+botafogo/"}]}`

func serveTestLocation(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/v4/locations" {
		return false
	}
	_, _ = w.Write([]byte(testLocationResponse))
	return true
}

func TestNewCrawler(t *testing.T) {
	cfg := Config{
		Slug:    "botafogo-rio-de-janeiro-rj-brasil",
		Context: "SALE",
		Types:   []string{"APARTMENT"},
	}
	c, err := NewCrawler(cfg)
	if err != nil {
		t.Fatalf("NewCrawler failed: %v", err)
	}
	if c == nil {
		t.Fatal("expected non-nil crawler")
	}
	if c.cfg.BaseURL != "https://glue-api.zapimoveis.com.br" {
		t.Errorf("unexpected base URL: %s", c.cfg.BaseURL)
	}
	if c.cfg.PageSize != 30 {
		t.Errorf("unexpected page size: %d", c.cfg.PageSize)
	}
}

func TestCrawlCapturedResponseShape(t *testing.T) {
	min, max := 38.0, 58.0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveTestLocation(w, r) {
			return
		}
		q := r.URL.Query()
		if r.URL.Path != "/v4/listings" || q.Get("parentId") != "null" ||
			q.Get("usableAreasMin") != "38" || q.Get("usableAreasMax") != "58" {
			t.Errorf("unexpected request: %s", r.URL.String())
		}
		if !strings.Contains(q.Get("includeFields"), "pricingInfos))),totalCount)") {
			t.Error("totalCount must be selected inside search, not result")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":{},"search":{"totalCount":1,"result":{"listings":[{"listing":{"id":"1","bedrooms":[2],"bathrooms":[1],"parkingSpaces":[0],"suites":[1],"usableAreas":["58",60],"totalAreas":[60],"unitTypes":["APARTMENT"],"address":{"neighborhood":"Botafogo","city":"Rio de Janeiro"},"pricingInfos":[{"price":"500000","businessType":"SALE"}]},"medias":[{"url":"https://example.com/photo.jpg"}]}]}}}`))
	}))
	defer server.Close()

	c, err := NewCrawler(Config{BaseURL: server.URL, Slug: "botafogo-rio-de-janeiro-rj-brasil", Context: "SALE", Area: Range{Min: &min, Max: &max}})
	if err != nil {
		t.Fatal(err)
	}
	cards, total, err := c.Crawl(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(cards) != 1 {
		t.Fatalf("got total %d and %d cards", total, len(cards))
	}
	for key, want := range map[string]any{"id": "1", "bedrooms": float64(2), "parkingSpaces": float64(0), "area": float64(58), "salePrice": float64(500000), "coverImage": "https://example.com/photo.jpg"} {
		if got := cards[0].Source[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

func TestDecodeListingPrices(t *testing.T) {
	c, _ := NewCrawler(Config{Context: "SALE"})
	for _, tc := range []struct {
		name, priceJSON string
		want            float64
		present         bool
	}{
		{"number", `500000.5`, 500000.5, true},
		{"string", `"500000.5"`, 500000.5, true},
		{"zero", `0`, 0, true},
		{"null", `null`, 0, false},
		{"empty string", `""`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"search":{"totalCount":1,"result":{"listings":[{"listing":{"id":"1","pricingInfos":[{"price":` + tc.priceJSON + `,"businessType":"SALE"}]}}]}}}`
			var data ListingsResponse
			if err := c.decodeResponse([]byte(raw), &data); err != nil {
				t.Fatal(err)
			}
			listing := data.Search.Result.Listings[0].Listing
			got, present := c.listingToMap(listing)["salePrice"]
			if present != tc.present || (present && got != tc.want) {
				t.Fatalf("salePrice = %v, present = %t; want %v, present = %t", got, present, tc.want, tc.present)
			}
		})
	}
}

func TestCrawlPageFailuresReturnPartialResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveTestLocation(w, r) {
			return
		}
		if r.URL.Query().Get("page") != "1" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"search":{"totalCount":5,"result":{"listings":[{"listing":{"id":"1"}}]}}}`))
	}))
	defer server.Close()
	c, _ := NewCrawler(Config{BaseURL: server.URL, Slug: "botafogo-rio-de-janeiro-rj-brasil", PageSize: 1, Workers: 1})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cards, total, err := c.Crawl(ctx)
	if err == nil || total != 5 || len(cards) != 1 {
		t.Fatalf("got total=%d cards=%d error=%v", total, len(cards), err)
	}
}

func TestRateLimitWait(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		header string
		want   time.Duration
		bad    bool
	}{
		{"", time.Minute, false},
		{"5", time.Minute, false},
		{"120", 2 * time.Minute, false},
		{now.Add(90 * time.Second).Format(http.TimeFormat), 90 * time.Second, false},
		{now.Add(-time.Minute).Format(http.TimeFormat), time.Minute, false},
		{"invalid", 0, true},
		{"18446744073709551615", 0, true},
	} {
		got, err := rateLimitWait(tc.header, now)
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("rateLimitWait(%q) = %s, %v; want %s, bad=%t", tc.header, got, err, tc.want, tc.bad)
		}
	}
}

func TestRateLimitPausesAllWorkers(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "120")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
	}))
	defer server.Close()
	paused := make(chan struct{}, 1)
	c, _ := NewCrawler(Config{Retries: 1, Logf: func(string, ...any) { paused <- struct{}{} }})
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	done := make(chan error, 2)
	go func() {
		_, err := c.doRequest(ctx, req)
		done <- err
	}()
	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("request did not enter the rate-limit pause")
	}
	c.rateMu.Lock()
	wait := time.Until(c.retryAfter)
	c.rateMu.Unlock()
	if wait < 119*time.Second || wait > 120*time.Second {
		cancel()
		t.Fatalf("shared pause = %s, want approximately 120s", wait)
	}
	go func() {
		req, _ := http.NewRequest(http.MethodGet, server.URL, nil)
		_, err := c.doRequest(ctx, req)
		done <- err
	}()
	select {
	case err := <-done:
		cancel()
		t.Fatalf("request returned before the pause ended: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != context.Canceled {
				t.Errorf("expected cancellation, got %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("request did not stop after cancellation")
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("sent %d requests during pause, want 1", got)
	}
}

func TestCrawlStopsOnBlockOrExhaustedRateLimit(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if serveTestLocation(w, r) {
					return
				}
				requests.Add(1)
				if r.URL.Query().Get("page") == "1" {
					_, _ = w.Write([]byte(`{"search":{"totalCount":4,"result":{"listings":[{"listing":{"id":"1"}}]}}}`))
					return
				}
				http.Error(w, "blocked", status)
			}))
			defer server.Close()
			c, _ := NewCrawler(Config{BaseURL: server.URL, Slug: "botafogo-rio-de-janeiro-rj-brasil", PageSize: 1, Workers: 1})
			cards, total, err := c.Crawl(context.Background())
			if err == nil || total != 4 || len(cards) != 1 {
				t.Fatalf("total=%d cards=%d error=%v", total, len(cards), err)
			}
			if got := requests.Load(); got != 2 {
				t.Fatalf("sent %d listing requests, want 2", got)
			}
		})
	}
}

func TestCrawlResolvesSlugForEveryPage(t *testing.T) {
	var locationLookups, listingRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v4/locations":
			locationLookups.Add(1)
			if r.URL.Query().Get("q") != "botafogo" {
				t.Errorf("unexpected location query: %q", r.URL.Query().Get("q"))
			}
			_, _ = w.Write([]byte(`{"result":[
				{"category":"neighborhood","address":{"city":"Rio de Janeiro","state":"Rio de Janeiro","neighborhood":"Botafogo","locationId":"rio","point":{"lat":-22.9,"lon":-43.1}},"url":"/venda/apartamentos/rj+rio-de-janeiro+zona-sul+botafogo/"},
				{"category":"neighborhood","address":{"city":"Campinas","state":"São Paulo","neighborhood":"Botafogo","locationId":"campinas","point":{"lat":-22.899429,"lon":-47.076552}},"url":"/venda/apartamentos/sp+campinas++botafogo/"}
			]}`))
		case "/v4/listings":
			listingRequests.Add(1)
			q := r.URL.Query()
			for key, want := range map[string]string{
				"addressCity": "Campinas", "addressState": "São Paulo", "addressNeighborhood": "Botafogo",
				"addressLocationId": "campinas", "addressPointLat": "-22.899429", "addressPointLon": "-47.076552",
			} {
				if got := q.Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
			if q.Has("addressZone") {
				t.Error("unexpected zone for Campinas")
			}
			_, _ = w.Write([]byte(`{"search":{"totalCount":2,"result":{"listings":[{"listing":{"id":"1"}}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c, _ := NewCrawler(Config{BaseURL: server.URL, Slug: "botafogo-campinas-sp-brasil", PageSize: 1, Workers: 1})
	cards, total, err := c.Crawl(context.Background())
	if err != nil || total != 2 || len(cards) != 2 {
		t.Fatalf("total=%d cards=%d error=%v", total, len(cards), err)
	}
	if locationLookups.Load() != 1 || listingRequests.Load() != 2 {
		t.Fatalf("lookups=%d listing requests=%d", locationLookups.Load(), listingRequests.Load())
	}
}

func TestResolveLocationMultiwordAndMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "jardim botanico" {
			_, _ = w.Write([]byte(`{"result":[{"category":"neighborhood","address":{"city":"São Paulo","state":"São Paulo","neighborhood":"Jardim Botânico","locationId":"sp-location","point":{"lat":-23.6,"lon":-46.6}},"url":"/venda/apartamentos/sp+sao-paulo++jd-botanico/"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":[]}`))
	}))
	defer server.Close()
	c, _ := NewCrawler(Config{BaseURL: server.URL, Slug: "jardim-botanico-sao-paulo-sp-brasil"})
	loc, err := c.resolveLocation(context.Background(), "SALE")
	if err != nil || loc.Address.LocationID != "sp-location" {
		t.Fatalf("location=%+v error=%v", loc, err)
	}
	c.cfg.Slug = "missing-city-rj-brasil"
	if _, err := c.resolveLocation(context.Background(), "SALE"); err == nil {
		t.Fatal("expected an error for an unknown location")
	}
}

func TestResolveLocationCityAndIncompleteMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "sao" {
			_, _ = w.Write([]byte(`{"result":[{"category":"city","address":{"city":"São Paulo","state":"São Paulo","locationId":"city","point":{"lat":-23.55,"lon":-46.63}},"url":"/venda/apartamentos/sp+sao-paulo/"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":[{"category":"neighborhood","address":{"city":"Campinas","state":"São Paulo","neighborhood":"Botafogo","locationId":"campinas","point":{"lat":-22.9}},"url":"/venda/apartamentos/sp+campinas++botafogo/"}]}`))
	}))
	defer server.Close()
	c, _ := NewCrawler(Config{BaseURL: server.URL, Slug: "sao-paulo-sp-brasil"})
	loc, err := c.resolveLocation(context.Background(), "SALE")
	if err != nil || loc.Category != "city" || loc.Address.City != "São Paulo" {
		t.Fatalf("location=%+v error=%v", loc, err)
	}
	c.cfg.Slug = "botafogo-campinas-sp-brasil"
	if _, err := c.resolveLocation(context.Background(), "SALE"); err == nil || !strings.Contains(err.Error(), "missing address metadata") {
		t.Fatalf("expected incomplete location error, got %v", err)
	}
}

func TestBuildRequest(t *testing.T) {
	cfg := Config{
		BaseURL:   "https://glue-api.zapimoveis.com.br",
		Slug:      "botafogo-rio-de-janeiro-rj-brasil",
		Context:   "SALE",
		Types:     []string{"APARTMENT"},
		PageSize:  30,
		UserAgent: "test",
	}
	c, _ := NewCrawler(cfg)

	var locations struct {
		Result []locationResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(testLocationResponse), &locations); err != nil {
		t.Fatal(err)
	}
	req, err := c.buildRequest(1, locations.Result[0], "SALE")
	if err != nil {
		t.Fatalf("buildRequest failed: %v", err)
	}

	if req.Method != "GET" {
		t.Errorf("expected GET, got %s", req.Method)
	}

	q := req.URL.Query()
	if q.Get("page") != "1" {
		t.Errorf("expected page=1, got %s", q.Get("page"))
	}
	if q.Get("size") != "30" {
		t.Errorf("expected size=30, got %s", q.Get("size"))
	}
	if q.Get("business") != "SALE" {
		t.Errorf("expected business=SALE, got %s", q.Get("business"))
	}
	if q.Get("addressNeighborhood") != "Botafogo" {
		t.Errorf("expected Botafogo neighborhood")
	}
}

func TestDecodeResponse(t *testing.T) {
	cfg := Config{}
	c, _ := NewCrawler(cfg)

	// Create a valid response
	resp := ListingsResponse{
		Search: &SearchData{
			TotalCount: 42,
			Result: &SearchResult{
				Listings: []ListingWrapper{},
			},
		},
	}

	// Marshal to JSON and encode to base64
	jsonBytes, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	encoded := base64.StdEncoding.EncodeToString(jsonBytes)
	raw := []byte(encoded)

	// Decode
	var decoded ListingsResponse
	err = c.decodeResponse(raw, &decoded)
	if err != nil {
		t.Fatalf("decodeResponse failed: %v", err)
	}

	if decoded.Search.TotalCount != 42 {
		t.Errorf("expected total count 42, got %d", decoded.Search.TotalCount)
	}
}

func TestListingToMap(t *testing.T) {
	cfg := Config{Context: "SALE"}
	c, _ := NewCrawler(cfg)

	listing := &Listing{
		ID:            "12345",
		Title:         "Test Apt",
		Bedrooms:      []json.Number{"2", "2"},
		Bathrooms:     []json.Number{"1", "1"},
		ParkingSpaces: []json.Number{"1", "1"},
		Suites:        []json.Number{"1", "1"},
		UsableAreas:   []json.Number{"80", "80"},
		UnitTypes:     []string{"APARTMENT"},
		Address: &Address{
			Street:       "Av. Test",
			Neighborhood: "Botafogo",
			Zone:         "Zona Sul",
			City:         "Rio de Janeiro",
		},
		PricingInfos: []PricingInfo{
			{Price: "500000", BusinessType: "SALE"},
		},
	}

	m := c.listingToMap(listing)

	if m["id"] != "12345" {
		t.Errorf("expected id 12345, got %v", m["id"])
	}
	if m["type"] != "APARTMENT" {
		t.Errorf("expected type APARTMENT, got %v", m["type"])
	}
	if m["address"] != "Av. Test" {
		t.Errorf("expected address, got %v", m["address"])
	}
	if bedrooms, ok := m["bedrooms"].(float64); !ok || bedrooms != 2 {
		t.Errorf("expected bedrooms=2, got %v", m["bedrooms"])
	}
	if area, ok := m["area"].(float64); !ok || area != 80 {
		t.Errorf("expected area=80, got %v", m["area"])
	}
	if price, ok := m["salePrice"].(float64); !ok || price != 500000 {
		t.Errorf("expected salePrice=500000, got %v", m["salePrice"])
	}
}

func TestCrawlWithMockServer(t *testing.T) {
	// Create mock response
	resp := ListingsResponse{
		Search: &SearchData{
			TotalCount: 2,
			Result: &SearchResult{
				Listings: []ListingWrapper{
					{
						Listing: &Listing{
							ID:            "1",
							Title:         "Apt 1",
							Bedrooms:      []json.Number{"2", "2"},
							Bathrooms:     []json.Number{"1", "1"},
							ParkingSpaces: []json.Number{"1", "1"},
							UsableAreas:   []json.Number{"80", "80"},
							UnitTypes:     []string{"APARTMENT"},
							Address: &Address{
								Street:       "Rua A",
								Neighborhood: "Botafogo",
								Zone:         "Zona Sul",
								City:         "Rio de Janeiro",
							},
							PricingInfos: []PricingInfo{
								{Price: "500000", BusinessType: "SALE"},
							},
						},
					},
				},
			},
		},
	}

	jsonBytes, _ := json.Marshal(resp)
	encoded := base64.StdEncoding.EncodeToString(jsonBytes)

	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveTestLocation(w, r) {
			return
		}
		if !bytes.Contains([]byte(r.URL.String()), []byte("/v4/listings")) {
			t.Errorf("expected /v4/listings in URL, got %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(encoded))
	}))
	defer server.Close()

	cfg := Config{
		BaseURL:   server.URL,
		Slug:      "botafogo-rio-de-janeiro-rj-brasil",
		Context:   "SALE",
		Types:     []string{"APARTMENT"},
		PageSize:  30,
		Workers:   1,
		Delay:     0,
		Retries:   1,
		UserAgent: "test",
		Logf:      func(format string, args ...any) {},
	}

	c, err := NewCrawler(cfg)
	if err != nil {
		t.Fatalf("NewCrawler failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cards, total, err := c.Crawl(ctx)
	if err != nil {
		t.Fatalf("Crawl failed: %v", err)
	}

	if total != 2 {
		t.Errorf("expected total=2, got %d", total)
	}

	if len(cards) < 1 {
		t.Fatalf("expected at least 1 card, got %d", len(cards))
	}

	if cards[0].ID != "1" {
		t.Errorf("expected first card ID=1, got %s", cards[0].ID)
	}

	if cards[0].Source["id"] != "1" {
		t.Errorf("expected source id=1, got %v", cards[0].Source["id"])
	}
}

func TestCrawlMaxPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveTestLocation(w, r) {
			return
		}
		resp := ListingsResponse{
			Search: &SearchData{
				TotalCount: 100,
				Result: &SearchResult{
					Listings: []ListingWrapper{
						{
							Listing: &Listing{
								ID:        "test",
								UnitTypes: []string{"APARTMENT"},
							},
						},
					},
				},
			},
		}

		jsonBytes, _ := json.Marshal(resp)
		encoded := base64.StdEncoding.EncodeToString(jsonBytes)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(encoded))
	}))
	defer server.Close()

	cfg := Config{
		BaseURL:   server.URL,
		Slug:      "botafogo-rio-de-janeiro-rj-brasil",
		Context:   "SALE",
		Types:     []string{"APARTMENT"},
		PageSize:  30,
		Workers:   1,
		MaxPages:  2,
		Delay:     0,
		Retries:   1,
		UserAgent: "test",
		Logf:      func(format string, args ...any) {},
	}

	c, _ := NewCrawler(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cards, total, err := c.Crawl(ctx)
	if err != nil {
		t.Fatalf("Crawl failed: %v", err)
	}

	// Should respect MaxPages limit
	if total != 100 {
		t.Errorf("expected API total=100, got %d", total)
	}

	if len(cards) < 2 {
		t.Fatalf("expected at least 2 cards (2 pages), got %d", len(cards))
	}
}
