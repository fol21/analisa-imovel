package metrics

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"analisa-aluguel/src/unified"
)

func TestCalculate(t *testing.T) {
	cards := []*unified.Card{
		{Area: float64Ptr(40), Bedrooms: float64Ptr(0), Bathrooms: float64Ptr(1),
			Suites: float64Ptr(0), ParkingSpaces: float64Ptr(1), SalePrice: float64Ptr(100)},
		{Area: float64Ptr(80), Bedrooms: float64Ptr(2), Bathrooms: float64Ptr(3),
			ParkingSpaces: float64Ptr(2), SalePrice: float64Ptr(200)},
		{Area: float64Ptr(math.NaN()), Bedrooms: float64Ptr(math.NaN()),
			Suites: float64Ptr(math.NaN()), SalePrice: float64Ptr(300)},
		{Area: float64Ptr(math.Inf(1)), SalePrice: float64Ptr(400)},
	}
	report := Calculate(cards, "SALE", map[string]string{"slug": "example"}, 7, true)
	if report.Collected != 4 || report.APITotal != 7 || !report.Partial {
		t.Fatalf("unexpected metadata: %+v", report)
	}
	if got := report.Averages["area"]; got.Count != 2 || got.Value == nil || *got.Value != 60 {
		t.Fatalf("area: %+v", got)
	}
	if got := report.Averages["bedrooms"]; got.Count != 2 || got.Value == nil || *got.Value != 1 {
		t.Fatalf("bedrooms: %+v", got)
	}
	if got := report.Averages["bathrooms"]; got.Count != 2 || got.Value == nil || *got.Value != 2 {
		t.Fatalf("bathrooms: %+v", got)
	}
	if got := report.Averages["suites"]; got.Count != 1 || got.Value == nil || *got.Value != 0 {
		t.Fatalf("suites: %+v", got)
	}
	if got := report.Averages["parkingSpaces"]; got.Count != 2 || got.Value == nil || *got.Value != 1.5 {
		t.Fatalf("parkingSpaces: %+v", got)
	}
	p := report.Prices
	if p.Field != "salePrice" || p.Count != 4 || p.Average == nil || *p.Average != 250 {
		t.Fatalf("prices: %+v", p)
	}
	for name, tc := range map[string]struct {
		got  *float64
		want float64
	}{
		"p99": {p.P99, 397}, "p95": {p.P95, 385},
		"p90": {p.P90, 370}, "p50": {p.P50, 250},
	} {
		if tc.got == nil || math.Abs(*tc.got-tc.want) > 1e-9 {
			t.Errorf("%s = %v, want %v", name, tc.got, tc.want)
		}
	}
}

func TestEmptyAndSinglePriceJSON(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cards []*unified.Card
		want  any
	}{
		{"empty", nil, nil},
		{"single", []*unified.Card{{SalePrice: float64Ptr(100), TotalCost: float64Ptr(42)}}, 42.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := Calculate(tc.cards, "RENT", nil, 0, false)
			var buf bytes.Buffer
			if err := WriteJSON(&buf, report); err != nil {
				t.Fatal(err)
			}
			var decoded struct {
				Prices map[string]any `json:"prices"`
			}
			if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"average", "p99", "p95", "p90", "p50"} {
				if got := decoded.Prices[name]; got != tc.want {
					t.Errorf("%s = %v, want %v", name, got, tc.want)
				}
			}
		})
	}
}

func float64Ptr(value float64) *float64 {
	return &value
}
