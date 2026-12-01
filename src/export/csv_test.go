package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"testing"

	"analisa-aluguel/src/unified"
)

func TestWriteCSVUsesPortugueseHeadersAndUnifiedFields(t *testing.T) {
	var output bytes.Buffer
	cards := []*unified.Card{{
		ID: "listing-1", Origin: "quintoandar", ListingURL: "https://example.test/1",
		Address: "Rua Um, 10", Neighbourhood: "Centro", RegionName: "Sul", City: "Rio",
		Type: "APARTMENT", Area: float64Ptr(75), Bedrooms: float64Ptr(2),
		Bathrooms: float64Ptr(1), Suites: float64Ptr(1), ParkingSpaces: float64Ptr(1),
		IsFurnished: true, SalePrice: float64Ptr(500000), ForSale: true, Page: 2, Position: 3,
		Extra: map[string]any{"custom_data": map[string]any{"key": "value"}, "custom_note": "extra"},
	}}
	if err := WriteCSV(&output, cards); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(output.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV is missing its UTF-8 BOM")
	}
	records, err := csv.NewReader(bytes.NewReader(output.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("got %d CSV records, want header and one row", len(records))
	}

	got := make(map[string]string, len(records[0]))
	for i, header := range records[0] {
		got[header] = records[1][i]
	}
	for header, want := range map[string]string{
		"ID": "listing-1", "Origem": "quintoandar", "Link do Anúncio": "https://example.test/1",
		"Endereço": "Rua Um, 10", "Bairro": "Centro", "Região": "Sul", "Cidade": "Rio",
		"Tipo": "APARTMENT", "Área (m²)": "75", "Quartos": "2", "Banheiros": "1",
		"Suítes": "1", "Vagas de Garagem": "1", "Mobiliado": "Sim",
		"Preço de Venda (R$)": "500000", "À Venda": "Sim", "Página": "2", "Posição": "3",
		"custom_data": `{"key":"value"}`, "custom_note": "extra",
	} {
		if got[header] != want {
			t.Errorf("%q = %q, want %q", header, got[header], want)
		}
	}
	if got, want := records[0][len(PreferredColumns):], []string{"custom_data", "custom_note"}; len(got) != len(want) ||
		got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("extra headers = %v, want %v", got, want)
	}
}

func TestWriteCSVEmptyCardsWritesHeader(t *testing.T) {
	var output bytes.Buffer
	if err := WriteCSV(&output, nil); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(bytes.NewReader(output.Bytes()[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || len(records[0]) != len(PreferredColumns) {
		t.Fatalf("empty CSV has %d records and %d columns", len(records), len(records[0]))
	}
}

type failAfterFirstWrite struct {
	writes int
}

var errTestWriter = errors.New("write failed")

func (w *failAfterFirstWrite) Write(p []byte) (int, error) {
	w.writes++
	if w.writes > 1 {
		return 0, errTestWriter
	}
	return len(p), nil
}

func TestWriteCSVReturnsWriterError(t *testing.T) {
	writer := &failAfterFirstWrite{}
	err := WriteCSV(writer, []*unified.Card{{ID: "listing-1"}})
	if !errors.Is(err, errTestWriter) {
		t.Fatalf("got error %v, want underlying writer error", err)
	}
}

func float64Ptr(value float64) *float64 {
	return &value
}

func TestCSVFormattingHelpers(t *testing.T) {
	if got := formatStringList(nil); got != "" {
		t.Fatalf("formatStringList(nil) = %q, want empty", got)
	}
	if got := formatFloat(nil); got != "" {
		t.Fatalf("formatFloat(nil) = %q, want empty", got)
	}
	if got := formatFloat(float64Ptr(0)); got != "0" {
		t.Fatalf("formatFloat(0) = %q, want 0", got)
	}
	if got := formatValue(nil); got != "" {
		t.Fatalf("formatValue(nil) = %q, want empty", got)
	}
	for _, tc := range []struct {
		value any
		want  string
	}{
		{value: "text", want: "text"},
		{value: true, want: "Sim"},
		{value: false, want: ""},
		{value: float64(1.5), want: "1.5"},
		{value: int(2), want: "2"},
		{value: []any{"one", "two"}, want: "one|two"},
	} {
		if got := formatValue(tc.value); got != tc.want {
			t.Errorf("formatValue(%#v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}
