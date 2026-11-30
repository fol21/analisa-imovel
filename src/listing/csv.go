// Package listing holds the site-independent listing model and its CSV export.
package listing

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Card is one listing as returned by the source, plus crawl metadata.
type Card struct {
	ID       string
	Origin   string
	Page     int
	Position int
	Source   map[string]any
}

// Options lets the data source supply site-specific link building.
type Options struct {
	ListingURL func(id string) string
	ImageURL   func(name string) string
}

// preferred column order; any other key found in the payload is appended alphabetically.
var preferredColumns = []string{
	"id", "origin", "type", "address", "regionName", "neighbourhood", "city",
	"salePrice", "rent", "totalCost", "iptuPlusCondominium", "area",
	"bedrooms", "suites", "bathrooms", "parkingSpaces", "isFurnished",
	"forSale", "forRent", "isPrimaryMarket", "yield", "yieldStrategy", "visitStatus",
	"activeSpecialConditions", "listingTags", "categories", "installations", "amenities",
	"developmentId", "developmentName", "constructionStatus", "forecastDeliveryDate",
	"minPrice", "maxPrice", "minArea", "maxArea", "minBedrooms", "maxBedrooms",
	"minParkingSpaces", "maxParkingSpaces",
	"shortSaleDescription", "shortRentDescription",
	"coverImage", "imageList", "imageCaptionList",
}

var metaColumns = []string{"listing_url", "page", "position"}

// Scalar renders a JSON value as a CSV cell. Arrays are pipe-joined only when that round-trips;
// otherwise (items containing "|", nulls, nested values) the exact JSON array is kept.
func Scalar(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			switch s := e.(type) {
			case string:
				if strings.Contains(s, "|") {
					b, _ := json.Marshal(x)
					return string(b)
				}
				parts[i] = s
			case bool, float64:
				parts[i] = Scalar(s)
			default:
				b, _ := json.Marshal(x)
				return string(b)
			}
		}
		return strings.Join(parts, "|")
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func identity(s string) string { return s }

func row(c Card, opt Options) map[string]string {
	listingURL := opt.ListingURL
	if listingURL == nil {
		listingURL = func(string) string { return "" }
	}
	imageURL := opt.ImageURL
	if imageURL == nil {
		imageURL = identity
	}
	r := map[string]string{
		"id":          c.ID,
		"origin":      c.Origin,
		"listing_url": listingURL(c.ID),
		"page":        strconv.Itoa(c.Page),
		"position":    strconv.Itoa(c.Position),
	}
	for k, v := range c.Source {
		switch k {
		case "id":
			continue
		case "coverImage":
			r[k] = imageURL(Scalar(v))
		case "imageList":
			if list, ok := v.([]any); ok {
				urls := make([]any, len(list))
				for i, e := range list {
					urls[i] = imageURL(Scalar(e))
				}
				v = urls
			}
			r[k] = Scalar(v)
		default:
			r[k] = Scalar(v)
		}
	}
	return r
}

// WriteCSV writes the cards with a UTF-8 BOM so spreadsheet apps read accents correctly.
func WriteCSV(w io.Writer, cards []Card, opt Options) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, c := range metaColumns {
		known[c] = true
	}
	for _, c := range preferredColumns {
		known[c] = true
	}
	rows := make([]map[string]string, len(cards))
	var extra []string
	seen := map[string]bool{}
	for i, c := range cards {
		rows[i] = row(c, opt)
		for k := range rows[i] {
			if !known[k] && !seen[k] {
				seen[k] = true
				extra = append(extra, k)
			}
		}
	}
	sort.Strings(extra)
	header := append(append(append([]string{}, preferredColumns...), extra...), metaColumns...)

	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, r := range rows {
		rec := make([]string, len(header))
		for i, h := range header {
			rec[i] = r[h]
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// IDString renders a JSON id (string or number) as text.
func IDString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}
