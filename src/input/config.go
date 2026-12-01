// Package input defines the unified input configuration for all data sources.
package input

import "time"

// Config holds the standardized input flags used by all crawlers.
// Fields are organized by category to make them self-documenting and extensible.
// Site-specific crawlers can use or ignore fields as needed.
type Config struct {
	// Core search parameters
	Site    string   // Data source identifier (e.g., "quintoandar", "vivareal", "imovirtual")
	BaseURL string   // API base URL for the data source
	Slug    string   // Location identifier (search path/slug)
	Context string   // Business context: "SALE" (buy) or "RENT" (lease)
	Types   []string // Property types (APARTMENT, HOUSE, STUDIO, etc)

	// Filtering parameters (all optional)
	Price         Range  // Price range (BRL)
	CostType      string // Price field identifier (SALE_PRICE, TOTAL_COST, etc)
	Area          Range  // Area range (m²)
	Bedrooms      Range  // Number of bedrooms
	Bathrooms     Range  // Number of bathrooms
	ParkingSpaces Range  // Number of parking spaces
	Suites        Range  // Number of suites

	// Pagination and performance
	PageSize int           // Items per request
	Workers  int           // Parallel worker count
	Delay    time.Duration // Minimum interval between requests (rate limiting)
	MaxPages int           // Maximum pages to fetch (0 = unlimited)
	Retries  int           // Retry count for transient errors

	// Authentication and headers
	Cookie    string   // Session cookie if required
	UserAgent string   // HTTP User-Agent header
	Headers   []string // Extra HTTP headers ("Name: value" format)

	// Output
	Out string // Base output directory

	// Logging
	Logf func(format string, args ...any)
}

// Range represents a numeric range with optional min/max bounds.
type Range struct {
	Min *float64
	Max *float64
}

// IsZero returns true if both bounds are nil.
func (r Range) IsZero() bool {
	return r.Min == nil && r.Max == nil
}

// ContainsValue returns true if value falls within the range (if bounds are set).
func (r Range) ContainsValue(value float64) bool {
	if r.Min != nil && value < *r.Min {
		return false
	}
	if r.Max != nil && value > *r.Max {
		return false
	}
	return true
}
