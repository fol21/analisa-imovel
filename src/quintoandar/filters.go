package quintoandar

import (
	"fmt"
	"strconv"
	"strings"
)

// Range is an inclusive numeric filter; a nil bound is open.
type Range struct {
	Min, Max *float64
}

// ParseRange accepts "min-max", "min-" (no upper bound), "-max" (no lower bound) or "n" (exactly n).
func ParseRange(s string) (Range, error) {
	s = strings.TrimSpace(s)
	var r Range
	if s == "" {
		return r, nil
	}
	lo, hi, isRange := strings.Cut(s, "-")
	if !isRange {
		lo, hi = s, s
	}
	parse := func(v string) (*float64, error) {
		v = strings.TrimSpace(v)
		if v == "" {
			return nil, nil
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 {
			return nil, fmt.Errorf("invalid range %q: want min-max, min-, -max or a number", s)
		}
		return &f, nil
	}
	var err error
	if r.Min, err = parse(lo); err != nil {
		return Range{}, err
	}
	if r.Max, err = parse(hi); err != nil {
		return Range{}, err
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return Range{}, fmt.Errorf("invalid range %q: min is greater than max", s)
	}
	return r, nil
}

func (r Range) empty() bool { return r.Min == nil && r.Max == nil }

func (r Range) bounds() map[string]any {
	m := map[string]any{}
	if r.Min != nil {
		m["min"] = *r.Min
	}
	if r.Max != nil {
		m["max"] = *r.Max
	}
	return m
}

func (r Range) json() map[string]any { return map[string]any{"range": r.bounds()} }

func (c *Crawler) priceRange() []any {
	if c.cfg.Price.empty() {
		return []any{}
	}
	ct := c.cfg.CostType
	if ct == "" {
		ct = "SALE_PRICE"
		if c.cfg.Context == "RENT" {
			ct = "TOTAL_COST"
		}
	}
	return []any{map[string]any{"costType": ct, "range": c.cfg.Price.bounds()}}
}
