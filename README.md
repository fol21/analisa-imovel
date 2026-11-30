# analisa-aluguel

Extracts every metadata field of the real-estate listings (apartments, houses) of a [QuintoAndar](https://www.quintoandar.com.br) search and writes them to a CSV file. This README is the project's constitution: what it is for, the rules it follows and how to run it. Site details live in [docs/quintoandar.md](docs/quintoandar.md).

## Overview

- Input: a search (default: apartments for sale in Botafogo, Rio de Janeiro), fetched live from the API.
- Output: one CSV row per listing with all card metadata, in [`out/`](out).
- Origin: the API was reverse engineered once from HAR captures of the listing page (including lazy loaded cards). The page calls an anonymous paginated endpoint (`v3/search/list`), which the tool calls directly and in parallel.

## Principles (constitution)

1. **Standard library only.** No third-party modules.
2. **Concurrency with `sync`.** A bounded worker pool (`sync.WaitGroup`), a `sync.Mutex`-guarded results map that deduplicates by id, and one shared rate limiter.
3. **Lossless output.** No metadata is dropped; nested or ambiguous values are written as JSON.
4. **Honest results.** Partial results are written but reported with a non-zero exit code. Interrupts and the API's result cap are never reported as success.
5. **Polite and safe.** Rate limited, retried with jittered backoff, stops on 401/403. No credentials are required or stored.
6. **No secrets or personal data in the repo.** HAR files contain tokens and personal data; keep them in [`sample/`](sample) only and never copy their contents into code or docs.
7. **Generated files are unversioned.** Everything in `out/` is git-ignored.
8. **Tests are offline.** They use `httptest` fakes and never hit the real site.

## Layout

```
main.go                  CLI entry point (flags, wiring)
src/listing/             generic Card model and CSV writer (no site knowledge)
src/quintoandar/         API client and parallel crawler
sample/                  HAR captures used only to reverse engineer the API (sensitive)
out/                     generated CSVs (git-ignored)
docs/quintoandar.md      QuintoAndar API, diagrams, field mapping, CSV format
```

## Run

Requires Go 1.22+.

```powershell
# live crawl (default: SALE, APARTMENT, Botafogo) -> out/botafogo-rio-de-janeiro-rj-brasil_sale_20260130-153045.csv
go run . 

# rentals in another area
go run . -context RENT -slug copacabana-rio-de-janeiro-rj-brasil -out out/copacabana.csv

```

Flags:

| Flag | Default | Description |
|---|---|---|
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
| `-out` | `out/<slug>_<context>_<yyyymmdd-hhmmss>.csv` | Output file (folder is created) |

Exit status is 1 when the result is partial (for example the API cap of about 1000 results per search, an interrupt, or a failed page). The partial CSV is still written. See [the cap](docs/quintoandar.md#6-end-of-the-list-and-the-pagination-cap).

## Test

```powershell
go vet ./...
go test ./...
```

`go test -race` needs cgo. On machines with an application-control policy blocking temporary executables, build the test binary to a file and run it: `go test -c -o qa.test.exe ./src/quintoandar` then `.\qa.test.exe '-test.v'`.

## More

- [QuintoAndar specifics: endpoints, auth, diagrams, mapping, CSV](docs/quintoandar.md)
