package localization

import "testing"

func TestHeader(t *testing.T) {
	for field, want := range map[string]string{
		"id":         "ID",
		"sale_price": "Preço de Venda (R$)",
		"area":       "Área (m²)",
		"coverImage": "Imagem Principal",
	} {
		if got := Header(field); got != want {
			t.Errorf("Header(%q) = %q, want %q", field, got, want)
		}
	}
	if got := Header("site_specific_field"); got != "site_specific_field" {
		t.Fatalf("unknown header = %q, want the original field name", got)
	}
}
