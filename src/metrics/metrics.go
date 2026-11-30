// Package metrics summarizes the numeric measurements of collected listings.
package metrics

import (
	"encoding/json"
	"io"
	"math"
	"sort"

	"analisa-aluguel/src/listing"
)

type Average struct {
	Value *float64 `json:"value"`
	Count int      `json:"count"`
}

type Percentiles struct {
	Field string   `json:"field"`
	Count int      `json:"count"`
	P99   *float64 `json:"p99"`
	P95   *float64 `json:"p95"`
	P90   *float64 `json:"p90"`
	P50   *float64 `json:"p50"`
}

type Report struct {
	Flags     map[string]string  `json:"flags"`
	Collected int                `json:"collected"`
	APITotal  int                `json:"api_total"`
	Partial   bool               `json:"partial"`
	Averages  map[string]Average `json:"averages"`
	Prices    Percentiles        `json:"prices"`
}

// Calculate uses only finite numeric values; missing and nonnumeric values are excluded.
func Calculate(cards []listing.Card, priceField string, flags map[string]string, total int, partial bool) Report {
	fields := []string{"area", "bedrooms", "bathrooms", "suites", "parkingSpaces"}
	averages := make(map[string]Average, len(fields))
	for _, field := range fields {
		var sum float64
		count := 0
		for _, card := range cards {
			if value, ok := number(card.Source[field]); ok {
				sum += value
				count++
			}
		}
		avg := Average{Count: count}
		if count > 0 {
			value := sum / float64(count)
			avg.Value = &value
		}
		averages[field] = avg
	}

	var values []float64
	for _, card := range cards {
		if value, ok := number(card.Source[priceField]); ok {
			values = append(values, value)
		}
	}
	sort.Float64s(values)
	return Report{
		Flags: flags, Collected: len(cards), APITotal: total, Partial: partial,
		Averages: averages,
		Prices: Percentiles{
			Field: priceField, Count: len(values),
			P99: percentile(values, 0.99), P95: percentile(values, 0.95),
			P90: percentile(values, 0.90), P50: percentile(values, 0.50),
		},
	}
}

func number(value any) (float64, bool) {
	n, ok := value.(float64)
	return n, ok && !math.IsNaN(n) && !math.IsInf(n, 0)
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
