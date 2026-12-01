# analisa-aluguel

Extracts every metadata field of the real-estate listings (apartments, houses) of a [QuintoAndar](https://www.quintoandar.com.br) search and writes a CSV file, a metrics JSON, and an HTML report. This README is the project's constitution: what it is for, the rules it follows and how to run it. Site details live in [docs/quintoandar.md](docs/quintoandar.md).

## Overview

- Input: a search (default: apartments for sale in Botafogo, Rio de Janeiro), fetched live from the API.
- Output: one CSV row per listing with all card metadata, plus companion metrics JSON and HTML report files, in [`out/`](out).
- Origin: the API was reverse engineered once from HAR captures of the listing page (including lazy loaded cards). The page calls an anonymous paginated endpoint (`v3/search/list`), which the tool calls directly and in parallel.



## Layout

```
main.go                  CLI entry point (flags, wiring)
src/input/                unified CLI input configuration
src/unified/              normalized listing model shared by outputs
src/adapter/              QuintoAndar-to-unified conversion
src/export/               unified CSV writer with Portuguese headers
src/listing/               raw crawler result model and legacy CSV writer
src/metrics/               metrics over unified listings and JSON writer
src/report/                grayscale HTML report from the metrics
src/quintoandar/         API client and parallel crawler
sample/                  HAR captures used only to reverse engineer the API (sensitive)
out/                     generated CSVs and metrics (git-ignored)
docs/quintoandar.md      QuintoAndar API, diagrams, field mapping, CSV format
```

## Run

Requires Go 1.22+.

```powershell
# live crawl (default: SALE, APARTMENT, Botafogo) -> out/botafogo-rio-de-janeiro-rj-brasil_sale_20260130-153045/botafogo-rio-de-janeiro-rj-brasil_sale_20260130-153045.csv
go run . 

# rentals in another area
go run . -context RENT -slug copacabana-rio-de-janeiro-rj-brasil -out out

```

Flags:

| Flag | Default | Description |
|---|---|---|
| `-site` | `quintoandar` | Data source (currently only `quintoandar` is supported) |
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
| `-cookie` / `QA_COOKIE` | empty | Optional Cookie header |
| `-header` | none | Extra header `"Name: value"`, repeatable |
| `-user-agent` | Chrome-like | User-Agent header |
| `-out` | `out` | Base output directory; each run creates a `<slug>_<context>_<yyyymmdd-hhmmss>/` subdirectory |

Exit status is 1 when the result is partial (for example the API cap of about 1000 results per search, an interrupt, or a failed page). The partial CSV, JSON, and HTML report are still written. See [the cap](docs/quintoandar.md#6-end-of-the-list-and-the-pagination-cap).

Each run's CSV and companion metrics files are grouped in `-out/<slug>_<context>_<yyyymmdd-hhmmss>/`. The CSV keeps that same name; its JSON and HTML reports use the `.metrics.json` and `.metrics.html` suffixes.

## Metrics

The companion file is named `<CSV path>.metrics.json`. It contains the parsed CLI flag values (including defaults; `-out` is empty when the default output directory is used), the collected count, API total, `partial` status, averages, and price percentiles. Cookie and extra-header values are redacted; URL user info, query and fragment are removed from `-base`.

Metrics are calculated from the normalized listing model. The averages cover `area`, `bedrooms`, `bathrooms`, `suites`, and `parkingSpaces`. Price metrics include the arithmetic mean and percentiles (p99, p95, p90, p50), using `salePrice` for SALE and `totalCost` for RENT; percentiles use linear interpolation at index `p * (n - 1)` in ascending order. Each metric includes its numeric sample count; missing and non-finite values are excluded, while zero is included. A metric without samples is `null`.

The companion `<CSV path>.metrics.html` presents the same metrics as a self-contained grayscale report in Portuguese. It shows prices in reais, percentile levels as percentages, units, sample counts, search filters, and whether the result is partial. Missing values are shown as unavailable. Both files are generated from the same metrics data.

The CSV uses a normalized set of property fields and friendly Portuguese headers (for example, `Área (m²)`, `Quartos` and `Preço de Venda (R$)`). Source-specific fields not represented by the unified model are retained as additional columns.

Metrics are also written for partial results and marked `partial: true` when a crawl fails after collecting listings or `-max-pages` limits the search. An API total can drift, so a mismatch alone is not treated as a failed crawl. A crawl that fails before collecting any listings produces no output.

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


## Principles (constitution)

1. **Standard library only.** No third-party modules.
2. **Concurrency with `sync`.** A bounded worker pool (`sync.WaitGroup`), a `sync.Mutex`-guarded results map that deduplicates by id, and one shared rate limiter.
3. **Lossless output.** No metadata is dropped; nested or ambiguous values are written as JSON.
4. **Honest results.** Partial results are written but reported with a non-zero exit code. Interrupts and the API's result cap are never reported as success.
5. **Polite and safe.** Rate limited, retried with jittered backoff, stops on 401/403. No credentials are required or stored.
6. **No secrets or personal data in the repo.** HAR files contain tokens and personal data; keep them in [`sample/`](sample) only and never copy their contents into code or docs.
7. **Generated files are unversioned.** Everything in `out/` is git-ignored.
8. **Tests are offline.** They use `httptest` fakes and never hit the real site.