// Command analisa-aluguel downloads listings and writes a CSV, metrics JSON, and HTML report.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"analisa-aluguel/src/adapter"
	"analisa-aluguel/src/export"
	"analisa-aluguel/src/input"
	"analisa-aluguel/src/listing"
	"analisa-aluguel/src/metrics"
	"analisa-aluguel/src/quintoandar"
	"analisa-aluguel/src/report"
	"analisa-aluguel/src/unified"
	"analisa-aluguel/src/zapimoveis"
)

type headerFlags []string

func (h *headerFlags) String() string     { return strings.Join(*h, "; ") }
func (h *headerFlags) Set(v string) error { *h = append(*h, v); return nil }

type rangeFlag struct{ r *input.Range }

func (f rangeFlag) String() string {
	if f.r == nil {
		return ""
	}
	format := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	if f.r.Min == nil && f.r.Max == nil {
		return ""
	}
	if f.r.Min != nil && f.r.Max != nil && *f.r.Min == *f.r.Max {
		return format(f.r.Min)
	}
	return format(f.r.Min) + "-" + format(f.r.Max)
}
func (f rangeFlag) Set(v string) (err error) {
	parsed, err := quintoandar.ParseRange(v)
	if err != nil {
		return err
	}
	*f.r = input.Range{Min: parsed.Min, Max: parsed.Max}
	return nil
}

func recordedFlags(fs *flag.FlagSet) map[string]string {
	flags := make(map[string]string)
	fs.VisitAll(func(f *flag.Flag) {
		value := f.Value.String()
		switch f.Name {
		case "cookie", "header":
			if value != "" {
				value = "[redacted]"
			}
		case "base":
			u, err := url.Parse(value)
			if err != nil {
				value = "[redacted: invalid URL]"
			} else {
				u.User = nil
				u.RawQuery = ""
				u.ForceQuery = false
				u.Fragment = ""
				value = u.String()
			}
		}
		flags[f.Name] = value
	})
	return flags
}

func siteBaseURL(site, override string, primary bool) string {
	if primary && override != "" {
		return override
	}
	if site == "quintoandar" {
		return "https://apigw.prod.quintoandar.com.br"
	}
	return ""
}

func main() {
	var headers headerFlags
	cfg := input.Config{Site: "quintoandar,zapimoveis", Logf: log.Printf}
	var types, parsers string
	flag.StringVar(&cfg.Site, "site", cfg.Site, `data source: "quintoandar", "zapimoveis", or comma-separated list (default: all sites)`)
	flag.StringVar(&cfg.BaseURL, "base", "", "API base URL override for the first selected site")
	flag.StringVar(&cfg.Slug, "slug", "botafogo-rio-de-janeiro-rj-brasil", "location slug from the search page URL")
	flag.StringVar(&cfg.Context, "context", "SALE", "business context: SALE (comprar) or RENT (alugar)")
	flag.StringVar(&types, "types", "APARTMENT", "comma-separated house types (APARTMENT,HOUSE,STUDIO_OR_KITCHENETTE,HOUSE_IN_CONDOMINIUM)")
	flag.Var(rangeFlag{&cfg.Price}, "price", `price range in BRL: "min-max", "min-" or "-max" (sale price, or total cost for RENT)`)
	flag.StringVar(&cfg.CostType, "cost-type", "", "price filter cost type (default SALE_PRICE for SALE, TOTAL_COST for RENT)")
	flag.Var(rangeFlag{&cfg.Area}, "area", `area range in m2: "min-max", "min-" or "-max"`)
	flag.Var(rangeFlag{&cfg.Bedrooms}, "bedrooms", `bedrooms: "min-max", "min-", "-max" or an exact number`)
	flag.Var(rangeFlag{&cfg.Bathrooms}, "bathrooms", "bathrooms range, same format as -bedrooms")
	flag.Var(rangeFlag{&cfg.ParkingSpaces}, "parking", "parking spaces range, same format as -bedrooms")
	flag.Var(rangeFlag{&cfg.Suites}, "suites", "suites range, same format as -bedrooms")
	flag.IntVar(&cfg.PageSize, "page-size", 12, "items per request")
	flag.IntVar(&cfg.Workers, "workers", 4, "parallel workers")
	flag.DurationVar(&cfg.Delay, "delay", 300*time.Millisecond, "minimum interval between requests, shared by all workers")
	flag.IntVar(&cfg.Retries, "retries", 3, "retries per page on transient errors")
	flag.IntVar(&cfg.MaxPages, "max-pages", 0, "maximum number of pages (0 = until the end)")
	flag.StringVar(&cfg.Cookie, "cookie", os.Getenv("QA_COOKIE"), "Cookie header copied from your browser (or QA_COOKIE env var)")
	flag.Var(&headers, "header", `extra header "Name: value" (repeatable), e.g. x-ab-test`)
	flag.StringVar(&cfg.UserAgent, "user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36", "User-Agent header")
	flag.StringVar(&parsers, "parsers", "", "comma-separated HTML files named after a site (e.g. zapimoveis.html); parsed instead of crawling, ignoring filter flags")
	flag.StringVar(&cfg.Out, "out", "", "base output directory (default out; each run writes to a named subdirectory)")
	flag.Parse()
	flags := recordedFlags(flag.CommandLine)

	cfg.Headers = headers
	cfg.Site = strings.ToLower(strings.TrimSpace(cfg.Site))
	cfg.Context = strings.ToUpper(cfg.Context)
	cfg.Types = strings.Split(strings.ToUpper(types), ",")
	if cfg.PageSize < 1 || cfg.Workers < 1 {
		log.Fatal("-page-size and -workers must be at least 1")
	}

	// Determine which sites to crawl
	var sitesToCrawl []string
	if cfg.Site == "" || cfg.Site == "all" {
		sitesToCrawl = []string{"quintoandar", "zapimoveis"}
	} else {
		sitesToCrawl = strings.Split(cfg.Site, ",")
		for i, s := range sitesToCrawl {
			sitesToCrawl[i] = strings.TrimSpace(s)
		}
	}

	// Validate sites
	validSites := map[string]bool{"quintoandar": true, "zapimoveis": true}
	for _, site := range sitesToCrawl {
		if !validSites[site] {
			log.Fatalf("unsupported site %q (available: quintoandar, zapimoveis)", site)
		}
	}
	log.Printf("sites to crawl: %v", sitesToCrawl)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// Crawl all specified sites
	files, perr := parserFiles(parsers)
	if perr != nil {
		log.Fatal(perr)
	}
	var allCards []*unified.Card
	var totalAPICount int
	var crawlError error
	var anyLimited bool

	for siteIndex, site := range sitesToCrawl {
		if paths, ok := files[site]; ok {
			if parse, ok := htmlParsers[site]; ok {
				log.Printf("parsing %s from %d file(s)...", site, len(paths))
				parsed, perr := parseSiteFiles(parse, paths)
				if perr != nil {
					log.Printf("%s: fatal error: %v", site, perr)
					if crawlError == nil {
						crawlError = perr
					}
					continue
				}
				for _, card := range parsed {
					allCards = append(allCards, zapimoveisCardToUnified(card))
				}
				totalAPICount += len(parsed)
				continue
			}
			log.Printf("%s: no HTML parser available, crawling instead", site)
		}
		log.Printf("crawling %s...", site)

		var rawCards []listing.Card
		var total int
		var err error
		siteCfg := cfg
		siteCfg.BaseURL = siteBaseURL(site, cfg.BaseURL, siteIndex == 0)

		switch site {
		case "quintoandar":
			cfg.Site = "quintoandar"
			var c *quintoandar.Crawler
			if c, err = quintoandar.NewCrawler(adapter.InputToQuintoAndar(&siteCfg)); err == nil {
				rawCards, total, err = c.Crawl(ctx)
			}

			// Check if this site's crawl was limited
			if cfg.MaxPages > 0 && total > 0 && cfg.MaxPages < 1+(total-1)/cfg.PageSize {
				anyLimited = true
			}

			if err != nil && len(rawCards) == 0 {
				log.Printf("quintoandar: fatal error: %v", err)
				if crawlError == nil {
					crawlError = err
				}
				continue
			}
			if err != nil {
				log.Printf("quintoandar: warning: partial result: %v", err)
				if crawlError == nil {
					crawlError = err
				}
			}

			listingURL := quintoandar.ListingURL(cfg.Context)
			for _, card := range rawCards {
				unified := adapter.QuintoAndarCardToUnified(
					card.ID, "quintoandar", card.Page, card.Position, card.Source,
					listingURL, quintoandar.ImageURL,
				)
				if card.Origin != "" {
					unified.Extra["quintoandar_origin"] = card.Origin
				}
				allCards = append(allCards, unified)
			}
			totalAPICount += total

		case "zapimoveis":
			cfg.Site = "zapimoveis"
			var c *zapimoveis.Crawler
			if c, err = zapimoveis.NewCrawler(adapter.InputToZapimoveis(&siteCfg)); err == nil {
				rawCards, total, err = c.Crawl(ctx)
			}

			// Check if this site's crawl was limited
			if cfg.MaxPages > 0 && total > 0 && cfg.MaxPages < 1+(total-1)/cfg.PageSize {
				anyLimited = true
			}

			if err != nil && len(rawCards) == 0 {
				log.Printf("zapimoveis: fatal error: %v", err)
				if crawlError == nil {
					crawlError = err
				}
				continue
			}
			if err != nil {
				log.Printf("zapimoveis: warning: partial result: %v", err)
				if crawlError == nil {
					crawlError = err
				}
			}

			for _, card := range rawCards {
				allCards = append(allCards, zapimoveisCardToUnified(card))
			}
			totalAPICount += total
		}
	}

	if len(allCards) == 0 && crawlError != nil {
		log.Fatal(crawlError)
	}
	if len(allCards) == 0 {
		log.Fatal("no listings collected from any site")
	}

	outputBaseDir := cfg.Out
	if outputBaseDir == "" {
		outputBaseDir = "out"
	}
	outputName := fmt.Sprintf("%s_%s_%s", cfg.Slug, strings.ToLower(cfg.Context), time.Now().Format("20060102-150405"))
	outputDir := filepath.Join(outputBaseDir, outputName)
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		log.Fatal(err)
	}
	csvPath := filepath.Join(outputDir, outputName+".csv")
	f, ferr := os.Create(csvPath)
	if ferr != nil {
		log.Fatal(ferr)
	}
	if werr := export.WriteCSV(f, allCards); werr != nil {
		f.Close()
		log.Fatal(werr)
	}
	if cerr := f.Close(); cerr != nil {
		log.Fatal(cerr)
	}
	log.Printf("wrote %d listings to %s (API total: %d)", len(allCards), csvPath, totalAPICount)

	// Calculate metrics (with per-site breakdown if multiple sites)
	var metricData metrics.Report
	partialResult := crawlError != nil || anyLimited
	if len(sitesToCrawl) > 1 {
		metricData = metrics.CalculateBySite(allCards, cfg.Context, flags, totalAPICount, partialResult)
	} else {
		metricData = metrics.Calculate(allCards, cfg.Context, flags, totalAPICount, partialResult)
	}

	metricsPath := csvPath + ".metrics.json"
	mf, merr := os.Create(metricsPath)
	if merr != nil {
		log.Fatal(merr)
	}
	if merr = metrics.WriteJSON(mf, metricData); merr != nil {
		mf.Close()
		log.Fatal(merr)
	}
	if merr = mf.Close(); merr != nil {
		log.Fatal(merr)
	}
	log.Printf("wrote metrics to %s", metricsPath)
	reportPath := csvPath + ".metrics.html"
	rf, rerr := os.Create(reportPath)
	if rerr != nil {
		log.Fatal(rerr)
	}
	if rerr = report.WriteHTML(rf, metricData); rerr != nil {
		rf.Close()
		log.Fatal(rerr)
	}
	if rerr = rf.Close(); rerr != nil {
		log.Fatal(rerr)
	}
	log.Printf("wrote HTML report to %s", reportPath)
	if crawlError != nil {
		if errors.Is(crawlError, quintoandar.ErrPageLimit) {
			log.Print("the API only serves a limited window of results per search; split the search (-slug, -types) to cover the rest")
		}
		os.Exit(1)
	}
	if totalAPICount > 0 && len(allCards) != totalAPICount {
		log.Printf("note: collected %d of %d; the total drifts over time and partner (classified) listings may not be served by the endpoints", len(allCards), totalAPICount)
	}
}

func zapimoveisCardToUnified(card listing.Card) *unified.Card {
	u := &unified.Card{
		ID:       card.ID,
		Origin:   "zapimoveis",
		Page:     card.Page,
		Position: card.Position,
		Extra:    make(map[string]any),
	}

	if address, ok := card.Source["address"].(string); ok {
		u.Address = address
	}
	if neighbourhood, ok := card.Source["neighbourhood"].(string); ok {
		u.Neighbourhood = neighbourhood
	}
	if city, ok := card.Source["city"].(string); ok {
		u.City = city
	}
	if typ, ok := card.Source["type"].(string); ok {
		u.Type = typ
	}
	if image, ok := card.Source["coverImage"].(string); ok {
		u.CoverImage = image
	}
	if link, ok := card.Source["url"].(string); ok {
		u.ListingURL = link
	}
	extractField(card.Source, "bedrooms", &u.Bedrooms)
	extractField(card.Source, "bathrooms", &u.Bathrooms)
	extractField(card.Source, "suites", &u.Suites)
	extractField(card.Source, "parkingSpaces", &u.ParkingSpaces)
	extractField(card.Source, "salePrice", &u.SalePrice)
	extractField(card.Source, "rent", &u.Rent)
	extractField(card.Source, "totalCost", &u.TotalCost)

	if forSale, ok := card.Source["forSale"].(bool); ok {
		u.ForSale = forSale
	}
	if forRent, ok := card.Source["forRent"].(bool); ok {
		u.ForRent = forRent
	}

	for key, value := range card.Source {
		if !isStandardField(key) {
			u.Extra[key] = value
		}
	}
	return u
}

// htmlParsers lists the sites that can read a saved HTML page instead of crawling.
var htmlParsers = map[string]func(path string) ([]listing.Card, error){
	"zapimoveis": zapimoveis.ParseFile,
}

// parserFiles maps site names to the HTML files given in a comma-separated list.
// A path with an extension is a file named after the site (zapimoveis.html); a path
// without one is a folder named after the site whose .html files are all used.
func parserFiles(list string) (map[string][]string, error) {
	files := make(map[string][]string)
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		ext := filepath.Ext(p)
		name := strings.ToLower(strings.TrimSuffix(filepath.Base(filepath.Clean(p)), ext))
		if ext != "" {
			files[name] = append(files[name], p)
			continue
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil, fmt.Errorf("-parsers folder %q: %w", p, err)
		}
		found := 0
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".html") {
				files[name] = append(files[name], filepath.Join(p, e.Name()))
				found++
			}
		}
		if found == 0 {
			return nil, fmt.Errorf("-parsers folder %q has no .html files", p)
		}
	}
	return files, nil
}

// parseSiteFiles parses every file for a site; Page is the 1-based file index and
// listings repeated across files (same ID) are kept once.
func parseSiteFiles(parse func(string) ([]listing.Card, error), paths []string) ([]listing.Card, error) {
	var cards []listing.Card
	seen := map[string]bool{}
	for i, path := range paths {
		parsed, err := parse(path)
		if err != nil {
			return cards, fmt.Errorf("%s: %w", path, err)
		}
		for _, c := range parsed {
			if seen[c.ID] {
				continue
			}
			seen[c.ID] = true
			c.Page = i + 1
			c.Position = len(cards) + 1
			cards = append(cards, c)
		}
	}
	return cards, nil
}

// Helper functions for field extraction
func extractField(source map[string]any, key string, target **float64) {
	if val, ok := source[key]; ok {
		switch v := val.(type) {
		case float64:
			*target = &v
		case float32:
			fv := float64(v)
			*target = &fv
		case int:
			fv := float64(v)
			*target = &fv
		case int64:
			fv := float64(v)
			*target = &fv
		}
	}
}

func isStandardField(key string) bool {
	fields := map[string]bool{
		"id": true, "address": true, "neighbourhood": true, "city": true, "type": true,
		"area": true, "bedrooms": true, "bathrooms": true, "suites": true, "parkingSpaces": true,
		"salePrice": true, "rent": true, "totalCost": true, "forSale": true, "forRent": true,
		"regionName": true, "title": true, "description": true, "status": true, "coverImage": true, "url": true,
	}
	return fields[key]
}
