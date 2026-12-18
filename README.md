# analisa-aluguel

Extracts every metadata field of real-estate listings (apartments, houses) from multiple property platforms including [QuintoAndar](https://www.quintoandar.com.br) and [Zapimoveis](https://www.zapimoveis.com.br), and writes a CSV file, a metrics JSON, and an HTML report with per-site and consolidated analytics. This README is the project's constitution: what it is for, the rules it follows and how to run it. Site details live in [docs/quintoandar.md](docs/quintoandar.md) and [docs/zapimoveis.md](docs/zapimoveis.md).

## Overview

- Input: a search (default: apartments for sale in Botafogo, Rio de Janeiro), fetched live from multiple platforms.
- Output: one CSV row per listing with all card metadata, plus companion metrics JSON and HTML report files with per-site metrics and consolidated totals, in [`out/`](out).
- Sources: APIs were reverse engineered from HAR captures of listing pages. QuintoAndar calls `v3/search/list`; Zapimoveis calls `v4/listings`. Both are anonymous paginated endpoints that the tool calls directly and in parallel.
- Multi-site crawling: By default, the tool crawls all configured sites. Use `-site` to select specific sites or run individual crawls.



## Layout

```
main.go                  CLI entry point (flags, wiring)
src/input/                unified CLI input configuration
src/unified/              normalized listing model shared by outputs
src/adapter/              site-to-unified conversion
src/export/               unified CSV writer with Portuguese headers
src/listing/               raw crawler result model and legacy CSV writer
src/metrics/               metrics over unified listings and JSON writer
src/report/                grayscale HTML report from the metrics with per-site breakdown
src/quintoandar/         QuintoAndar API client and parallel crawler
src/zapimoveis/          Zapimoveis API client and parallel crawler
sample/                  HAR captures used only to reverse engineer the APIs (sensitive)
out/                     generated CSVs and metrics (git-ignored)
docs/quintoandar.md      QuintoAndar API, diagrams, field mapping, CSV format
docs/zapimoveis.md       Zapimoveis API, field mapping, limitations
```

## Run

Requires Go 1.22+.

```powershell
# live crawl (default: SALE, APARTMENT, Botafogo, all sites) -> crawls both QuintoAndar and Zapimoveis
go run . 

# single site crawl
go run . -site quintoandar

# rentals in another area, specific site
go run . -context RENT -slug copacabana-rio-de-janeiro-rj-brasil -site zapimoveis -out out

```

Flags:

| Flag | Default | Description |
|---|---|---|
| `-site` | `quintoandar,zapimoveis` | Data source(s): `quintoandar`, `zapimoveis`, or comma-separated list; crawls all if not specified |
| `-base` | site-specific | API base URL override for the first selected site |
| `-slug` | `botafogo-rio-de-janeiro-rj-brasil` | Location slug from the search page URL |
| `-context` | `SALE` | `SALE` (comprar) or `RENT` (alugar) |
| `-types` | `APARTMENT` | Comma-separated house types |
| `-price` | none | Price in BRL: `min-max`, `min-` or `-max` (sale price; total cost for `RENT`) |
| `-cost-type` | auto | Price filter key: `SALE_PRICE` for SALE, `TOTAL_COST` for RENT (RENT value is unverified, override here) |
| `-area` | none | Area in m²: `min-max`, `min-` or `-max` |
| `-bedrooms`, `-bathrooms`, `-parking`, `-suites` | none | Counts: `min-max`, `min-`, `-max` or an exact number |
| `-page-size` | `12` | Items per request |
| `-workers` | `4` | Parallel workers |
| `-delay` | `300ms` | Minimum interval between requests (shared) |
| `-retries` | `3` | Retries per page on transient errors |
| `-max-pages` | `0` | Page limit (0 = until the end) |
| `-parsers` | | Comma-separated saved HTML files named after a site (e.g. `zapimoveis.html`). A matching site is parsed from the file instead of crawled; filter flags are ignored for it. Only `zapimoveis` has a parser; other sites still crawl |
| `-cookie` / `QA_COOKIE` | empty | Optional Cookie header |
| `-header` | none | Extra header `"Name: value"`, repeatable |
| `-user-agent` | Chrome-like | User-Agent header |
| `-out` | `out` | Base output directory; each run creates a `<slug>_<context>_<yyyymmdd-hhmmss>/` subdirectory |

Exit status is 1 when the result is partial (for example the API cap of about 1000 results per search, an interrupt, or a failed page). The partial CSV, JSON, and HTML report are still written. See [the cap](docs/quintoandar.md#6-end-of-the-list-and-the-pagination-cap) and [Zapimoveis limitations](docs/zapimoveis.md#7-limitations-and-notes).

Each run's CSV and companion metrics files are grouped in `-out/<slug>_<context>_<yyyymmdd-hhmmss>/`. The CSV keeps that same name; its JSON and HTML reports use the `.metrics.json` and `.metrics.html` suffixes.

## Metrics

The companion file is named `<CSV path>.metrics.json`. It contains the parsed CLI flag values (including defaults; `-out` is empty when the default output directory is used), the collected count per site (if multi-site), API total per site, `partial` status, and per-site or consolidated averages and price percentiles. When multiple sites are crawled, the report shows consolidated totals across all sites, plus per-site breakdown. Cookie and extra-header values are redacted; URL user info, query and fragment are removed from `-base`.

Metrics are calculated from the normalized listing model. The averages cover `area`, `bedrooms`, `bathrooms`, `suites`, and `parkingSpaces`. Price metrics include the arithmetic mean and percentiles (p99, p95, p90, p50), using `salePrice` for SALE and `totalCost` for RENT; percentiles use linear interpolation at index `p * (n - 1)` in ascending order. The `cheapest` field contains up to 10 listings ordered by price, from lowest to highest, with identity, location, characteristics and listing URL. The ranking is available both for consolidated metrics and in each `per_site` report. Missing and non-finite prices are excluded. A metric without samples is `null`.

**Per-site metrics**: When crawling multiple sites, the JSON includes a `perSite` field with metrics for each site. The HTML report shows consolidated metrics first (combining all sites), then per-site sections below.

The companion `<CSV path>.metrics.html` presents metrics as a self-contained grayscale report in Portuguese. It shows prices in reais, percentile levels as percentages, units, sample counts, search filters, and whether the result is partial. For multi-site crawls, it displays consolidated metrics with a per-site breakdown section. Missing values are shown as unavailable. Both files are generated from the same metrics data.

The CSV uses a normalized set of property fields and friendly Portuguese headers (for example, `Área (m²)`, `Quartos` and `Preço de Venda (R$)`). Source-specific fields not represented by the unified model are retained as additional columns.

Metrics are also written for partial results and marked `partial: true` when a crawl fails after collecting listings or `-max-pages` limits the search. An API total can drift, so a mismatch alone is not treated as a failed crawl. A crawl that fails before collecting any listings produces no output.

## Multi-site crawling

By default, the tool crawls both QuintoAndar and Zapimoveis and produces consolidated metrics:

```powershell
# crawls both QuintoAndar and Zapimoveis, generates combined metrics
go run . -slug botafogo-rio-de-janeiro-rj-brasil

# crawls only Zapimoveis
go run . -site zapimoveis

# crawls only QuintoAndar
go run . -site quintoandar

# crawls both (same as default)
go run . -site quintoandar,zapimoveis
```

The HTML report and JSON metrics include per-site breakdowns and consolidated totals. Sites run sequentially in the selected order. A failure in one site does not prevent the others from running; collected results are saved as partial and the command exits with status 1.

## Parser mode (saved HTML instead of crawling)

Instead of crawling a site, you can parse a results page saved from your browser (filters already applied there). Pass `-parsers` with a comma-separated list of HTML file paths. The file name without its extension must be the site name, e.g. `zapimoveis.html`.

```powershell
# parse only the saved Zapimoveis page
go run . -site zapimoveis -parsers samples\zapimoveis.html

# parse every .html file in a folder named after the site
go run . -site zapimoveis -parsers .\zapimoveis
# Zapimoveis from the saved page, QuintoAndar crawled as usual
go run . -site quintoandar,zapimoveis -parsers samples\zapimoveis.html -context SALE
```

Rules:

- Before a site runs, the tool looks for a file named after it. If one is given and the site has a parser, the file is parsed and the crawler is skipped; otherwise the site is crawled normally (a note is logged when a file has no parser).
- A path without an extension is treated as a folder, whose name must be the site name (e.g. `.\zapimoveis` with `page1.html`, `page2.html`). Every `.html` file inside is parsed, in name order, and listings repeated across files are kept once. A missing folder or one without `.html` files is an error.
- The page is assumed to be already filtered: `-price`, `-bedrooms`, `-slug`, `-max-pages` and the other filter/crawl flags have no effect on a parsed site. `-slug` and `-context` still name the output directory and feed the metrics.
- Each listing is marked for sale or rent from its own card, and the CSV, metrics JSON and HTML report are generated as usual. Fields missing from the HTML (e.g. suites) are left empty; condo, IPTU, tag and url are added as extra columns.
- Currently only `zapimoveis` has a parser (`src/zapimoveis/parser.go`).

## Test

```powershell
go vet ./...
go test ./...
```

All Go source packages, including the CLI, must maintain aggregate statement coverage above 80%. The coverage workflow enforces this threshold on pushes and pull requests. To check it locally with `awk` available:

```sh
go test -coverpkg=./... -coverprofile=coverage.out ./...
awk -f scripts/check-coverage.awk coverage.out
```

`go test -race` needs cgo. On machines with an application-control policy blocking temporary executables, build the test binary to a file and run it: `go test -c -o qa.test.exe ./src/quintoandar` then `.\qa.test.exe '-test.v'`.

## More

- [QuintoAndar specifics: endpoints, auth, diagrams, mapping, CSV](docs/quintoandar.md)
- [Zapimoveis specifics: endpoints, field mapping, limitations](docs/zapimoveis.md)


## Principles (constitution)

1. **Standard library only.** No third-party modules.
2. **Concurrency with `sync`.** A bounded worker pool (`sync.WaitGroup`), a `sync.Mutex`-guarded results map that deduplicates by id, and one shared rate limiter.
3. **Lossless output.** No metadata is dropped; nested or ambiguous values are written as JSON.
4. **Honest results.** Partial results are written but reported with a non-zero exit code. Interrupts and the API's result cap are never reported as success.
5. **Polite and safe.** Rate limited, retried with jittered backoff, stops on 401/403. No credentials are required or stored.
6. **No secrets or personal data in the repo.** HAR files contain tokens and personal data; keep them in [`sample/`](sample) only and never copy their contents into code or docs.
7. **Generated files are unversioned.** Everything in `out/` is git-ignored.
8. **Tests are offline.** They use `httptest` fakes and never hit the real site.