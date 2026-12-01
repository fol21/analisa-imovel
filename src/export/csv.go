// Package export provides standardized CSV export for unified listings.
package export

import (
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"strings"

	"analisa-aluguel/src/listing"
	"analisa-aluguel/src/localization"
	"analisa-aluguel/src/unified"
)

// PreferredColumns defines the standard column order for CSV output.
// Maintains consistency across all data sources.
var PreferredColumns = []string{
	// Identity
	"id", "origin", "listing_url",
	// Location
	"address", "neighbourhood", "region_name", "city",
	// Core
	"type", "area", "bedrooms", "bathrooms", "suites", "parking_spaces", "is_furnished",
	// Pricing
	"sale_price", "rent", "total_cost", "iptu_plus_condominium", "yield", "yield_strategy",
	// Market
	"for_sale", "for_rent", "is_primary_market", "active_special_conditions", "visit_status",
	// Development
	"development_id", "development_name", "construction_status", "forecast_delivery_date",
	// Ranges
	"min_price", "max_price", "min_area", "max_area",
	"min_bedrooms", "max_bedrooms", "min_parking_spaces", "max_parking_spaces",
	// Content
	"listing_tags", "categories", "installations", "amenities",
	"short_sale_description", "short_rent_description",
	// Media
	"cover_image", "image_list", "image_caption_list",
	// Meta
	"page", "position",
}

// CardToRow converts a unified Card to a map of field names to CSV values.
func CardToRow(c *unified.Card) map[string]string {
	row := map[string]string{
		"id":                        c.ID,
		"origin":                    c.Origin,
		"listing_url":               c.ListingURL,
		"address":                   c.Address,
		"neighbourhood":             c.Neighbourhood,
		"region_name":               c.RegionName,
		"city":                      c.City,
		"type":                      c.Type,
		"area":                      formatFloat(c.Area),
		"bedrooms":                  formatFloat(c.Bedrooms),
		"bathrooms":                 formatFloat(c.Bathrooms),
		"suites":                    formatFloat(c.Suites),
		"parking_spaces":            formatFloat(c.ParkingSpaces),
		"is_furnished":              formatBool(c.IsFurnished),
		"sale_price":                formatFloat(c.SalePrice),
		"rent":                      formatFloat(c.Rent),
		"total_cost":                formatFloat(c.TotalCost),
		"iptu_plus_condominium":     formatFloat(c.IPTUPlusCondominium),
		"yield":                     formatFloat(c.Yield),
		"yield_strategy":            c.YieldStrategy,
		"for_sale":                  formatBool(c.ForSale),
		"for_rent":                  formatBool(c.ForRent),
		"is_primary_market":         formatBool(c.IsPrimaryMarket),
		"active_special_conditions": formatBool(c.ActiveSpecialConditions),
		"visit_status":              c.VisitStatus,
		"development_id":            c.DevelopmentID,
		"development_name":          c.DevelopmentName,
		"construction_status":       c.ConstructionStatus,
		"forecast_delivery_date":    c.ForecastDeliveryDate,
		"min_price":                 formatFloat(c.MinPrice),
		"max_price":                 formatFloat(c.MaxPrice),
		"min_area":                  formatFloat(c.MinArea),
		"max_area":                  formatFloat(c.MaxArea),
		"min_bedrooms":              formatFloat(c.MinBedrooms),
		"max_bedrooms":              formatFloat(c.MaxBedrooms),
		"min_parking_spaces":        formatFloat(c.MinParkingSpaces),
		"max_parking_spaces":        formatFloat(c.MaxParkingSpaces),
		"listing_tags":              formatStringList(c.ListingTags),
		"categories":                formatStringList(c.Categories),
		"installations":             formatStringList(c.Installations),
		"amenities":                 formatStringList(c.Amenities),
		"short_sale_description":    c.ShortSaleDescription,
		"short_rent_description":    c.ShortRentDescription,
		"cover_image":               c.CoverImage,
		"image_list":                formatStringList(c.ImageList),
		"image_caption_list":        formatStringList(c.ImageCaptionList),
		"page":                      strconv.Itoa(c.Page),
		"position":                  strconv.Itoa(c.Position),
	}

	// Add extra fields
	for k, v := range c.Extra {
		if _, exists := row[k]; !exists {
			row[k] = formatValue(v)
		}
	}

	return row
}

// WriteCSV writes cards to CSV with UTF-8 BOM and Portuguese headers.
func WriteCSV(w io.Writer, cards []*unified.Card) error {
	// Write UTF-8 BOM for proper encoding in spreadsheet apps
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}

	// Collect all column names
	knownCols := make(map[string]bool)
	for _, col := range PreferredColumns {
		knownCols[col] = true
	}

	rows := make([]map[string]string, len(cards))
	extraCols := make(map[string]bool)

	for i, c := range cards {
		rows[i] = CardToRow(c)
		for k := range rows[i] {
			if !knownCols[k] && !extraCols[k] {
				extraCols[k] = true
			}
		}
	}

	// Sort extra columns alphabetically
	var extra []string
	for col := range extraCols {
		extra = append(extra, col)
	}
	sort.Strings(extra)

	// Build final column order
	allCols := append(append([]string{}, PreferredColumns...), extra...)

	// Convert to Portuguese headers
	headers := make([]string, len(allCols))
	for i, col := range allCols {
		headers[i] = localization.Header(col)
	}

	// Write CSV
	cw := csv.NewWriter(w)
	if err := cw.Write(headers); err != nil {
		return err
	}

	for _, r := range rows {
		rec := make([]string, len(allCols))
		for i, col := range allCols {
			rec[i] = r[col]
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}

	cw.Flush()
	return cw.Error()
}

// Helper functions

func formatFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func formatBool(v bool) string {
	if v {
		return "Sim"
	}
	return ""
}

func formatStringList(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return strings.Join(list, "|")
}

func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "Sim"
		}
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	default:
		return listing.Scalar(v)
	}
}
