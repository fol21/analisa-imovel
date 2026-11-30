// Command analisa-aluguel downloads the listings of a QuintoAndar search and writes them to a CSV.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"analisa-aluguel/src/listing"
	"analisa-aluguel/src/quintoandar"
)

type headerFlags []string

func (h *headerFlags) String() string     { return strings.Join(*h, "; ") }
func (h *headerFlags) Set(v string) error { *h = append(*h, v); return nil }

type rangeFlag struct{ r *quintoandar.Range }

func (f rangeFlag) String() string { return "" }
func (f rangeFlag) Set(v string) (err error) {
	*f.r, err = quintoandar.ParseRange(v)
	return err
}

func main() {
	var headers headerFlags
	cfg := quintoandar.Config{Logf: log.Printf}
	var types, out string
	flag.StringVar(&cfg.BaseURL, "base", "https://apigw.prod.quintoandar.com.br", "API base URL")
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
	flag.StringVar(&out, "out", "", "output CSV file (default out/<slug>_<context>_<timestamp>.csv; the folder is created if needed)")
	flag.Parse()

	cfg.Headers = headers
	cfg.Context = strings.ToUpper(cfg.Context)
	cfg.Types = strings.Split(strings.ToUpper(types), ",")
	if cfg.PageSize < 1 || cfg.Workers < 1 {
		log.Fatal("-page-size and -workers must be at least 1")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var (
		cards []listing.Card
		total int
		err   error
	)
	var c *quintoandar.Crawler
	if c, err = quintoandar.NewCrawler(cfg); err == nil {
		cards, total, err = c.Crawl(ctx)
	}
	if err != nil && len(cards) == 0 {
		log.Fatal(err)
	}
	if err != nil {
		log.Printf("warning: partial result, writing what was collected: %v", err)
	}

	if out == "" {
		name := fmt.Sprintf("%s_%s_%s.csv", cfg.Slug, strings.ToLower(cfg.Context), time.Now().Format("20060102-150405"))
		out = filepath.Join("out", name)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		log.Fatal(err)
	}
	f, ferr := os.Create(out)
	if ferr != nil {
		log.Fatal(ferr)
	}
	opt := listing.Options{ListingURL: quintoandar.ListingURL(cfg.Context), ImageURL: quintoandar.ImageURL}
	if werr := listing.WriteCSV(f, cards, opt); werr != nil {
		f.Close()
		log.Fatal(werr)
	}
	if cerr := f.Close(); cerr != nil {
		log.Fatal(cerr)
	}
	log.Printf("wrote %d listings to %s (API total: %d)", len(cards), out, total)
	if err != nil {
		if errors.Is(err, quintoandar.ErrPageLimit) {
			log.Print("the API only serves a limited window of results per search; split the search (-slug, -types) to cover the rest")
		}
		os.Exit(1)
	}
	if total > 0 && len(cards) != total {
		log.Printf("note: collected %d of %d; the total drifts over time and partner (classified) listings may not be served by this endpoint", len(cards), total)
	}
}
