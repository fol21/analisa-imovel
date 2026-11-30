package metrics

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"analisa-aluguel/src/listing"
)

func TestCalculate(t *testing.T) {
	cards := []listing.Card{
		{Source: map[string]any{"area": 40.0, "bedrooms": 0.0, "salePrice": 100.0}},
		{Source: map[string]any{"area": 80.0, "bedrooms": 2.0, "salePrice": 200.0}},
		{Source: map[string]any{"area": nil, "bedrooms": "3", "salePrice": 300.0}},
		{Source: map[string]any{"area": math.Inf(1), "salePrice": 400.0}},
	}
	report := Calculate(cards, "salePrice", map[string]string{"slug": "example"}, 7, true)
	if report.Collected != 4 || report.APITotal != 7 || !report.Partial {
		t.Fatalf("unexpected metadata: %+v", report)
	}
	if got := report.Averages["area"]; got.Count != 2 || got.Value == nil || *got.Value != 60 {
		t.Fatalf("area: %+v", got)
	}
	if got := report.Averages["bedrooms"]; got.Count != 2 || got.Value == nil || *got.Value != 1 {
		t.Fatalf("bedrooms: %+v", got)
	}
	if got := report.Averages["suites"]; got.Count != 0 || got.Value != nil {
		t.Fatalf("suites: %+v", got)
	}
	p := report.Prices
	if p.Field != "salePrice" || p.Count != 4 {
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
		cards []listing.Card
		want  any
	}{
		{"empty", nil, nil},
		{"single", []listing.Card{{Source: map[string]any{"totalCost": 42.0}}}, 42.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := Calculate(tc.cards, "totalCost", nil, 0, false)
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
			for _, name := range []string{"p99", "p95", "p90", "p50"} {
				if got := decoded.Prices[name]; got != tc.want {
					t.Errorf("%s = %v, want %v", name, got, tc.want)
				}
			}
		})
	}
}
