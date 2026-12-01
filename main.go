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

func main() {
	var headers headerFlags
	cfg := input.Config{Site: "quintoandar", Logf: log.Printf}
	var types string
	flag.StringVar(&cfg.Site, "site", cfg.Site, "data source (currently: quintoandar)")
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
	if cfg.Site != "quintoandar" {
		log.Fatalf("unsupported site %q (currently only quintoandar is supported)", cfg.Site)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var (
		rawCards []listing.Card
		total    int
		err      error
	)
	var c *quintoandar.Crawler
	if c, err = quintoandar.NewCrawler(adapter.InputToQuintoAndar(&cfg)); err == nil {
		rawCards, total, err = c.Crawl(ctx)
	}
	if err != nil && len(rawCards) == 0 {
		log.Fatal(err)
	}
	if err != nil {
		log.Printf("warning: partial result, writing what was collected: %v", err)
	}

	cards := make([]*unified.Card, len(rawCards))
	listingURL := quintoandar.ListingURL(cfg.Context)
	for i, card := range rawCards {
		cards[i] = adapter.QuintoAndarCardToUnified(
			card.ID, cfg.Site, card.Page, card.Position, card.Source,
			listingURL, quintoandar.ImageURL,
		)
		if card.Origin != "" {
			cards[i].Extra["quintoandar_origin"] = card.Origin
		}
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
	if werr := export.WriteCSV(f, cards); werr != nil {
		f.Close()
		log.Fatal(werr)
	}
	if cerr := f.Close(); cerr != nil {
		log.Fatal(cerr)
	}
	log.Printf("wrote %d listings to %s (API total: %d)", len(cards), csvPath, total)
	limited := cfg.MaxPages > 0 && total > 0 && cfg.MaxPages < 1+(total-1)/cfg.PageSize
	metricData := metrics.Calculate(cards, cfg.Context, flags, total, err != nil || limited)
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
