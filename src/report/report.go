// Package report renders metrics as a self-contained HTML report.
package report

import (
	"fmt"
	"html/template"
	"io"
	"strconv"
	"strings"

	"analisa-aluguel/src/metrics"
	"analisa-aluguel/src/quintoandar"
)

type item struct {
	Label, Value string
	Count        int
}

type page struct {
	Location, Site, Context, Types, Status, PriceLabel string
	Collected, APITotal, PriceCount                    int
	Averages, Prices, Filters                          []item
	Cheapest                                           []metrics.CheapestListing
	HasPerSite                                         bool
	PerSiteReports                                     map[string]page
}

// WriteHTML writes a Portuguese, grayscale HTML report from the same data as the metrics JSON.
func WriteHTML(w io.Writer, data metrics.Report) error {
	p := page{
		Location:   data.Flags["slug"],
		Site:       data.Flags["site"],
		Context:    data.Flags["context"],
		Types:      data.Flags["types"],
		Status:     "Não parcial",
		Collected:  data.Collected,
		APITotal:   data.APITotal,
		PriceCount: data.Prices.Count,
		PriceLabel: data.Prices.Field,
		Cheapest:   data.Cheapest,
		HasPerSite: len(data.PerSite) > 0,
	}
	if data.Partial {
		p.Status = "Parcial"
	}
	switch strings.ToUpper(p.Context) {
	case "SALE":
		p.Context = "Venda"
	case "RENT":
		p.Context = "Aluguel"
	}
	switch data.Prices.Field {
	case "salePrice":
		p.PriceLabel = "Preço de venda"
	case "totalCost":
		p.PriceLabel = "Custo total"
	}

	// Populate main averages and prices
	for _, field := range []struct{ key, label, unit string }{
		{"area", "Área", "m²"},
		{"bedrooms", "Quartos", "quartos"},
		{"bathrooms", "Banheiros", "banheiros"},
		{"suites", "Suítes", "suítes"},
		{"parkingSpaces", "Vagas de garagem", "vagas"},
	} {
		avg := data.Averages[field.key]
		value := "Não disponível"
		if avg.Value != nil {
			value = decimal(*avg.Value) + " " + field.unit
		}
		p.Averages = append(p.Averages, item{Label: field.label, Value: value, Count: avg.Count})
	}
	for _, percentile := range []struct {
		label string
		value *float64
	}{
		{"Média", data.Prices.Average},
		{"50% (mediana)", data.Prices.P50},
		{"90%", data.Prices.P90},
		{"95%", data.Prices.P95},
		{"99%", data.Prices.P99},
	} {
		value := "Não disponível"
		if percentile.value != nil {
			value = "R$ " + decimal(*percentile.value)
		}
		p.Prices = append(p.Prices, item{Label: percentile.label, Value: value})
	}

	// Populate per-site reports if available
	if p.HasPerSite {
		p.PerSiteReports = make(map[string]page)
		for siteKey, siteData := range data.PerSite {
			siteCtx := data.Flags["context"]
			switch strings.ToUpper(siteCtx) {
			case "SALE":
				siteCtx = "Venda"
			case "RENT":
				siteCtx = "Aluguel"
			}
			sitePriceLabel := siteData.Prices.Field
			switch siteData.Prices.Field {
			case "salePrice":
				sitePriceLabel = "Preço de venda"
			case "totalCost":
				sitePriceLabel = "Custo total"
			}

			sitePage := page{
				Location:   data.Flags["slug"],
				Site:       siteKey,
				Context:    siteCtx,
				Types:      data.Flags["types"],
				Collected:  siteData.Collected,
				APITotal:   siteData.APITotal,
				PriceCount: siteData.Prices.Count,
				PriceLabel: sitePriceLabel,
				Cheapest:   siteData.Cheapest,
			}

			for _, field := range []struct{ key, label, unit string }{
				{"area", "Área", "m²"},
				{"bedrooms", "Quartos", "quartos"},
				{"bathrooms", "Banheiros", "banheiros"},
				{"suites", "Suítes", "suítes"},
				{"parkingSpaces", "Vagas de garagem", "vagas"},
			} {
				avg := siteData.Averages[field.key]
				value := "Não disponível"
				if avg.Value != nil {
					value = decimal(*avg.Value) + " " + field.unit
				}
				sitePage.Averages = append(sitePage.Averages, item{Label: field.label, Value: value, Count: avg.Count})
			}

			for _, percentile := range []struct {
				label string
				value *float64
			}{
				{"Média", siteData.Prices.Average},
				{"50% (mediana)", siteData.Prices.P50},
				{"90%", siteData.Prices.P90},
				{"95%", siteData.Prices.P95},
				{"99%", siteData.Prices.P99},
			} {
				value := "Não disponível"
				if percentile.value != nil {
					value = "R$ " + decimal(*percentile.value)
				}
				sitePage.Prices = append(sitePage.Prices, item{Label: percentile.label, Value: value})
			}

			p.PerSiteReports[siteKey] = sitePage
		}
	}
	for _, filter := range []struct{ key, label, unit string }{
		{"price", "Preço", "R$"},
		{"area", "Área", "m²"},
		{"bedrooms", "Quartos", "quartos"},
		{"bathrooms", "Banheiros", "banheiros"},
		{"suites", "Suítes", "suítes"},
		{"parking", "Vagas de garagem", "vagas"},
	} {
		raw := data.Flags[filter.key]
		if raw == "" {
			continue
		}
		r, err := quintoandar.ParseRange(raw)
		if err != nil {
			return fmt.Errorf("invalid %s filter: %w", filter.key, err)
		}
		format := func(v *float64) string {
			if filter.unit == "R$" {
				return "R$ " + decimal(*v)
			}
			return decimal(*v) + " " + filter.unit
		}
		var value string
		switch {
		case r.Min != nil && r.Max != nil && *r.Min == *r.Max:
			value = format(r.Min)
		case r.Min != nil && r.Max != nil:
			value = format(r.Min) + " a " + format(r.Max)
		case r.Min != nil:
			value = "A partir de " + format(r.Min)
		case r.Max != nil:
			value = "Até " + format(r.Max)
		default:
			return fmt.Errorf("invalid %s filter %q: no bounds", filter.key, raw)
		}
		p.Filters = append(p.Filters, item{Label: filter.label, Value: value})
	}
	return reportTemplate.Execute(w, p)
}

func decimal(value float64) string {
	s := strconv.FormatFloat(value, 'f', 2, 64)
	integer, fraction, _ := strings.Cut(s, ".")
	sign := ""
	if strings.HasPrefix(integer, "-") {
		sign, integer = "-", integer[1:]
	}
	for i := len(integer) - 3; i > 0; i -= 3 {
		integer = integer[:i] + "." + integer[i:]
	}
	return sign + integer + "," + fraction
}

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"brl": func(value float64) string { return "R$ " + decimal(value) },
}).Parse(`<!DOCTYPE html>
<html lang="pt-BR">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Relatório de análise imobiliária</title>
<style>
* { box-sizing: border-box; }
body { margin: 0; background: #f5f5f5; color: #333; font: 16px/1.5 sans-serif; }
main { max-width: 900px; margin: auto; padding: 20px; }
header, section { padding: 24px; margin-bottom: 20px; border-radius: 8px; }
header { background: #333; color: #fff; }
section { background: #fff; }
h1, h2, h3, p { margin: 0 0 12px; }
h2 { color: #444; font-size: 1.25rem; }
h3 { color: #555; font-size: 1.1rem; margin-top: 20px; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px; }
.card { background: #f5f5f5; border-left: 4px solid #707070; padding: 12px; overflow-wrap: anywhere; }
.label { color: #555; font-size: .85rem; }
.value { font-size: 1.3rem; font-weight: bold; }
.note { color: #555; font-size: .85rem; }
dl { display: grid; grid-template-columns: max-content 1fr; gap: 8px 20px; }
dd { margin: 0; overflow-wrap: anywhere; }
.per-site { margin-top: 20px; border-top: 2px solid #ddd; padding-top: 20px; }
.per-site-header { color: #666; font-weight: bold; margin-bottom: 12px; }
.table-wrap { overflow-x: auto; }
table { width: max-content; border-collapse: collapse; margin-top: 8px; }
th, td { padding: 8px; border-bottom: 1px solid #ddd; text-align: left; vertical-align: top; }
th { color: #555; background: #f5f5f5; }
a { color: #333; }
@media (max-width: 480px) { dl { grid-template-columns: 1fr; gap: 2px; } dd { margin-bottom: 8px; } }
</style>
</head>
<body><main>
<header><h1>Relatório de análise imobiliária</h1>{{if .Location}}<p>Localização: {{.Location}}</p>{{end}}</header>
<section><h2>Resumo da coleta</h2><div class="grid">
<div class="card"><div class="label">Imóveis coletados</div><div class="value">{{.Collected}} imóveis</div></div>
<div class="card"><div class="label">Total informado pela API</div><div class="value">{{.APITotal}} imóveis</div></div>
<div class="card"><div class="label">Resultado</div><div class="value">{{.Status}}</div></div>
</div></section>
<section><h2>Características médias por imóvel</h2><div class="grid">
{{range .Averages}}<div class="card"><div class="label">{{.Label}}</div><div class="value">{{.Value}}</div><div class="note">Amostra: {{.Count}} imóveis</div></div>{{end}}
</div>{{if .HasPerSite}}<div class="per-site"><div class="per-site-header">Dados consolidados de múltiplos sites</div></div>{{end}}</section>
<section><h2>Média e percentis de {{.PriceLabel}}</h2><p class="note">Amostra: {{.PriceCount}} imóveis com preço disponível.</p><div class="grid">
{{range .Prices}}<div class="card"><div class="label">{{.Label}}</div><div class="value">{{.Value}}</div></div>{{end}}
</div><p class="note">A média é aritmética; os percentis usam interpolação linear sobre os preços disponíveis.</p>{{if .HasPerSite}}<div class="per-site"><div class="per-site-header">Dados consolidados de múltiplos sites</div></div>{{end}}</section>
{{if .Cheapest}}<section><h2>Top 10 mais baratos</h2><div class="table-wrap"><table>
<thead><tr><th>Posição</th><th>Preço</th><th>Imóvel</th><th>Origem</th><th>Área</th><th>Quartos</th><th>Banheiros</th><th>Suítes</th><th>Vagas</th></tr></thead>
<tbody>{{range .Cheapest}}<tr>
<td>{{.Rank}}</td><td>{{brl .Price}}</td>
<td>{{if .ListingURL}}<a href="{{.ListingURL}}">{{else}}<span>{{end}}{{if .Address}}{{.Address}}{{else}}{{if .Neighbourhood}}{{.Neighbourhood}}{{else}}{{if .City}}{{.City}}{{else}}{{.ID}}{{end}}{{end}}{{end}}{{if .ListingURL}}</a>{{else}}</span>{{end}}</td>
<td>{{.Origin}}</td><td>{{if .Area}}{{.Area}}{{else}}-{{end}}</td><td>{{if .Bedrooms}}{{.Bedrooms}}{{else}}-{{end}}</td><td>{{if .Bathrooms}}{{.Bathrooms}}{{else}}-{{end}}</td><td>{{if .Suites}}{{.Suites}}{{else}}-{{end}}</td><td>{{if .ParkingSpaces}}{{.ParkingSpaces}}{{else}}-{{end}}</td>
</tr>{{end}}</tbody>
</table></div></section>{{else}}<section><h2>Top 10 mais baratos</h2><p>Não disponível.</p></section>{{end}}
{{if .HasPerSite}}{{range $siteName, $siteData := .PerSiteReports}}<section><h2>Métricas do site: {{$siteName}}</h2><div class="grid">
<div class="card"><div class="label">Imóveis coletados</div><div class="value">{{$siteData.Collected}} imóveis</div></div>
<div class="card"><div class="label">Total informado pela API</div><div class="value">{{$siteData.APITotal}} imóveis</div></div>
</div><h3>Características médias</h3><div class="grid">
{{range $siteData.Averages}}<div class="card"><div class="label">{{.Label}}</div><div class="value">{{.Value}}</div><div class="note">Amostra: {{.Count}} imóveis</div></div>{{end}}
</div><h3>Média e percentis de {{$siteData.PriceLabel}}</h3><p class="note">Amostra: {{$siteData.PriceCount}} imóveis com preço disponível.</p><div class="grid">
{{range $siteData.Prices}}<div class="card"><div class="label">{{.Label}}</div><div class="value">{{.Value}}</div></div>{{end}}
</div>{{if $siteData.Cheapest}}<h3>Top 10 mais baratos</h3><div class="table-wrap"><table>
<thead><tr><th>Posição</th><th>Preço</th><th>Imóvel</th><th>Área</th><th>Quartos</th><th>Banheiros</th><th>Suítes</th><th>Vagas</th></tr></thead>
<tbody>{{range $siteData.Cheapest}}<tr>
<td>{{.Rank}}</td><td>{{brl .Price}}</td>
<td>{{if .ListingURL}}<a href="{{.ListingURL}}">{{else}}<span>{{end}}{{if .Address}}{{.Address}}{{else}}{{if .Neighbourhood}}{{.Neighbourhood}}{{else}}{{if .City}}{{.City}}{{else}}{{.ID}}{{end}}{{end}}{{end}}{{if .ListingURL}}</a>{{else}}</span>{{end}}</td>
<td>{{if .Area}}{{.Area}}{{else}}-{{end}}</td><td>{{if .Bedrooms}}{{.Bedrooms}}{{else}}-{{end}}</td><td>{{if .Bathrooms}}{{.Bathrooms}}{{else}}-{{end}}</td><td>{{if .Suites}}{{.Suites}}{{else}}-{{end}}</td><td>{{if .ParkingSpaces}}{{.ParkingSpaces}}{{else}}-{{end}}</td>
</tr>{{end}}</tbody>
</table></div>{{end}}</section>{{end}}{{end}}
<section><h2>Parâmetros da busca</h2><dl>
{{if .Site}}<dt>Site</dt><dd>{{.Site}}</dd>{{end}}
{{if .Context}}<dt>Contexto</dt><dd>{{.Context}}</dd>{{end}}
{{if .Types}}<dt>Tipos de imóvel</dt><dd>{{.Types}}</dd>{{end}}
{{range .Filters}}<dt>{{.Label}}</dt><dd>{{.Value}}</dd>{{end}}
</dl></section>
</main></body></html>
`))
