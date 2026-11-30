package quintoandar

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"analisa-aluguel/src/listing"
)

const imageBase = "https://www.quintoandar.com.br/img/crop/landscape/540x360/"

// ImageURL turns a photo file name into its full URL.
func ImageURL(name string) string {
	if name == "" || strings.HasPrefix(name, "http") {
		return name
	}
	return imageBase + name
}

// ListingURL returns a function building the public page URL of a listing for a business context.
func ListingURL(businessContext string) func(id string) string {
	path := "comprar"
	if strings.EqualFold(businessContext, "RENT") {
		path = "alugar"
	}
	return func(id string) string {
		return fmt.Sprintf("https://www.quintoandar.com.br/imovel/%s/%s", id, path)
	}
}

// sorted returns the collected cards in crawl order, independent of worker completion order.
func (c *Crawler) sorted() []card {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]card, 0, len(c.cards))
	for _, cd := range c.cards {
		out = append(out, cd)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

var listFields = []string{
	"id", "coverImage", "rent", "totalCost", "salePrice", "iptuPlusCondominium", "area",
	"imageList", "imageCaptionList", "address", "regionName", "city", "visitStatus",
	"activeSpecialConditions", "type", "forRent", "forSale", "isPrimaryMarket", "developmentId",
	"developmentName", "constructionStatus", "forecastDeliveryDate", "minPrice", "maxPrice",
	"minArea", "maxArea", "minBedrooms", "maxBedrooms", "minParkingSpaces", "maxParkingSpaces",
	"bedrooms", "parkingSpaces", "suites", "listingTags", "yield", "yieldStrategy",
	"neighbourhood", "categories", "bathrooms", "isFurnished", "installations", "amenities",
	"shortRentDescription", "shortSaleDescription",
}

// Config controls a crawl of one QuintoAndar search.
type Config struct {
	BaseURL                                    string
	Slug                                       string
	Context                                    string // SALE or RENT
	Types                                      []string
	Price                                      Range  // sale price or rental total cost, BRL
	CostType                                   string // price filter key; defaults to SALE_PRICE (SALE) or TOTAL_COST (RENT)
	Area                                       Range  // m2
	Bedrooms, Bathrooms, ParkingSpaces, Suites Range
	PageSize                                   int
	Workers                                    int
	Delay                                      time.Duration // minimum interval between requests, shared by all workers
	Retries                                    int
	MaxPages                                   int // 0 = until the end
	Cookie                                     string
	Headers                                    []string
	UserAgent                                  string
	Logf                                       func(format string, args ...any)
}

// card is one listing as returned in hits.hits[]._source, plus crawl metadata.
type card = listing.Card

type listResponse struct {
	EngineTimedOut bool   `json:"engine_timed_out"`
	SearchID       string `json:"search_id"`
	Hits           struct {
		Total struct {
			Value int `json:"value"`
		} `json:"total"`
		Hits []struct {
			ID     string         `json:"_id"`
			Origin string         `json:"origin"`
			Source map[string]any `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

type Crawler struct {
	cfg      Config
	client   *http.Client
	deviceID string
	tick     <-chan time.Time

	mu       sync.Mutex
	cards    map[string]card
	searchID string
}

func NewCrawler(cfg Config) (*Crawler, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 40)
	if _, err := cryptorand.Read(buf); err != nil {
		return nil, err
	}
	return &Crawler{
		cfg:      cfg,
		client:   &http.Client{Jar: jar, Timeout: 30 * time.Second},
		deviceID: base64.RawURLEncoding.EncodeToString(buf),
		cards:    map[string]card{},
	}, nil
}

func (c *Crawler) buildBody(offset int, searchID string) ([]byte, error) {
	ctxMap := map[string]any{
		"deviceId": c.deviceID, "listShowing": true, "mapShowing": true,
		"numPhotos": 12, "isSSR": false,
	}
	if searchID != "" {
		ctxMap["searchId"] = searchID
	}
	empty := map[string]any{}
	body := map[string]any{
		"slug":       c.cfg.Slug,
		"topics":     []any{},
		"fields":     listFields,
		"sorting":    map[string]any{"criteria": "RELEVANCE", "order": "DESC"},
		"pagination": map[string]any{"pageSize": c.cfg.PageSize, "offset": offset},
		"context":    ctxMap,
		"filters": map[string]any{
			"unknownSlugs": []any{}, "enableFlexibleSearch": true,
			"businessContext": c.cfg.Context,
			"location": map[string]any{
				"coordinate": empty, "viewport": empty, "neighborhoods": []any{}, "countryCode": "BR",
			},
			"priceRange": c.priceRange(), "availability": "ANY", "occupancy": "ANY",
			"partnerIds": []any{}, "specialConditions": []any{}, "excludedSpecialConditions": []any{},
			"blocklist": []any{}, "selectedHouses": []any{}, "categories": []any{},
			"houseSpecs": map[string]any{
				"area": c.cfg.Area.json(), "houseTypes": c.cfg.Types, "amenities": []any{}, "installations": []any{},
				"bathrooms": c.cfg.Bathrooms.json(), "bedrooms": c.cfg.Bedrooms.json(),
				"parkingSpace": c.cfg.ParkingSpaces.json(), "suites": c.cfg.Suites.json(),
			},
			"origin": "HYBRID",
		},
		"locationDescriptions": []any{map[string]any{"description": c.cfg.Slug}},
	}
	return json.Marshal(body)
}

func (c *Crawler) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "pt-BR,pt;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Origin", "https://www.quintoandar.com.br")
	req.Header.Set("Referer", "https://www.quintoandar.com.br/")
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	if c.cfg.Cookie != "" {
		req.Header.Set("Cookie", c.cfg.Cookie)
	}
	for _, h := range c.cfg.Headers {
		if k, v, ok := strings.Cut(h, ":"); ok {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
}

var ErrBlocked = errors.New("blocked by the server (HTTP 401/403); try -cookie/-header copied from your browser")

// ErrPageLimit means the API refuses offsets beyond its maximum window; narrow the filters to reach more listings.
var ErrPageLimit = errors.New("pagination limit reached")

// fetchPage requests one page, retrying transient failures with jittered exponential backoff.
func (c *Crawler) fetchPage(ctx context.Context, offset int) (*listResponse, error) {
	c.mu.Lock()
	searchID := c.searchID
	c.mu.Unlock()
	body, err := c.buildBody(offset, searchID)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<attempt) * 500 * time.Millisecond
			backoff += time.Duration(rand.Int64N(int64(backoff / 2)))
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if c.tick != nil {
			select {
			case <-c.tick:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/house-listing-search/v3/search/list", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		c.setHeaders(req)
		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			lastErr = ErrBlocked
			continue
		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			lastErr = fmt.Errorf("offset %d: HTTP %d", offset, resp.StatusCode)
			continue
		case resp.StatusCode != http.StatusOK:
			if resp.StatusCode == http.StatusBadRequest && strings.Contains(string(data), "Pagination exceeds") {
				return nil, ErrPageLimit
			}
			return nil, fmt.Errorf("offset %d: HTTP %d: %.200s", offset, resp.StatusCode, data)
		case readErr != nil:
			lastErr = readErr
			continue
		}
		var lr listResponse
		if err := json.Unmarshal(data, &lr); err != nil {
			return nil, fmt.Errorf("offset %d: decoding response: %w", offset, err)
		}
		if lr.EngineTimedOut {
			lastErr = fmt.Errorf("offset %d: engine timed out (partial page)", offset)
			continue
		}
		return &lr, nil
	}
	return nil, lastErr
}

// store adds a page's hits to the shared map, deduplicating by id, and returns how many were new.
func (c *Crawler) store(offset int, lr *listResponse) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.searchID == "" {
		c.searchID = lr.SearchID
	}
	added := 0
	for i, h := range lr.Hits.Hits {
		id := h.ID
		if id == "" {
			id = listing.IDString(h.Source["id"])
		}
		if id == "" {
			continue
		}
		if _, dup := c.cards[id]; dup {
			// keep the first copy but fill in any metadata only this response has
			cd := c.cards[id]
			if cd.Source == nil {
				cd.Source = map[string]any{}
				c.cards[id] = cd
			}
			for k, v := range h.Source {
				if _, ok := cd.Source[k]; !ok {
					cd.Source[k] = v
				}
			}
			continue
		}
		c.cards[id] = card{ID: id, Origin: h.Origin, Page: offset / c.cfg.PageSize, Position: offset + i, Source: h.Source}
		added++
	}
	return added
}

// crawl fetches offset 0 to learn the total, then fans the remaining offsets out to a worker pool.
func (c *Crawler) Crawl(ctx context.Context) ([]card, int, error) {
	if c.cfg.Delay > 0 {
		t := time.NewTicker(c.cfg.Delay)
		defer t.Stop()
		c.tick = t.C
	}
	first, err := c.fetchPage(ctx, 0)
	if err != nil {
		return nil, 0, err
	}
	total := first.Hits.Total.Value
	c.store(0, first)
	c.cfg.Logf("total reported by the API: %d", total)
	if len(first.Hits.Hits) == 0 {
		return c.sorted(), total, nil
	}

	pages := (total + c.cfg.PageSize - 1) / c.cfg.PageSize
	if c.cfg.MaxPages > 0 && pages > c.cfg.MaxPages {
		pages = c.cfg.MaxPages
	}

	parent := ctx
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	jobs := make(chan int)
	// end is the lowest offset known to be empty; earlier pages in flight must still finish.
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
		endMu    sync.Mutex
		end      = -1
		limitHit atomic.Bool
	)
	pastEnd := func(offset int) bool {
		endMu.Lock()
		defer endMu.Unlock()
		return end >= 0 && offset >= end
	}
	markEnd := func(offset int) {
		endMu.Lock()
		defer endMu.Unlock()
		if end < 0 || offset < end {
			end = offset
		}
	}
	for w := 0; w < c.cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for offset := range jobs {
				if pastEnd(offset) {
					continue
				}
				lr, err := c.fetchPage(ctx, offset)
				if errors.Is(err, ErrPageLimit) {
					c.cfg.Logf("offset %d: API pagination limit reached", offset)
					limitHit.Store(true)
					markEnd(offset)
					continue
				}
				if err != nil {
					if ctx.Err() == nil {
						errOnce.Do(func() { firstErr = err; cancel() })
					}
					return
				}
				if len(lr.Hits.Hits) == 0 {
					c.cfg.Logf("offset %d: empty page, end of listing", offset)
					markEnd(offset)
					continue
				}
				added := c.store(offset, lr)
				c.cfg.Logf("offset %d: %d hits, %d new", offset, len(lr.Hits.Hits), added)
			}
		}()
	}
feed:
	for p := 1; p < pages; p++ {
		offset := p * c.cfg.PageSize
		if pastEnd(offset) {
			break
		}
		select {
		case jobs <- offset:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return c.sorted(), total, firstErr
	}
	if err := parent.Err(); err != nil {
		return c.sorted(), total, err
	}
	if limitHit.Load() {
		cards := c.sorted()
		return cards, total, fmt.Errorf("%w: collected %d of %d listings; narrow the search (-slug, -types) to reach the rest", ErrPageLimit, len(cards), total)
	}
	return c.sorted(), total, nil
}
