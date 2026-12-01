// Package unified defines the standardized output model for all data sources.
package unified

// Card represents a standardized property listing output format.
// All crawlers normalize their data to this structure before export.
type Card struct {
	// Identity and metadata
	ID         string `json:"id"`
	Origin     string `json:"origin"`      // Data source (e.g., "quintoandar")
	Page       int    `json:"page"`        // 1-based page number
	Position   int    `json:"position"`    // Position within page (1-based)
	ListingURL string `json:"listing_url"` // Public URL to the listing
	CoverImage string `json:"cover_image"` // Primary image URL

	// Location
	Address       string `json:"address"`
	Neighbourhood string `json:"neighbourhood"`
	RegionName    string `json:"region_name"`
	City          string `json:"city"`

	// Core attributes
	Type          string   `json:"type"`           // APARTMENT, HOUSE, etc
	Area          *float64 `json:"area,omitempty"` // m² (optional for some listings)
	Bedrooms      *float64 `json:"bedrooms,omitempty"`
	Bathrooms     *float64 `json:"bathrooms,omitempty"`
	Suites        *float64 `json:"suites,omitempty"`
	ParkingSpaces *float64 `json:"parking_spaces,omitempty"`
	IsFurnished   bool     `json:"is_furnished,omitempty"`

	// Pricing
	SalePrice           *float64 `json:"sale_price,omitempty"`            // Buy price in BRL
	Rent                *float64 `json:"rent,omitempty"`                  // Monthly rent in BRL
	TotalCost           *float64 `json:"total_cost,omitempty"`            // Total rent cost + fees
	IPTUPlusCondominium *float64 `json:"iptu_plus_condominium,omitempty"` // Monthly fees
	Yield               *float64 `json:"yield,omitempty"`                 // Percentage yield (rental)
	YieldStrategy       string   `json:"yield_strategy,omitempty"`

	// Market context
	ForSale                 bool   `json:"for_sale,omitempty"`
	ForRent                 bool   `json:"for_rent,omitempty"`
	IsPrimaryMarket         bool   `json:"is_primary_market,omitempty"`
	ActiveSpecialConditions bool   `json:"active_special_conditions,omitempty"`
	VisitStatus             string `json:"visit_status,omitempty"`

	// Development info (for pre-construction)
	DevelopmentID        string `json:"development_id,omitempty"`
	DevelopmentName      string `json:"development_name,omitempty"`
	ConstructionStatus   string `json:"construction_status,omitempty"` // READY, PRE_CONSTRUCTION, etc
	ForecastDeliveryDate string `json:"forecast_delivery_date,omitempty"`

	// Range info (for developments/complexes)
	MinPrice         *float64 `json:"min_price,omitempty"`
	MaxPrice         *float64 `json:"max_price,omitempty"`
	MinArea          *float64 `json:"min_area,omitempty"`
	MaxArea          *float64 `json:"max_area,omitempty"`
	MinBedrooms      *float64 `json:"min_bedrooms,omitempty"`
	MaxBedrooms      *float64 `json:"max_bedrooms,omitempty"`
	MinParkingSpaces *float64 `json:"min_parking_spaces,omitempty"`
	MaxParkingSpaces *float64 `json:"max_parking_spaces,omitempty"`

	// Categorization
	ListingTags   []string `json:"listing_tags,omitempty"`
	Categories    []string `json:"categories,omitempty"`
	Installations []string `json:"installations,omitempty"` // Pool, gym, etc
	Amenities     []string `json:"amenities,omitempty"`

	// Descriptions
	ShortSaleDescription string `json:"short_sale_description,omitempty"`
	ShortRentDescription string `json:"short_rent_description,omitempty"`

	// Images
	ImageList        []string `json:"image_list,omitempty"` // All images
	ImageCaptionList []string `json:"image_caption_list,omitempty"`

	// Extra fields (site-specific, preserved as-is)
	Extra map[string]any `json:"extra,omitempty"`
}
