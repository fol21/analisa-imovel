package zapimoveis

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

type locationResult struct {
	Category string `json:"category"`
	URL      string `json:"url"`
	Address  struct {
		City         string `json:"city"`
		Zone         string `json:"zone"`
		Neighborhood string `json:"neighborhood"`
		State        string `json:"state"`
		LocationID   string `json:"locationId"`
		Point        *struct {
			Lat *float64 `json:"lat"`
			Lon *float64 `json:"lon"`
		} `json:"point"`
	} `json:"address"`
}

func (c *Crawler) resolveLocation(ctx context.Context, business string) (locationResult, error) {
	slug := strings.ToLower(strings.TrimSpace(c.cfg.Slug))
	parts := strings.Split(slug, "-")
	if len(parts) < 3 || parts[len(parts)-1] != "brasil" || len(parts[len(parts)-2]) != 2 {
		return locationResult{}, fmt.Errorf("invalid slug %q: expected location-state-brasil", c.cfg.Slug)
	}
	words := parts[:len(parts)-2]
	types := strings.Join(c.cfg.Types, ",")
	if types == "" {
		types = "APARTMENT"
	}
	for i := 1; i <= len(words); i++ {
		params := url.Values{
			"portal":        {"ZAP"},
			"fields":        {"neighborhood,city"},
			"includeFields": {"address.neighborhood,address.city,address.state,address.zone,address.locationId,address.point,url"},
			"size":          {"50"},
			"q":             {strings.Join(words[:i], " ")},
			"listingType":   {"USED"},
			"businessType":  {business},
			"unitTypes":     {types},
			"unitTypesV3":   {types},
			"unitSubTypes":  {"UnitSubType_NONE,DUPLEX,TRIPLEX"},
			"usageTypes":    {"RESIDENTIAL"},
			"__vt":          {""},
		}
		req, err := c.newRequest("/v4/locations", params)
		if err != nil {
			return locationResult{}, err
		}
		resp, err := c.doRequest(ctx, req)
		if err != nil {
			return locationResult{}, fmt.Errorf("location lookup failed: %w", err)
		}
		var data struct {
			Result []locationResult `json:"result"`
		}
		err = json.NewDecoder(resp.Body).Decode(&data)
		resp.Body.Close()
		if err != nil {
			return locationResult{}, fmt.Errorf("decode location lookup: %w", err)
		}
		var match *locationResult
		for _, candidate := range data.Result {
			if candidate.slug() != slug {
				continue
			}
			if candidate.Address.LocationID == "" || candidate.Address.State == "" ||
				candidate.Address.City == "" || candidate.Address.Point == nil ||
				candidate.Address.Point.Lat == nil || candidate.Address.Point.Lon == nil {
				return locationResult{}, fmt.Errorf("location %q is missing address metadata", c.cfg.Slug)
			}
			if match != nil && match.Address.LocationID != candidate.Address.LocationID {
				return locationResult{}, fmt.Errorf("location %q is ambiguous", c.cfg.Slug)
			}
			copy := candidate
			match = &copy
		}
		if match != nil {
			return *match, nil
		}
	}
	return locationResult{}, fmt.Errorf("no location found for slug %q", c.cfg.Slug)
}

func (l locationResult) slug() string {
	if l.Category != "neighborhood" && l.Category != "city" {
		return ""
	}
	var state string
	for _, segment := range strings.Split(l.URL, "/") {
		prefix, _, found := strings.Cut(segment, "+")
		if found && len(prefix) == 2 {
			state = strings.ToLower(prefix)
			break
		}
	}
	if state == "" {
		return ""
	}
	name := l.Address.City
	if l.Category == "neighborhood" {
		if l.Address.Neighborhood == "" {
			return ""
		}
		name = l.Address.Neighborhood + " " + name
	}
	return locationSlug(name) + "-" + state + "-brasil"
}

func locationSlug(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c",
	).Replace(s)
	var result []rune
	separator := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if separator && len(result) > 0 {
				result = append(result, '-')
			}
			result = append(result, r)
			separator = false
		} else if unicode.IsSpace(r) || r == '-' {
			separator = true
		}
	}
	return string(result)
}
