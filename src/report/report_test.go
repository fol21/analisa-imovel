package report

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"analisa-aluguel/src/metrics"
)

func TestWriteHTML(t *testing.T) {
	area, price := 45.410326, 1504355.9999999998
	data := metrics.Report{
		Flags: map[string]string{
			"slug": "<script>alert(1)</script>", "context": "SALE",
			"price": "1000-2500000", "area": "38-55", "bedrooms": "-2",
			"cookie": "secret",
		},
		Collected: 1, APITotal: 2, Partial: true,
		Averages: map[string]metrics.Average{"area": {Value: &area, Count: 1}},
		Prices:   metrics.Percentiles{Field: "salePrice", Count: 1, Average: &price, P50: &price},
	}
	var out bytes.Buffer
	if err := WriteHTML(&out, data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{
		"&lt;script&gt;alert(1)&lt;/script&gt;", "Parcial", "1 imóveis", "2 imóveis",
		"45,41 m²", "Não disponível", "Amostra: 0 imóveis", "Preço de venda", "Média",
		"50% (mediana)", "R$ 1.504.356,00", "R$ 1.000,00 a R$ 2.500.000,00",
		"38,00 m² a 55,00 m²", "Até 2,00 quartos",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unwanted := range []string{"<script>alert(1)</script>", "secret", "100%"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("unexpected %q", unwanted)
		}
	}
}

func TestWriteHTMLRentAndEmpty(t *testing.T) {
	var out bytes.Buffer
	data := metrics.Report{Flags: map[string]string{"context": "RENT", "area": "40-"}, Prices: metrics.Percentiles{Field: "totalCost"}}
	if err := WriteHTML(&out, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Aluguel", "Custo total", "Não parcial", "Não disponível", "A partir de 40,00 m²"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestWriteHTMLCheapestListings(t *testing.T) {
	var out bytes.Buffer
	price := 125000.50
	data := metrics.Report{
		Flags:  map[string]string{"context": "SALE"},
		Prices: metrics.Percentiles{Field: "salePrice", Count: 1, Average: &price},
		Cheapest: []metrics.CheapestListing{{
			Rank: 1, ID: "listing-1", Origin: "quintoandar",
			ListingURL: "https://example.test/listing-1",
			Address:    "Rua Um, 10", Price: price,
		}},
	}
	if err := WriteHTML(&out, data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Top 10 mais baratos", "R$ 125.000,50", "Rua Um, 10", "https://example.test/listing-1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestWriteHTMLErrors(t *testing.T) {
	if err := WriteHTML(errorWriter{}, metrics.Report{}); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("expected writer error, got %v", err)
	}
	if err := WriteHTML(&bytes.Buffer{}, metrics.Report{Flags: map[string]string{"price": "invalid"}}); err == nil {
		t.Fatal("expected invalid filter error")
	}
}
