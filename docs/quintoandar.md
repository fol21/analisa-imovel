# QuintoAndar specifics

Everything this project knows about the QuintoAndar site. It was reverse engineered from browser HAR captures (kept in [`sample/`](../sample) only as reference material) and is implemented by the Go crawler. Back to the [README](../README.md).

## 1. Where the data comes from

| Source | What it holds | Used by the tool |
|---|---|---|
| Search page HTML (`GET /comprar/imovel/{slug}/apartamento`) | `__NEXT_DATA__` JSON with the first 24 cards, plus `search.visibleHouses` (`total`, `searchId`) | No (the list endpoint returns the same cards) |
| `POST apigw.prod.quintoandar.com.br/house-listing-search/v3/search/list` | Paginated cards (`hits.hits[]._source`), `hits.total.value`, `search_id` | Main source |
| `GET .../v2/search/coordinates` | Only ids and lat/lng of the matches | No |
| `GET .../v1/search/filters` | Filter schema | No |

## 2. Authentication

The listing calls are **anonymous**: no `Authorization` and no `Cookie` header. They only need:

- `Origin: https://www.quintoandar.com.br`
- `Content-Type: application/json`
- optionally `x-ab-test` (A/B bucket, not required)

The logged-in traffic in a HAR (`users/me`, Firebase, Firestore, custom lists, interest list) is unrelated. It must never be used, copied or committed. HAR files contain personal data and tokens, so treat them as secrets.

The tool still offers `-cookie` / `QA_COOKIE` and `-header "Name: value"` in case the site starts requiring them, and sends a browser-like `User-Agent` and `Accept-Language: pt-BR`.

## 3. Request

`POST /house-listing-search/v3/search/list`

```json
{
  "slug": "botafogo-rio-de-janeiro-rj-brasil",
  "topics": [],
  "fields": ["id", "salePrice", "..."],
  "sorting": { "criteria": "RELEVANCE", "order": "DESC" },
  "pagination": { "pageSize": 12, "offset": 0 },
  "context": { "deviceId": "...", "searchId": "...", "numPhotos": 12, "listShowing": true, "mapShowing": false, "isSSR": false },
  "filters": {
    "businessContext": "SALE",
    "houseSpecs": { "houseTypes": ["APARTMENT"] },
    "availability": "ANY", "occupancy": "ANY", "origin": "HYBRID", "blocklist": []
  },
  "locationDescriptions": [{ "description": "botafogo-rio-de-janeiro-rj-brasil" }]
}
```

Notes:

- `fields` lists the 44 card fields the web app asks for; the tool requests the same list.
- Filters seen in the HAR: `filters.priceRange[{costType:"SALE_PRICE", range:{min,max}}]` and `filters.houseSpecs.{area,bedrooms,bathrooms,parkingSpace,suites}.range{min,max}`. Open bounds are simply omitted. The `-price`, `-area`, `-bedrooms`, `-bathrooms`, `-parking` and `-suites` flags fill them. Only `SALE_PRICE` was observed; the RENT cost type (`TOTAL_COST`) is a guess, overridable with `-cost-type`.
- The browser sent offsets 0 and 11 (one item overlap) and put the ids already shown in `blocklist`. The tool sends an empty blocklist and deduplicates by id.
- `businessContext` is `SALE` (comprar) or `RENT` (alugar).

## 4. Response

```json
{
  "hits": {
    "total": { "value": 4627, "relation": "Eq", "transactional_value": 1825, "classified_value": 2793 },
    "hits": [{ "_id": "893...", "origin": "TRANSACTIONAL", "_source": { "id": 893, "salePrice": 0, "...": "..." } }]
  },
  "search_id": "...",
  "engine_timed_out": false
}
```

The total drifts between calls (4627 in the API vs 4653 in the page HTML of another moment).

## 5. Sequence diagrams

### 5.1 What the browser does (from the HAR)

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant W as www.quintoandar.com.br
    participant A as apigw.prod.quintoandar.com.br
    B->>W: GET /comprar/imovel/{slug}/apartamento
    W-->>B: HTML + __NEXT_DATA__ (24 cards, visibleHouses.total, searchId)
    par page boot calls (anonymous)
        B->>A: GET /house-listing-search/v1/search/filters
        A-->>B: filter schema
        B->>A: GET /house-listing-search/v2/search/coordinates?...
        A-->>B: matching ids + lat/lng (no card metadata)
    end
    Note over B,A: user scrolls, lazy load
    loop each scroll
        B->>A: POST /house-listing-search/v3/search/list {pagination{pageSize:12, offset}, filters{blocklist}}
        A-->>B: hits.hits[]._source, hits.total.value
    end
    Note over B,A: logged-in calls (users/me, Firebase, custom lists) are unrelated and never used
```

### 5.2 What the Go tool does

```mermaid
sequenceDiagram
    autonumber
    participant M as main (unified config, normalization, outputs)
    participant P as Job queue (offsets)
    participant Wk as Workers x N (sync.WaitGroup)
    participant R as Rate limiter (time.Ticker)
    participant A as apigw v3/search/list
    participant S as Results map (sync.Mutex, dedup by id)
    M->>A: POST list offset=0 (probe)
    A-->>M: hits + hits.total.value
    M->>S: store page 0
    M->>P: enqueue remaining offsets up to total / -max-pages
    par N workers
        loop until queue empty or fatal error
            Wk->>P: take offset
            Wk->>R: wait for tick
            Wk->>A: POST list {offset, pageSize}
            alt 200 with hits
                A-->>Wk: hits[]
                Wk->>S: Lock, add by id, Unlock
            else 429 / 5xx / engine_timed_out
                Wk->>Wk: jittered exponential backoff, retry
            else 401 / 403
                Wk->>M: cancel with ErrBlocked
            else empty page or "Pagination exceeds the maximum limit"
                Wk->>S: markEnd(offset): skip only later offsets
            end
        end
    end
    Wk-->>M: WaitGroup done
    M->>S: read all, sort by (page, position)
    M->>M: normalize _source into unified.Card
    M->>M: write Portuguese-header CSV and unified metrics
```

## 6. End of the list and the pagination cap

| Signal | Meaning |
|---|---|
| `hits.total.value` | Upper bound for offsets, planned from the first response |
| Empty `hits` or fewer than `pageSize` | Last page. Only later offsets are skipped; earlier in-flight pages are kept |
| `HTTP 400 Pagination exceeds the maximum limit` | **The API only serves about 1000 results per search** (observed at offset 996 with pageSize 12) |
| `engine_timed_out: true` | Page may be partial: retried, not treated as the end |

Consequences:

- A search with more than ~1000 results cannot be fully fetched. The tool writes what it collected, logs `collected N of M`, wraps `ErrPageLimit` and **exits with status 1**. Narrow the search (`-slug`, `-types`, `-context`) and merge the files.
- The total drifts and partner ("classified") listings may not be served by this endpoint, so a mismatch with the total is a warning, not a failure.

## 7. CSV output

- UTF-8 with BOM (opens correctly in Excel), written with `encoding/csv`.
- One row per listing, using the shared normalized property fields in a fixed order, followed by any unrecognized source fields alphabetically.
- Headers use friendly Portuguese names, such as `Área (m²)`, `Quartos` and `Preço de Venda (R$)`.
- Arrays are joined with `|` only when every item is a plain string without `|`, a number or a bool. Otherwise the exact JSON array is written, so nothing is lost.
- Image names become full URLs: `https://www.quintoandar.com.br/img/crop/landscape/540x360/<name>`.
- `listing_url` is `https://www.quintoandar.com.br/imovel/<id>/comprar` (SALE) or `/alugar` (RENT).
