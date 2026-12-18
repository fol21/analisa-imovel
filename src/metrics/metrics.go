// Package metrics summarizes the numeric measurements of collected listings.
package metrics

import (
	"encoding/json"
	"io"
	"math"
	"sort"
	"strings"

	"analisa-aluguel/src/unified"
)

type Average struct {
	Value *float64 `json:"value"`
	Count int      `json:"count"`
}

type Percentiles struct {
	Field   string   `json:"field"`
	Count   int      `json:"count"`
	Average *float64 `json:"average"`
	P99     *float64 `json:"p99"`
	P95     *float64 `json:"p95"`
	P90     *float64 `json:"p90"`
	P50     *float64 `json:"p50"`
}

type CheapestListing struct {
	Rank          int      `json:"rank"`
	ID            string   `json:"id"`
	Origin        string   `json:"origin,omitempty"`
	ListingURL    string   `json:"listing_url,omitempty"`
	Address       string   `json:"address,omitempty"`
	Neighbourhood string   `json:"neighbourhood,omitempty"`
	City          string   `json:"city,omitempty"`
	Area          *float64 `json:"area,omitempty"`
	Bedrooms      *float64 `json:"bedrooms,omitempty"`
	Bathrooms     *float64 `json:"bathrooms,omitempty"`
	Suites        *float64 `json:"suites,omitempty"`
	ParkingSpaces *float64 `json:"parking_spaces,omitempty"`
	Price         float64  `json:"price"`
}

type Report struct {
	Site      string             `json:"site,omitempty"` // Data source identifier (e.g., "quintoandar", "zapimoveis")
	Flags     map[string]string  `json:"flags"`
	Collected int                `json:"collected"`
	APITotal  int                `json:"api_total"`
	Partial   bool               `json:"partial"`
	Averages  map[string]Average `json:"averages"`
	Prices    Percentiles        `json:"prices"`
	Cheapest  []CheapestListing  `json:"cheapest"`
	PerSite   map[string]Report  `json:"per_site,omitempty"` // Aggregated per-site metrics (top-level only)
}

// Calculate uses only finite values from the unified listing model.
func Calculate(cards []*unified.Card, context string, flags map[string]string, total int, partial bool) Report {
	fields := []struct {
		name  string
		value func(*unified.Card) *float64
	}{
		{name: "area", value: func(card *unified.Card) *float64 { return card.Area }},
		{name: "bedrooms", value: func(card *unified.Card) *float64 { return card.Bedrooms }},
		{name: "bathrooms", value: func(card *unified.Card) *float64 { return card.Bathrooms }},
		{name: "suites", value: func(card *unified.Card) *float64 { return card.Suites }},
		{name: "parkingSpaces", value: func(card *unified.Card) *float64 { return card.ParkingSpaces }},
	}
	averages := make(map[string]Average, len(fields))
	for _, field := range fields {
		var sum float64
		count := 0
		for _, card := range cards {
			if value, ok := number(field.value(card)); ok {
				sum += value
				count++
			}
		}
		avg := Average{Count: count}
		if count > 0 {
			value := sum / float64(count)
			avg.Value = &value
		}
		averages[field.name] = avg
	}

	priceField := "salePrice"
	priceValue := func(card *unified.Card) *float64 { return card.SalePrice }
	if strings.EqualFold(context, "RENT") {
		priceField = "totalCost"
		priceValue = func(card *unified.Card) *float64 { return card.TotalCost }
	}
	var values []float64
	for _, card := range cards {
		if value, ok := number(priceValue(card)); ok {
			values = append(values, value)
		}
	}
	sort.Float64s(values)
	var average *float64
	if len(values) > 0 {
		sum := 0.0
		for _, value := range values {
			sum += value
		}
		mean := sum / float64(len(values))
		average = &mean
	}
	cheapest := cheapestListings(cards, priceValue)
	return Report{
		Flags: flags, Collected: len(cards), APITotal: total, Partial: partial,
		Averages: averages,
		Prices: Percentiles{
			Field: priceField, Count: len(values), Average: average,
			P99: percentile(values, 0.99), P95: percentile(values, 0.95),
			P90: percentile(values, 0.90), P50: percentile(values, 0.50),
		},
		Cheapest: cheapest,
	}
}

func cheapestListings(cards []*unified.Card, priceValue func(*unified.Card) *float64) []CheapestListing {
	type pricedCard struct {
		card  *unified.Card
		price float64
	}
	priced := make([]pricedCard, 0, len(cards))
	for _, card := range cards {
		if card == nil {
			continue
		}
		if value, ok := number(priceValue(card)); ok {
			priced = append(priced, pricedCard{card: card, price: value})
		}
	}
	sort.SliceStable(priced, func(i, j int) bool {
		if priced[i].price != priced[j].price {
			return priced[i].price < priced[j].price
		}
		if priced[i].card.Origin != priced[j].card.Origin {
			return priced[i].card.Origin < priced[j].card.Origin
		}
		return priced[i].card.ID < priced[j].card.ID
	})
	if len(priced) > 10 {
		priced = priced[:10]
	}
	result := make([]CheapestListing, 0, len(priced))
	for i, item := range priced {
		card := item.card
		result = append(result, CheapestListing{
			Rank: i + 1, ID: card.ID, Origin: card.Origin, ListingURL: card.ListingURL,
			Address: card.Address, Neighbourhood: card.Neighbourhood, City: card.City,
			Area: card.Area, Bedrooms: card.Bedrooms, Bathrooms: card.Bathrooms,
			Suites: card.Suites, ParkingSpaces: card.ParkingSpaces, Price: item.price,
		})
	}
	return result
}

// CalculateBySite groups cards by site and calculates metrics for each, then merges into consolidated report.
func CalculateBySite(cards []*unified.Card, context string, flags map[string]string, total int, partial bool) Report {
	// Group cards by origin site
	cardsBySite := make(map[string][]*unified.Card)
	for _, card := range cards {
		site := card.Origin
		if site == "" {
			site = "unknown"
		}
		cardsBySite[site] = append(cardsBySite[site], card)
	}

	// Calculate per-site metrics
	perSite := make(map[string]Report)
	for site, sitecards := range cardsBySite {
		siteReport := Calculate(sitecards, context, flags, 0, partial)
		siteReport.Site = site
		perSite[site] = siteReport
	}

	// Calculate consolidated metrics across all cards
	consolidated := Calculate(cards, context, flags, total, partial)
	consolidated.PerSite = perSite
	return consolidated
}

func number(value *float64) (float64, bool) {
	if value == nil {
		return 0, false
	}
	return *value, !math.IsNaN(*value) && !math.IsInf(*value, 0)
}

// percentile uses linear interpolation between the closest ranks.
func percentile(values []float64, p float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	index := p * float64(len(values)-1)
	lower := int(index)
	upper := int(math.Ceil(index))
	value := values[lower] + (values[upper]-values[lower])*(index-float64(lower))
	return &value
}

// WriteJSON writes a report as indented JSON.
func WriteJSON(w io.Writer, report Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
