package zapimoveis

import (
	"fmt"
	"html"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"analisa-aluguel/src/listing"
)

var (
	cardOpenRe = regexp.MustCompile(`<a\b[^>]*data-ds-component="DS-Card"[^>]*>`)
	hrefRe     = regexp.MustCompile(`href="([^"]*)"`)
	titleRe    = regexp.MustCompile(`title="([^"]*)"`)
	idRe       = regexp.MustCompile(`-id-(\d+)`)
	imgRe      = regexp.MustCompile(`<img[^>]*\ssrc="([^"]+)"`)
	tagRe      = regexp.MustCompile(`(?s)<[^>]*>`)
	spanRe     = regexp.MustCompile(`(?s)<span>.*?</span>`)
	svgRe      = regexp.MustCompile(`(?s)<svg.*?</svg>`)
	paraRe     = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
	numberRe   = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	moneyRe    = regexp.MustCompile(`R\$\s*([\d.]+(?:,\d+)?)`)
	condoRe    = regexp.MustCompile(`Cond\.\s*R\$\s*([\d.]+(?:,\d+)?)`)
	iptuRe     = regexp.MustCompile(`IPTU\s*R\$\s*([\d.]+(?:,\d+)?)`)
)

// ParseFile parses a saved zapimoveis search results page.
func ParseFile(path string) ([]listing.Card, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseHTML(f)
}

// ParseHTML extracts listing cards from a saved zapimoveis search results page.
// Cards without an id or a price (ads, skeletons) are skipped.
func ParseHTML(r io.Reader) ([]listing.Card, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	doc := string(raw)
	opens := cardOpenRe.FindAllStringIndex(doc, -1)
	var cards []listing.Card
	seen := map[string]bool{}
	for _, loc := range opens {
		end := strings.Index(doc[loc[1]:], "</a>")
		if end < 0 {
			end = len(doc) - loc[1]
		}
		open, body := doc[loc[0]:loc[1]], doc[loc[1]:loc[1]+end]
		src := parseCard(open, body)
		if src == nil {
			continue
		}
		id := src["id"].(string)
		if seen[id] {
			continue
		}
		seen[id] = true
		cards = append(cards, listing.Card{
			ID:       id,
			Origin:   "zapimoveis",
			Page:     1,
			Position: len(cards) + 1,
			Source:   src,
		})
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("no listings found in HTML")
	}
	return cards, nil
}

func parseCard(open, body string) map[string]any {
	href := attr(hrefRe, open)
	m := idRe.FindStringSubmatch(href)
	if m == nil {
		return nil
	}
	priceBlock := block(body, "rp-cardProperty-price-txt", "</div>")
	paras := paraRe.FindAllStringSubmatch(priceBlock, -1)
	if len(paras) == 0 {
		return nil
	}
	price, ok := money(moneyRe, text(paras[0][1]))
	if !ok {
		return nil
	}

	title := attr(titleRe, open)
	src := map[string]any{"id": m[1], "title": title, "url": href}

	rent := strings.Contains(title, "para alugar") || (!strings.Contains(title, "para comprar") && strings.Contains(href, "/aluguel-"))
	src["forRent"], src["forSale"] = rent, !rent
	src["type"] = cardType(title)

	if v := text(block(body, "rp-cardProperty-street-txt", "</p>")); v != "" {
		src["address"] = v
	}
	if loc := text(block(body, "rp-cardProperty-location-txt", "</h2>")); loc != "" {
		parts := strings.Split(loc, ",")
		src["neighbourhood"] = strings.TrimSpace(parts[0])
		if len(parts) > 1 {
			src["city"] = strings.TrimSpace(parts[len(parts)-1])
		}
	}
	for key, cy := range map[string]string{
		"area":          "rp-cardProperty-propertyArea-txt",
		"bedrooms":      "rp-cardProperty-bedroomQuantity-txt",
		"bathrooms":     "rp-cardProperty-bathroomQuantity-txt",
		"parkingSpaces": "rp-cardProperty-parkingSpacesQuantity-txt",
	} {
		b := block(body, cy, "</li>")
		if n := numberRe.FindString(text(spanRe.ReplaceAllString(svgRe.ReplaceAllString(b, ""), ""))); n != "" {
			if v, ok := parseBR(n); ok {
				src[key] = v
			}
		}
	}

	var condo, iptu float64
	if len(paras) > 1 {
		extra := text(paras[1][1])
		condo, _ = money(condoRe, extra)
		iptu, _ = money(iptuRe, extra)
		if condo > 0 {
			src["condo"] = condo
		}
		if iptu > 0 {
			src["iptu"] = iptu
		}
	}
	if rent {
		src["rent"] = price
		src["totalCost"] = price + condo + iptu
	} else {
		src["salePrice"] = price
	}

	if img := imgRe.FindStringSubmatch(body); img != nil {
		src["coverImage"] = html.UnescapeString(img[1])
	}
	if tag := text(block(body, "rp-cardProperty-tag-txt", "</div>")); tag != "" {
		src["tag"] = tag
	}
	return src
}

func cardType(title string) string {
	t := strings.ToLower(title)
	switch {
	case strings.HasPrefix(t, "casa de condom"):
		return "HOUSE_IN_CONDOMINIUM"
	case strings.HasPrefix(t, "casa"):
		return "HOUSE"
	case strings.HasPrefix(t, "studio"), strings.HasPrefix(t, "kitnet"), strings.HasPrefix(t, "quitinete"):
		return "STUDIO_OR_KITCHENETTE"
	}
	return "APARTMENT"
}

func attr(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return html.UnescapeString(m[1])
	}
	return ""
}

// block returns the markup following the data-cy marker up to the closing tag.
func block(body, cy, closeTag string) string {
	i := strings.Index(body, `data-cy="`+cy+`"`)
	if i < 0 {
		return ""
	}
	rest := body[i:]
	if j := strings.Index(rest, closeTag); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.Index(rest, ">"); j >= 0 {
		rest = rest[j+1:]
	}
	return rest
}

func text(s string) string {
	s = html.UnescapeString(tagRe.ReplaceAllString(s, " "))
	return strings.Join(strings.Fields(s), " ")
}

func money(re *regexp.Regexp, s string) (float64, bool) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	return parseBR(m[1])
}

// parseBR parses Brazilian formatted numbers ("1.480", "1.480,50").
func parseBR(s string) (float64, bool) {
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}
