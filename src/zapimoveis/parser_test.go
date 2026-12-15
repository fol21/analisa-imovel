package zapimoveis

import (
	"os"
	"strings"
	"testing"
)

const parserFixture = `<ul>
<a title="Apartamento para comprar com 45 m², 1 quarto em Rua A, Botafogo, Rio de Janeiro" data-ds-component="DS-Card" href="https://www.zapimoveis.com.br/imovel/venda-apartamento-id-111/?x=1">
<img src="https://img/a.webp?a=1&amp;b=2"/>
<div data-cy="rp-cardProperty-tag-txt">Destaque</div>
<h2 data-cy="rp-cardProperty-location-txt">Botafogo, Rio de Janeiro</h2>
<p data-cy="rp-cardProperty-street-txt">Rua A</p>
<ul><li data-cy="rp-cardProperty-propertyArea-txt"><h3><span>Tamanho </span><svg><path d="M1"/></svg> 45 m²</h3></li>
<li data-cy="rp-cardProperty-bedroomQuantity-txt"><h3><span>Quartos </span><svg></svg> 1 </h3></li>
<li data-cy="rp-cardProperty-parkingSpacesQuantity-txt"><h3><span>Vagas </span><svg></svg> 2 </h3></li></ul>
<div data-cy="rp-cardProperty-price-txt"><p><span>R$ 870.000</span></p><p>Cond. R$ 600 • IPTU R$ 1.480</p></div>
</a>
<a title="Casa para alugar com 100 m²" data-ds-component="DS-Card" href="https://www.zapimoveis.com.br/imovel/aluguel-casa-id-222/">
<div data-cy="rp-cardProperty-price-txt"><p><span>R$ 3.500/mês</span></p><p>Cond. R$ 500 • IPTU R$ 100</p></div>
</a>
<a title="ad" data-ds-component="DS-Card" href="https://x/imovel/venda-id-333/"><p>no price</p></a>
</ul>`

func TestParseHTML(t *testing.T) {
	cards, err := ParseHTML(strings.NewReader(parserFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("got %d cards, want 2", len(cards))
	}
	s := cards[0].Source
	want := map[string]any{
		"id": "111", "type": "APARTMENT", "salePrice": 870000.0, "area": 45.0, "bedrooms": 1.0,
		"parkingSpaces": 2.0, "condo": 600.0, "iptu": 1480.0, "address": "Rua A",
		"neighbourhood": "Botafogo", "city": "Rio de Janeiro", "forSale": true,
		"coverImage": "https://img/a.webp?a=1&b=2", "tag": "Destaque",
	}
	for k, v := range want {
		if s[k] != v {
			t.Errorf("sale %s = %v, want %v", k, s[k], v)
		}
	}
	r := cards[1].Source
	if r["type"] != "HOUSE" || r["rent"] != 3500.0 || r["totalCost"] != 4100.0 || r["forRent"] != true {
		t.Errorf("unexpected rent card: %v", r)
	}
}

func TestParseHTMLEmpty(t *testing.T) {
	if _, err := ParseHTML(strings.NewReader("<html></html>")); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseSampleFile(t *testing.T) {
	if _, err := os.Stat("../../samples/zapimoveis.html"); err != nil {
		t.Skip("sample not available")
	}
	cards, err := ParseFile("../../samples/zapimoveis.html")
	if err != nil || len(cards) < 20 {
		t.Fatalf("cards=%d err=%v", len(cards), err)
	}
	for _, c := range cards {
		if c.Source["salePrice"] == nil || c.Source["address"] == nil || c.Source["area"] == nil {
			t.Errorf("incomplete card %s: %v", c.ID, c.Source)
		}
	}
}
