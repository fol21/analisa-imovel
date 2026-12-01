package adapter

import (
	"testing"
	"time"

	"analisa-aluguel/src/input"
)

func TestInputToQuintoAndar(t *testing.T) {
	min, max := 100.0, 250.0
	logf := func(string, ...any) {}
	cfg := &input.Config{
		BaseURL:       "https://example.test",
		Slug:          "bairro-cidade",
		Context:       "SALE",
		Types:         []string{"APARTMENT"},
		Price:         input.Range{Min: &min, Max: &max},
		CostType:      "SALE_PRICE",
		Area:          input.Range{Min: &min},
		Bedrooms:      input.Range{Max: &max},
		Bathrooms:     input.Range{Min: &min},
		ParkingSpaces: input.Range{Max: &max},
		Suites:        input.Range{Min: &min, Max: &max},
		PageSize:      24,
		Workers:       3,
		Delay:         500 * time.Millisecond,
		Retries:       2,
		MaxPages:      5,
		Cookie:        "session",
		Headers:       []string{"X-Test: value"},
		UserAgent:     "test-agent",
		Logf:          logf,
	}

	got := InputToQuintoAndar(cfg)
	if got.BaseURL != cfg.BaseURL || got.Slug != cfg.Slug || got.Context != cfg.Context ||
		got.CostType != cfg.CostType || got.PageSize != cfg.PageSize || got.Workers != cfg.Workers ||
		got.Delay != cfg.Delay || got.Retries != cfg.Retries || got.MaxPages != cfg.MaxPages ||
		got.Cookie != cfg.Cookie || got.UserAgent != cfg.UserAgent || got.Logf == nil {
		t.Fatalf("configuration fields were not copied: %+v", got)
	}
	if len(got.Types) != 1 || got.Types[0] != "APARTMENT" || len(got.Headers) != 1 ||
		got.Headers[0] != "X-Test: value" {
		t.Fatalf("slice fields were not copied: %+v", got)
	}
	if got.Price.Min != &min || got.Price.Max != &max || got.Area.Min != &min ||
		got.Bedrooms.Max != &max || got.Bathrooms.Min != &min ||
		got.ParkingSpaces.Max != &max || got.Suites.Min != &min || got.Suites.Max != &max {
		t.Fatalf("range bounds were not copied: %+v", got)
	}
}

func TestQuintoAndarCardToUnified(t *testing.T) {
	source := map[string]any{
		"address": "Rua Um, 10", "neighbourhood": "Centro", "regionName": "Região",
		"city": "Cidade", "type": "APARTMENT", "area": float64(75),
		"bedrooms": float64(2), "bathrooms": float64(1), "suites": float64(1),
		"parkingSpaces": float64(1), "isFurnished": true, "salePrice": float64(500000),
		"rent": float64(2500), "totalCost": float64(3000), "iptuPlusCondominium": float64(500),
		"yield": float64(0.06), "yieldStrategy": "GROSS", "forSale": true, "forRent": false,
		"isPrimaryMarket": true, "activeSpecialConditions": false, "visitStatus": "AVAILABLE",
		"developmentId": "dev-1", "developmentName": "Edifício", "constructionStatus": "READY",
		"forecastDeliveryDate": "2027-01-01", "minPrice": float64(450000), "maxPrice": float64(550000),
		"minArea": float64(70), "maxArea": float64(80), "minBedrooms": float64(2),
		"maxBedrooms": float64(3), "minParkingSpaces": float64(1), "maxParkingSpaces": float64(2),
		"shortSaleDescription": "À venda", "shortRentDescription": "Para alugar",
		"listingTags": []any{"tag-a", "tag-b", 4}, "categories": []any{"cat"},
		"installations": []any{"elevador"}, "amenities": []string{"piscina"},
		"imageCaptionList": []any{"fachada", "sala"}, "coverImage": "cover.jpg",
		"imageList": []any{"one.jpg", "two.jpg", 3}, "siteOnly": "retained",
	}
	got := QuintoAndarCardToUnified("listing-1", "quintoandar", 2, 4, source,
		func(id string) string { return "https://example.test/" + id },
		func(image string) string { return "https://images.test/" + image })

	if got.ID != "listing-1" || got.Origin != "quintoandar" || got.Page != 2 || got.Position != 4 ||
		got.ListingURL != "https://example.test/listing-1" {
		t.Fatalf("identity metadata mismatch: %+v", got)
	}
	if got.Address != "Rua Um, 10" || got.Neighbourhood != "Centro" || got.RegionName != "Região" ||
		got.City != "Cidade" || got.Type != "APARTMENT" || !numberPointerEquals(got.Area, 75) ||
		!numberPointerEquals(got.Bedrooms, 2) || !numberPointerEquals(got.Bathrooms, 1) ||
		!numberPointerEquals(got.Suites, 1) || !numberPointerEquals(got.ParkingSpaces, 1) ||
		!got.IsFurnished || !numberPointerEquals(got.SalePrice, 500000) ||
		!numberPointerEquals(got.Rent, 2500) || !numberPointerEquals(got.TotalCost, 3000) ||
		!numberPointerEquals(got.IPTUPlusCondominium, 500) || !numberPointerEquals(got.Yield, 0.06) ||
		got.YieldStrategy != "GROSS" ||
		!got.ForSale || got.ForRent || !got.IsPrimaryMarket || got.ActiveSpecialConditions ||
		got.VisitStatus != "AVAILABLE" || got.DevelopmentID != "dev-1" ||
		got.DevelopmentName != "Edifício" || got.ConstructionStatus != "READY" ||
		got.ForecastDeliveryDate != "2027-01-01" || !numberPointerEquals(got.MinPrice, 450000) ||
		!numberPointerEquals(got.MaxPrice, 550000) || !numberPointerEquals(got.MinArea, 70) ||
		!numberPointerEquals(got.MaxArea, 80) || !numberPointerEquals(got.MinBedrooms, 2) ||
		!numberPointerEquals(got.MaxBedrooms, 3) || !numberPointerEquals(got.MinParkingSpaces, 1) ||
		!numberPointerEquals(got.MaxParkingSpaces, 2) ||
		got.ShortSaleDescription != "À venda" || got.ShortRentDescription != "Para alugar" {
		t.Fatalf("mapped listing fields mismatch: %+v", got)
	}
	if got.CoverImage != "https://images.test/cover.jpg" || len(got.ImageList) != 2 ||
		got.ImageList[0] != "https://images.test/one.jpg" ||
		got.ImageList[1] != "https://images.test/two.jpg" ||
		len(got.ImageCaptionList) != 2 || len(got.ListingTags) != 2 ||
		len(got.Categories) != 1 || len(got.Installations) != 1 || len(got.Amenities) != 1 ||
		got.Extra["siteOnly"] != "retained" {
		t.Fatalf("media, lists, or extra fields mismatch: %+v", got)
	}
}

func TestQuintoAndarCardToUnifiedHandlesInvalidOptionalValues(t *testing.T) {
	got := QuintoAndarCardToUnified("id", "qa", 1, 1, map[string]any{
		"area": "unknown", "coverImage": 123, "imageList": []any{nil, "image.jpg"},
	}, nil, nil)
	if got.Area != nil || got.CoverImage != "" || len(got.ImageList) != 1 ||
		got.ImageList[0] != "image.jpg" || got.ListingURL != "" {
		t.Fatalf("unexpected handling of invalid optional values: %+v", got)
	}
}

func numberPointerEquals(value *float64, want float64) bool {
	return value != nil && *value == want
}

func TestNumberValueSupportsGoNumericTypes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  float64
		ok    bool
	}{
		{name: "float64", value: float64(1.5), want: 1.5, ok: true},
		{name: "float32", value: float32(2.5), want: 2.5, ok: true},
		{name: "int", value: int(3), want: 3, ok: true},
		{name: "int64", value: int64(4), want: 4, ok: true},
		{name: "unsupported", value: "5", ok: false},
		{name: "missing", ok: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := numberValue(map[string]any{"value": tc.value}, "value")
			if ok != tc.ok || got != tc.want {
				t.Fatalf("numberValue() = (%v, %v), want (%v, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}
