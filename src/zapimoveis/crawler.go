// Package zapimoveis provides a crawler for Zap Imóveis (zapimoveis.com.br).
// The API base URL is glue-api.zapimoveis.com.br/v4/listings with GraphQL-like field selectors.
package zapimoveis

import (
	"analisa-aluguel/src/listing"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config holds zapimoveis-specific crawl parameters.
type Config struct {
	BaseURL       string
	Slug          string
	Context       string
	Types         []string
	Price         Range
	CostType      string
	Area          Range
	Bedrooms      Range
	Bathrooms     Range
	ParkingSpaces Range
	Suites        Range
	PageSize      int
	Workers       int
	Delay         time.Duration
	Retries       int
	MaxPages      int
	Cookie        string
	Headers       []string
	UserAgent     string
	Logf          func(format string, args ...any)
}

// Range represents a numeric range.
type Range struct {
	Min *float64
	Max *float64
}

// Crawler fetches listings from zapimoveis API.
type Crawler struct {
	cfg        Config
	http       *http.Client
	rateMu     sync.Mutex
	retryAfter time.Time
}

const minimumRateLimitWait = time.Minute

var errBlocked = errors.New("access blocked")
var errRateLimited = errors.New("rate limit reached")

// NewCrawler creates a zapimoveis crawler.
func NewCrawler(cfg Config) (*Crawler, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://glue-api.zapimoveis.com.br"
	}
	if cfg.PageSize < 1 {
		cfg.PageSize = 30
	}
	if cfg.Workers < 1 {
		cfg.Workers = 4
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "Mozilla/5.0"
	}
	if cfg.Logf == nil {
		cfg.Logf = func(format string, args ...any) {}
	}

	c := &Crawler{
		cfg: cfg,
		http: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
	return c, nil
}

// generateUUID creates a random UUID for the zapimoveis user parameter.
func generateUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Crawl downloads all matching listings and returns them as listing.Card records.
// It uses a bounded worker pool for parallelism and returns both cards and the API total count.
// The total count may exceed the number of cards collected if MaxPages limits the crawl.
func (c *Crawler) Crawl(ctx context.Context) ([]listing.Card, int, error) {
	// Determine business type from context
	business := "SALE"
	if strings.EqualFold(c.cfg.Context, "RENT") {
		business = "RENT"
	}

	location, err := c.resolveLocation(ctx, business)
	if err != nil {
		return nil, 0, fmt.Errorf("resolve location: %w", err)
	}

	// Build first request to get total count
	firstReq, err := c.buildRequest(1, location, business)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build first request: %w", err)
	}

	resp, err := c.doRequest(ctx, firstReq)
	if err != nil {
		return nil, 0, fmt.Errorf("first request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read first response: %w", err)
	}

	data := &ListingsResponse{}
	if err := c.decodeResponse(body, data); err != nil {
		return nil, 0, fmt.Errorf("failed to decode first response: %w", err)
	}

	if data.Search == nil || data.Search.Result == nil {
		return nil, 0, fmt.Errorf("first response missing search results")
	}
	totalCount := data.Search.TotalCount
	c.cfg.Logf("zapimoveis: API total count: %d", totalCount)

	// Collect all cards with concurrent workers
	cards := make([]*listing.Card, 0, totalCount)
	cardsMu := &sync.Mutex{}

	// Determine page count
	pageCount := (totalCount + c.cfg.PageSize - 1) / c.cfg.PageSize
	if c.cfg.MaxPages > 0 && pageCount > c.cfg.MaxPages {
		pageCount = c.cfg.MaxPages
		c.cfg.Logf("zapimoveis: limited to %d pages (max %d)", pageCount, c.cfg.MaxPages)
	}

	// Process first page
	c.collectListings(data, 1, &cards, cardsMu)

	// Fetch remaining pages with workers
	if pageCount > 1 {
		pageCtx, cancelPages := context.WithCancel(ctx)
		defer cancelPages()
		pages := make(chan int, pageCount-1)
		type pageResult struct {
			page int
			data *ListingsResponse
			err  error
		}
		results := make(chan pageResult, c.cfg.Workers)

		var wg sync.WaitGroup
		for i := 0; i < c.cfg.Workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for page := range pages {
					select {
					case <-pageCtx.Done():
						return
					default:
					}

					req, err := c.buildRequest(page, location, business)
					if err != nil {
						results <- pageResult{err: fmt.Errorf("failed to build request for page %d: %w", page, err)}
						continue
					}

					resp, err := c.doRequest(pageCtx, req)
					if err != nil {
						results <- pageResult{err: fmt.Errorf("failed to fetch page %d: %w", page, err)}
						if errors.Is(err, errBlocked) || errors.Is(err, errRateLimited) {
							cancelPages()
						}
						continue
					}

					body, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					if err != nil {
						results <- pageResult{err: fmt.Errorf("failed to read page %d response: %w", page, err)}
						continue
					}

					data := &ListingsResponse{}
					if err := c.decodeResponse(body, data); err != nil {
						results <- pageResult{err: fmt.Errorf("failed to decode page %d response: %w", page, err)}
						continue
					}

					if data.Search == nil || data.Search.Result == nil {
						results <- pageResult{err: fmt.Errorf("page %d response missing search results", page)}
						continue
					}
					results <- pageResult{page: page, data: data}
				}
			}()
		}

		for page := 2; page <= pageCount; page++ {
			pages <- page
		}
		close(pages)

		go func() {
			wg.Wait()
			close(results)
		}()

		var pageErr error
		for result := range results {
			if result.err != nil {
				c.cfg.Logf("zapimoveis: error fetching pages: %v", result.err)
				if pageErr == nil || errors.Is(result.err, errBlocked) || errors.Is(result.err, errRateLimited) {
					pageErr = result.err
				}
				continue
			}
			c.collectListings(result.data, result.page, &cards, cardsMu)
		}
		if ctx.Err() != nil && pageErr == nil {
			pageErr = ctx.Err()
		}
		if pageErr != nil {
			out := make([]listing.Card, len(cards))
			for i, card := range cards {
				out[i] = *card
			}
			return out, totalCount, pageErr
		}
	}

	c.cfg.Logf("zapimoveis: collected %d listings", len(cards))
	out := make([]listing.Card, len(cards))
	for i, card := range cards {
		out[i] = *card
	}
	return out, totalCount, nil
}

// buildRequest constructs a request for a specific page.
func (c *Crawler) buildRequest(page int, location locationResult, business string) (*http.Request, error) {
	params := url.Values{}
	params.Set("categoryPage", "RESULT")
	params.Set("business", business)
	params.Set("parentId", "null")
	params.Set("listingType", "USED")
	params.Set("images", "webp")
	params.Set("portal", "ZAP")
	params.Set("addressCity", location.Address.City)
	if location.Address.Zone != "" {
		params.Set("addressZone", location.Address.Zone)
	}
	if location.Address.Neighborhood != "" {
		params.Set("addressNeighborhood", location.Address.Neighborhood)
	}
	params.Set("addressLocationId", location.Address.LocationID)
	params.Set("addressState", location.Address.State)
	params.Set("addressType", location.Category)
	params.Set("addressPointLat", strconv.FormatFloat(*location.Address.Point.Lat, 'f', -1, 64))
	params.Set("addressPointLon", strconv.FormatFloat(*location.Address.Point.Lon, 'f', -1, 64))

	// Unit types
	if len(c.cfg.Types) > 0 {
		params.Set("unitTypes", strings.Join(c.cfg.Types, ","))
		params.Set("unitTypesV3", strings.Join(c.cfg.Types, ","))
	} else {
		params.Set("unitTypes", "APARTMENT")
		params.Set("unitTypesV3", "APARTMENT")
	}

	// Price range
	if c.cfg.Price.Min != nil {
		params.Set("priceMin", fmt.Sprintf("%.0f", *c.cfg.Price.Min))
	}
	if c.cfg.Price.Max != nil {
		params.Set("priceMax", fmt.Sprintf("%.0f", *c.cfg.Price.Max))
	}

	// Area range
	if c.cfg.Area.Min != nil {
		params.Set("usableAreasMin", fmt.Sprintf("%.0f", *c.cfg.Area.Min))
	}
	if c.cfg.Area.Max != nil {
		params.Set("usableAreasMax", fmt.Sprintf("%.0f", *c.cfg.Area.Max))
	}

	// Bedrooms
	if c.cfg.Bedrooms.Min != nil {
		params.Set("bedroomsMin", fmt.Sprintf("%.0f", *c.cfg.Bedrooms.Min))
	}
	if c.cfg.Bedrooms.Max != nil {
		params.Set("bedroomsMax", fmt.Sprintf("%.0f", *c.cfg.Bedrooms.Max))
	}

	// Bathrooms
	if c.cfg.Bathrooms.Min != nil {
		params.Set("bathroomsMin", fmt.Sprintf("%.0f", *c.cfg.Bathrooms.Min))
	}
	if c.cfg.Bathrooms.Max != nil {
		params.Set("bathroomsMax", fmt.Sprintf("%.0f", *c.cfg.Bathrooms.Max))
	}

	// Parking
	if c.cfg.ParkingSpaces.Min != nil {
		params.Set("parkingSpacesMin", fmt.Sprintf("%.0f", *c.cfg.ParkingSpaces.Min))
	}
	if c.cfg.ParkingSpaces.Max != nil {
		params.Set("parkingSpacesMax", fmt.Sprintf("%.0f", *c.cfg.ParkingSpaces.Max))
	}

	// Suites
	if c.cfg.Suites.Min != nil {
		params.Set("suitesMin", fmt.Sprintf("%.0f", *c.cfg.Suites.Min))
	}
	if c.cfg.Suites.Max != nil {
		params.Set("suitesMax", fmt.Sprintf("%.0f", *c.cfg.Suites.Max))
	}

	params.Set("unitSubTypes", "UnitSubType_NONE,DUPLEX,TRIPLEX")
	params.Set("usageTypes", "RESIDENTIAL")
	params.Set("page", fmt.Sprintf("%d", page))
	params.Set("size", fmt.Sprintf("%d", c.cfg.PageSize))
	params.Set("from", fmt.Sprintf("%d", (page-1)*c.cfg.PageSize))

	// GraphQL-like field selector
	params.Set("includeFields", strings.ReplaceAll(graphQLFields(), "pricingInfos)))),totalCount", "pricingInfos))),totalCount"))
	params.Set("__id", "search")

	// Add street address (empty in the HAR but required)
	params.Set("addressStreet", "")

	// Add a user UUID (required by the API, can be any valid UUID format)
	params.Set("user", generateUUID())

	return c.newRequest("/v4/listings", params)
}

func (c *Crawler) newRequest(path string, params url.Values) (*http.Request, error) {
	req, err := http.NewRequest("GET", c.cfg.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}

	req.URL.RawQuery = params.Encode()
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "pt-BR,pt;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Origin", "https://www.zapimoveis.com.br")
	req.Header.Set("Referer", "https://www.zapimoveis.com.br/")
	req.Header.Set("x-domain", ".zapimoveis.com.br")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "same-site")
	req.Header.Set("Pragma", "no-cache")

	if c.cfg.Cookie != "" {
		req.Header.Set("Cookie", c.cfg.Cookie)
	}

	for _, hdr := range c.cfg.Headers {
		parts := strings.SplitN(hdr, ":", 2)
		if len(parts) == 2 {
			req.Header.Set(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
		}
	}

	return req, nil
}

// doRequest executes an HTTP request with retry logic.
func (c *Crawler) doRequest(ctx context.Context, req *http.Request) (*http.Response, error) {
	req = req.WithContext(ctx)
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(math.Pow(2, float64(attempt-1))) * time.Second
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < c.cfg.Retries {
				continue
			}
			return nil, err
		}

		if resp.StatusCode >= 400 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 401 || resp.StatusCode == 403 {
				return nil, fmt.Errorf("%w (HTTP %d): %s", errBlocked, resp.StatusCode, string(body))
			}
			if resp.StatusCode == http.StatusTooManyRequests {
				wait, err := rateLimitWait(resp.Header.Get("Retry-After"), time.Now())
				if err != nil {
					return nil, fmt.Errorf("%w: invalid Retry-After: %w", errRateLimited, err)
				}
				c.rateMu.Lock()
				until := time.Now().Add(wait)
				if until.After(c.retryAfter) {
					c.retryAfter = until
				}
				c.rateMu.Unlock()
				if attempt < c.cfg.Retries {
					c.cfg.Logf("zapimoveis: HTTP 429; pausing requests for at least %s", wait)
					continue
				}
				return nil, fmt.Errorf("%w (HTTP 429): %s", errRateLimited, string(body))
			}
			if attempt < c.cfg.Retries && resp.StatusCode >= 500 {
				continue
			}
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
		}

		if c.cfg.Delay > 0 {
			select {
			case <-time.After(c.cfg.Delay):
			case <-ctx.Done():
				resp.Body.Close()
				return nil, ctx.Err()
			}
		}

		return resp, nil
	}

	return nil, fmt.Errorf("max retries exceeded")
}

func rateLimitWait(header string, now time.Time) (time.Duration, error) {
	if header == "" {
		return minimumRateLimitWait, nil
	}
	var wait time.Duration
	if seconds, err := strconv.ParseUint(strings.TrimSpace(header), 10, 64); err == nil {
		if seconds > uint64(math.MaxInt64/int64(time.Second)) {
			return 0, fmt.Errorf("delay is too large")
		}
		wait = time.Duration(seconds) * time.Second
	} else {
		date, err := http.ParseTime(strings.TrimSpace(header))
		if err != nil {
			return 0, err
		}
		wait = date.Sub(now)
	}
	if wait < minimumRateLimitWait {
		wait = minimumRateLimitWait
	}
	return wait, nil
}

func (c *Crawler) waitForRateLimit(ctx context.Context) error {
	for {
		c.rateMu.Lock()
		wait := time.Until(c.retryAfter)
		c.rateMu.Unlock()
		if wait <= 0 {
			return nil
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

// decodeResponse accepts the JSON returned by the API or a base64-encoded JSON body.
func (c *Crawler) decodeResponse(raw []byte, out interface{}) error {
	if json.Valid(raw) {
		return json.Unmarshal(raw, out)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		return fmt.Errorf("base64 decode failed: %w", err)
	}
	return json.Unmarshal(decoded, out)
}

// collectListings extracts listing data from an API response and appends to cards.
func (c *Crawler) collectListings(data *ListingsResponse, page int, cards *[]*listing.Card, mu *sync.Mutex) {
	if data == nil || data.Search == nil || data.Search.Result == nil {
		return
	}

	for position, item := range data.Search.Result.Listings {
		if item.Listing == nil {
			continue
		}

		src := item.Listing
		card := &listing.Card{
			ID:       src.ID,
			Page:     page,
			Position: position + 1,
			Source:   c.listingToMap(src),
		}
		if len(item.Medias) > 0 && item.Medias[0].Url != "" {
			card.Source["coverImage"] = item.Medias[0].Url
		}

		mu.Lock()
		*cards = append(*cards, card)
		mu.Unlock()
	}
}

// listingToMap converts a zapimoveis Listing to a map[string]interface{} for unified processing.
func (c *Crawler) listingToMap(src *Listing) map[string]any {
	m := make(map[string]any)

	m["id"] = src.ID
	m["type"] = "APARTMENT"
	if len(src.UnitTypes) > 0 {
		m["type"] = src.UnitTypes[0]
	}

	// Address
	if src.Address != nil {
		m["address"] = src.Address.Street
		m["neighbourhood"] = src.Address.Neighborhood
		m["regionName"] = src.Address.Zone
		m["city"] = src.Address.City
	}

	// Bedrooms, bathrooms, etc
	if len(src.Bedrooms) > 0 {
		m["bedrooms"] = firstNumber(src.Bedrooms)
	}
	if len(src.Bathrooms) > 0 {
		m["bathrooms"] = firstNumber(src.Bathrooms)
	}
	if len(src.ParkingSpaces) > 0 {
		m["parkingSpaces"] = firstNumber(src.ParkingSpaces)
	}
	if len(src.Suites) > 0 {
		m["suites"] = firstNumber(src.Suites)
	}

	// Area
	if len(src.UsableAreas) > 0 {
		if val := firstNumber(src.UsableAreas); val > 0 {
			m["area"] = val
		}
	}
	if len(src.TotalAreas) > 0 {
		if val := firstNumber(src.TotalAreas); val > 0 {
			m["totalArea"] = val
		}
	}

	// Pricing
	if len(src.PricingInfos) > 0 {
		pricing := src.PricingInfos[0]
		if price, err := stringToFloat(string(pricing.Price)); err == nil {
			if strings.EqualFold(pricing.BusinessType, "SALE") {
				m["salePrice"] = price
			} else if strings.EqualFold(pricing.BusinessType, "RENT") {
				m["rent"] = price
			}
		}
	}

	m["forSale"] = strings.EqualFold(c.cfg.Context, "SALE")
	m["forRent"] = strings.EqualFold(c.cfg.Context, "RENT")

	// Extra fields
	m["title"] = src.Title
	m["description"] = src.Description
	m["status"] = src.Status

	return m
}

func firstNumber(values []json.Number) float64 {
	value, _ := values[0].Float64()
	return value
}

// stringToFloat converts a string price to float64.
func stringToFloat(s string) (float64, error) {
	var val float64
	_, err := fmt.Sscanf(s, "%f", &val)
	return val, err
}

// graphQLFields returns the field selector string for the listings API.
func graphQLFields() string {
	return "fullUriFragments,page,search(result(listings(listing(advertiserUrl,h2Tag,expansionType,contractType,listingsCount,propertyDevelopers,sourceId,displayAddressType,amenities,usableAreas,constructionStatus,constructionStatusCalendar,listingType,description,title,stamps,createdAt,deletedAt,floors,unitTypes,nonActivationReason,providerId,propertyType,unitSubTypes,unitsOnTheFloor,legacyId,id,portal,portals,unitFloor,parkingSpaces,updatedAt,address,suites,publicationType,externalId,bathrooms,usageTypes,totalAreas,advertiserId,advertiserContact,whatsappNumber,bedrooms,acceptExchange,pricingInfos,showPrice,resale,buildings,capacityLimit,status,priceSuggestion,condominiumName,modality,visitToTheDecoratedCalendar,enhancedDevelopment),account(config,id,name,logoUrl,licenseNumber,showAddress,legacyVivarealId,legacyZapId,createdDate,tier,trustScore,totalCountByFilter,totalCountByAdvertiser),medias,accountLink,link,children(id,usableAreas,totalAreas,bedrooms,bathrooms,parkingSpaces,pricingInfos)))),totalCount),topoFixo(search(result(listings(listing(advertiserUrl,h2Tag,expansionType,contractType,listingsCount,propertyDevelopers,sourceId,displayAddressType,amenities,usableAreas,constructionStatus,constructionStatusCalendar,listingType,description,title,stamps,createdAt,deletedAt,floors,unitTypes,nonActivationReason,providerId,propertyType,unitSubTypes,unitsOnTheFloor,legacyId,id,portal,portals,unitFloor,parkingSpaces,updatedAt,address,suites,publicationType,externalId,bathrooms,usageTypes,totalAreas,advertiserId,advertiserContact,whatsappNumber,bedrooms,acceptExchange,pricingInfos,showPrice,resale,buildings,capacityLimit,status,priceSuggestion,condominiumName,modality,visitToTheDecoratedCalendar,enhancedDevelopment),account(config,id,name,logoUrl,licenseNumber,showAddress,legacyVivarealId,legacyZapId,createdDate,tier,trustScore,totalCountByFilter,totalCountByAdvertiser),medias,accountLink,link,children(id,usableAreas,totalAreas,bedrooms,bathrooms,parkingSpaces,pricingInfos)))),totalCount))"
}
