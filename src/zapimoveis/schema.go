package zapimoveis

import "encoding/json"

// ListingsResponse represents the base response from the listings API.
type ListingsResponse struct {
	Search *SearchData `json:"search"`
}

// SearchData contains the search results.
type SearchData struct {
	Result     *SearchResult `json:"result"`
	TotalCount int           `json:"totalCount"`
}

// SearchResult contains listings and metadata.
type SearchResult struct {
	Listings []ListingWrapper `json:"listings"`
}

// ListingWrapper wraps a listing with optional metadata.
type ListingWrapper struct {
	Listing *Listing `json:"listing"`
	Account *Account `json:"account"`
	Medias  []Media  `json:"medias"`
}

// Listing represents a single property listing from zapimoveis.
type Listing struct {
	ID            string        `json:"id"`
	Title         string        `json:"title"`
	Description   string        `json:"description"`
	Status        string        `json:"status"`
	Bedrooms      []json.Number `json:"bedrooms"`
	Bathrooms     []json.Number `json:"bathrooms"`
	Suites        []json.Number `json:"suites"`
	ParkingSpaces []json.Number `json:"parkingSpaces"`
	UsableAreas   []json.Number `json:"usableAreas"`
	TotalAreas    []json.Number `json:"totalAreas"`
	UnitTypes     []string      `json:"unitTypes"`
	Address       *Address      `json:"address"`
	PricingInfos  []PricingInfo `json:"pricingInfos"`
}

// Address contains location information.
type Address struct {
	Street       string `json:"street"`
	Neighborhood string `json:"neighborhood"`
	Zone         string `json:"zone"`
	City         string `json:"city"`
	State        string `json:"state"`
}

// PricingInfo contains pricing details.
type PricingInfo struct {
	Price        priceValue `json:"price"`
	BusinessType string     `json:"businessType"` // "SALE" or "RENT"
	IptuPeriod   string     `json:"iptuPeriod"`
}

type priceValue string

func (p *priceValue) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*p = ""
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, (*string)(p))
	}
	var value json.Number
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*p = priceValue(value)
	return nil
}

// Media represents a listing image.
type Media struct {
	Url string `json:"url"`
}

// Account represents the listing account/agent.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
