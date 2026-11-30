package quintoandar

import (
	"encoding/json"
	"testing"
)

func TestParseRange(t *testing.T) {
	for in, want := range map[string]string{
		"150000-960000": `{"min":150000,"max":960000}`,
		"60-":           `{"min":60}`,
		"-3":            `{"max":3}`,
		"2":             `{"min":2,"max":2}`,
		"":              `{}`,
	} {
		r, err := ParseRange(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if b, _ := json.Marshal(r.bounds()); string(b) != want {
			t.Fatalf("%q: got %s want %s", in, b, want)
		}
	}
	for _, bad := range []string{"5-2", "a-b"} {
		if _, err := ParseRange(bad); err == nil {
			t.Fatalf("%q should fail", bad)
		}
	}
}

func TestBuildBodyFilters(t *testing.T) {
	p, _ := ParseRange("150000-960000")
	a, _ := ParseRange("50-")
	c, _ := NewCrawler(Config{Slug: "x", Context: "SALE", PageSize: 12, Price: p, Area: a})
	raw, err := c.buildBody(0, "")
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		Filters struct {
			PriceRange []struct {
				CostType string
				Range    map[string]float64
			}
			HouseSpecs struct {
				Area struct{ Range map[string]float64 }
			}
		}
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	pr := b.Filters.PriceRange
	if len(pr) != 1 || pr[0].CostType != "SALE_PRICE" || pr[0].Range["min"] != 150000 || pr[0].Range["max"] != 960000 {
		t.Fatalf("priceRange: %+v", pr)
	}
	if ar := b.Filters.HouseSpecs.Area.Range; ar["min"] != 50 || len(ar) != 1 {
		t.Fatalf("area: %v", ar)
	}
}
