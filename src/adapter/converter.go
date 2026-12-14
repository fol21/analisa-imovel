// Package adapter provides conversion between unified input/output formats and site-specific implementations.
package adapter

import (
	"analisa-aluguel/src/input"
	"analisa-aluguel/src/quintoandar"
	"analisa-aluguel/src/unified"
	"analisa-aluguel/src/zapimoveis"
)

// InputToQuintoAndar converts a unified input configuration to QuintoAndar's configuration.
func InputToQuintoAndar(cfg *input.Config) quintoandar.Config {
	return quintoandar.Config{
		BaseURL:       cfg.BaseURL,
		Slug:          cfg.Slug,
		Context:       cfg.Context,
		Types:         cfg.Types,
		Price:         quintoandar.Range{Min: cfg.Price.Min, Max: cfg.Price.Max},
		CostType:      cfg.CostType,
		Area:          quintoandar.Range{Min: cfg.Area.Min, Max: cfg.Area.Max},
		Bedrooms:      quintoandar.Range{Min: cfg.Bedrooms.Min, Max: cfg.Bedrooms.Max},
		Bathrooms:     quintoandar.Range{Min: cfg.Bathrooms.Min, Max: cfg.Bathrooms.Max},
		ParkingSpaces: quintoandar.Range{Min: cfg.ParkingSpaces.Min, Max: cfg.ParkingSpaces.Max},
		Suites:        quintoandar.Range{Min: cfg.Suites.Min, Max: cfg.Suites.Max},
		PageSize:      cfg.PageSize,
		Workers:       cfg.Workers,
		Delay:         cfg.Delay,
		Retries:       cfg.Retries,
		MaxPages:      cfg.MaxPages,
		Cookie:        cfg.Cookie,
		Headers:       cfg.Headers,
		UserAgent:     cfg.UserAgent,
		Logf:          cfg.Logf,
	}
}

// QuintoAndarCardToUnified converts a QuintoAndar source record to the unified listing model.
func QuintoAndarCardToUnified(
	id, origin string,
	page, position int,
	source map[string]any,
	listingURL, imageURL func(string) string,
) *unified.Card {
	card := &unified.Card{
		ID:       id,
		Origin:   origin,
		Page:     page,
		Position: position,
		Extra:    make(map[string]any),
	}

	card.Address, _ = stringValue(source, "address")
	card.Neighbourhood, _ = stringValue(source, "neighbourhood")
	card.RegionName, _ = stringValue(source, "regionName")
	card.City, _ = stringValue(source, "city")
	card.Type, _ = stringValue(source, "type")
	card.Area = numberPointer(source, "area")
	card.Bedrooms = numberPointer(source, "bedrooms")
	card.Bathrooms = numberPointer(source, "bathrooms")
	card.Suites = numberPointer(source, "suites")
	card.ParkingSpaces = numberPointer(source, "parkingSpaces")
	card.IsFurnished, _ = boolValue(source, "isFurnished")
	card.SalePrice = numberPointer(source, "salePrice")
	card.Rent = numberPointer(source, "rent")
	card.TotalCost = numberPointer(source, "totalCost")
	card.IPTUPlusCondominium = numberPointer(source, "iptuPlusCondominium")
	card.Yield = numberPointer(source, "yield")
	card.YieldStrategy, _ = stringValue(source, "yieldStrategy")
	card.ForSale, _ = boolValue(source, "forSale")
	card.ForRent, _ = boolValue(source, "forRent")
	card.IsPrimaryMarket, _ = boolValue(source, "isPrimaryMarket")
	card.ActiveSpecialConditions, _ = boolValue(source, "activeSpecialConditions")
	card.VisitStatus, _ = stringValue(source, "visitStatus")
	card.DevelopmentID, _ = stringValue(source, "developmentId")
	card.DevelopmentName, _ = stringValue(source, "developmentName")
	card.ConstructionStatus, _ = stringValue(source, "constructionStatus")
	card.ForecastDeliveryDate, _ = stringValue(source, "forecastDeliveryDate")
	card.MinPrice = numberPointer(source, "minPrice")
	card.MaxPrice = numberPointer(source, "maxPrice")
	card.MinArea = numberPointer(source, "minArea")
	card.MaxArea = numberPointer(source, "maxArea")
	card.MinBedrooms = numberPointer(source, "minBedrooms")
	card.MaxBedrooms = numberPointer(source, "maxBedrooms")
	card.MinParkingSpaces = numberPointer(source, "minParkingSpaces")
	card.MaxParkingSpaces = numberPointer(source, "maxParkingSpaces")
	card.ShortSaleDescription, _ = stringValue(source, "shortSaleDescription")
	card.ShortRentDescription, _ = stringValue(source, "shortRentDescription")
	card.ListingTags = stringList(source["listingTags"])
	card.Categories = stringList(source["categories"])
	card.Installations = stringList(source["installations"])
	card.Amenities = stringList(source["amenities"])
	card.ImageCaptionList = stringList(source["imageCaptionList"])

	if listingURL != nil {
		card.ListingURL = listingURL(id)
	}
	if imageURL == nil {
		imageURL = func(value string) string { return value }
	}
	if coverImage, ok := stringValue(source, "coverImage"); ok {
		card.CoverImage = imageURL(coverImage)
	}
	for _, image := range stringList(source["imageList"]) {
		card.ImageList = append(card.ImageList, imageURL(image))
	}

	for key, value := range source {
		if !sourceFields[key] {
			card.Extra[key] = value
		}
	}
	return card
}

// InputToZapimoveis converts a unified input configuration to Zapimoveis's configuration.
func InputToZapimoveis(cfg *input.Config) zapimoveis.Config {
	return zapimoveis.Config{
		BaseURL:       cfg.BaseURL,
		Slug:          cfg.Slug,
		Context:       cfg.Context,
		Types:         cfg.Types,
		Price:         zapimoveis.Range{Min: cfg.Price.Min, Max: cfg.Price.Max},
		CostType:      cfg.CostType,
		Area:          zapimoveis.Range{Min: cfg.Area.Min, Max: cfg.Area.Max},
		Bedrooms:      zapimoveis.Range{Min: cfg.Bedrooms.Min, Max: cfg.Bedrooms.Max},
		Bathrooms:     zapimoveis.Range{Min: cfg.Bathrooms.Min, Max: cfg.Bathrooms.Max},
		ParkingSpaces: zapimoveis.Range{Min: cfg.ParkingSpaces.Min, Max: cfg.ParkingSpaces.Max},
		Suites:        zapimoveis.Range{Min: cfg.Suites.Min, Max: cfg.Suites.Max},
		PageSize:      cfg.PageSize,
		Workers:       cfg.Workers,
		Delay:         cfg.Delay,
		Retries:       cfg.Retries,
		MaxPages:      cfg.MaxPages,
		Cookie:        cfg.Cookie,
		Headers:       cfg.Headers,
		UserAgent:     cfg.UserAgent,
		Logf:          cfg.Logf,
	}
}

var sourceFields = map[string]bool{
	"id": true, "address": true, "neighbourhood": true, "regionName": true, "city": true,
	"type": true, "area": true, "bedrooms": true, "bathrooms": true, "suites": true,
	"parkingSpaces": true, "isFurnished": true, "salePrice": true, "rent": true, "totalCost": true,
	"iptuPlusCondominium": true, "yield": true, "yieldStrategy": true, "forSale": true, "forRent": true,
	"isPrimaryMarket": true, "activeSpecialConditions": true, "visitStatus": true, "developmentId": true,
	"developmentName": true, "constructionStatus": true, "forecastDeliveryDate": true,
	"minPrice": true, "maxPrice": true, "minArea": true, "maxArea": true, "minBedrooms": true,
	"maxBedrooms": true, "minParkingSpaces": true, "maxParkingSpaces": true, "coverImage": true,
	"imageList": true, "imageCaptionList": true, "listingTags": true, "categories": true,
	"installations": true, "amenities": true, "shortSaleDescription": true, "shortRentDescription": true,
}

func stringValue(source map[string]any, key string) (string, bool) {
	value, ok := source[key].(string)
	return value, ok
}

func numberValue(source map[string]any, key string) (float64, bool) {
	switch value := source[key].(type) {
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	default:
		return 0, false
	}
}

func numberPointer(source map[string]any, key string) *float64 {
	value, ok := numberValue(source, key)
	if !ok {
		return nil
	}
	return &value
}

func boolValue(source map[string]any, key string) (bool, bool) {
	value, ok := source[key].(bool)
	return value, ok
}

func stringList(value any) []string {
	switch values := value.(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if text, ok := value.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}
