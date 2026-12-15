# Zapimoveis specifics

Everything this project knows about the Zapimoveis site. It was reverse engineered from browser HAR captures (kept in [`sample/`](../sample) only as reference material) and is implemented by the Go crawler. Back to the [README](../README.md).

## 1. Where the data comes from

| Source | What it holds | Used by the tool |
|---|---|---|
| Search page HTML (`GET /imovel/{slug}`) | JavaScript React state | No (the API endpoint returns structured data) |
| `GET glue-api.zapimoveis.com.br/v4/locations` | Matching locations, address identifiers and coordinates | Resolves the input slug |
| `GET glue-api.zapimoveis.com.br/v4/listings` | Paginated listings and `totalCount` | Main source |

## 2. Authentication

The captured listing calls contain no `Authorization` or `Cookie` header. They include browser-like headers, an `Origin` and an `x-domain` header.

The tool offers `-cookie` / `QA_COOKIE` and `-header "Name: value"` in case the site starts requiring them.

## 3. Request

`GET /v4/listings` uses query parameters, including `business`, location fields, `page`, `size`, `from` and an `includeFields` selector.

Notes:

- **Pagination**: `page` is 1-based; `from` is a zero-based offset and `size` is the page size.
- **Filters**: Query parameters include `usableAreasMin` and `usableAreasMax` for area.
- **Fields**: `includeFields` selects listing fields and `search.totalCount`.
- **Business Context**: `SALE` (comprar) or `RENT` (alugar).
- **Slug mapping**: The crawler looks up the slug in `/v4/locations`, matches the neighborhood, city and state, and uses the returned address ID, zone and coordinates. An unknown, ambiguous or incomplete location fails explicitly instead of searching a different location.

## 4. Response

The captured response is JSON:

```json
{
  "search": {
    "totalCount": 1,
    "result": {
      "listings": [{
        "listing": {
          "id": "123456",
          "bedrooms": [2],
          "usableAreas": ["85"],
          "pricingInfos": [{"price": "850000", "businessType": "SALE"}]
        },
        "medias": []
      }]
    }
  }
}
```

**Key differences from QuintoAndar:**

- **Encoding**: The capture contains plain JSON; the decoder also accepts base64-encoded JSON.
- **Price field**: `pricingInfos` contains numeric or string prices and their business type.
- **Numeric arrays**: Bedroom and area fields are arrays; area values may be strings or numbers. The crawler uses the first value.
- **Field names**: Different naming convention (`address.neighborhood` vs QuintoAndar's `neighborhood`).

## 5. Crawling strategy

The zapimoveis crawler:

1. **Builds the request** with filters and field selectors based on the input configuration (slug, context, types, price, area, bedrooms, bathrooms, parking, suites).
2. **Makes paginated requests** using a worker pool with configurable parallelism, rate limiting, and retry logic.
3. **Parses JSON** responses.
4. **Normalizes to the unified Card format** for consistent output with other sources:
   - `pricingInfos.price` → `salePrice` (SALE) or `rent` (RENT)
   - `bedrooms` / `bathrooms` / `suites` / `parkingSpaces` arrays → extract first value
   - `address` fields → `neighborhood`, `city`, `state`
5. **Stops** on 401/403 (blocked). On HTTP 429, pauses new requests from all workers for at least 60 seconds or the longer `Retry-After` delay, then retries up to `-retries`. Requests already in flight may complete. Failed pages are reported as partial results; `-max-pages` limits the crawl.

## 6. Comparison with QuintoAndar

| Feature | QuintoAndar | Zapimoveis |
|---|---|---|
| Endpoint | `v3/search/list` | `v4/listings` |
| Pagination | Offset-based (`offset`) | Offset-based (`from`) |
| Response encoding | JSON (plain) | JSON (plain in the capture) |
| Price field | `salePrice` (SALE) / `totalCost` (RENT) | `pricingInfos` |
| Numeric ranges | Structured integers | Arrays of numbers or numeric strings |
| Filter format | Nested objects | Query parameters |
| Rate limiting | Required for reliability | Required for reliability |

## 7. Limitations and notes

- **Result cap**: Like most real-estate APIs, zapimoveis may limit results to ~1000-1500 listings per search. The `-max-pages` flag allows early stopping for testing.
- **Data freshness**: Listings update at different rates; the tool captures a snapshot at crawl time.
- **Accuracy of ranges**: Only the first value of each numeric array is used.
- **No authentication required**: Zapimoveis does not require cookies or authentication headers for the public listing API, making it accessible and simple to crawl.

## 8. URL structure for location slugs

Use a slug such as `botafogo-rio-de-janeiro-rj-brasil` or `botafogo-campinas-sp-brasil`. The crawler resolves it against Zapimoveis location search before requesting listings. The capture demonstrates neighborhood searches; actual availability depends on the location API.
