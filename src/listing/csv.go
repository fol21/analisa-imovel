// Package listing holds the site-independent listing model and its CSV export.
package listing

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Card is one listing as returned by the source, plus crawl metadata.
type Card struct {
	ID       string
	Origin   string
	Page     int
	Position int
	Source   map[string]any
}

// Scalar renders a JSON value as a CSV cell. Arrays are pipe-joined only when that round-trips;
// otherwise (items containing "|", nulls, nested values) the exact JSON array is kept.
func Scalar(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			switch s := e.(type) {
			case string:
				if strings.Contains(s, "|") {
					b, _ := json.Marshal(x)
					return string(b)
				}
				parts[i] = s
			case bool, float64:
				parts[i] = Scalar(s)
			default:
				b, _ := json.Marshal(x)
				return string(b)
			}
		}
		return strings.Join(parts, "|")
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// IDString renders a JSON id (string or number) as text.
func IDString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}
