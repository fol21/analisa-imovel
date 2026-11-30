package listing

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestWriteCSV(t *testing.T) {
	cards := []Card{{ID: "1", Origin: "TRANSACTIONAL", Position: 0, Source: map[string]any{
		"id": float64(1), "address": "Rua, \"A\"", "imageList": []any{"a.jpg", "b.jpg"},
		"amenities": []any{"X", "Y"}, "salePrice": float64(500000), "extra": "z",
	}}}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, cards, Options{ListingURL: func(id string) string { return "https://www.quintoandar.com.br/imovel/" + id + "/comprar" }, ImageURL: func(n string) string { return "https://www.quintoandar.com.br/img/crop/landscape/540x360/" + n }}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("recs=%d err=%v", len(recs), err)
	}
	got := map[string]string{}
	for i, h := range recs[0] {
		got[h] = recs[1][i]
	}
	if got["address"] != `Rua, "A"` || got["amenities"] != "X|Y" || got["extra"] != "z" ||
		got["salePrice"] != "500000" || got["listing_url"] != "https://www.quintoandar.com.br/imovel/1/comprar" ||
		!strings.HasSuffix(got["imageList"], "/b.jpg") || !strings.Contains(got["imageList"], "|https://") {
		t.Fatalf("unexpected row: %v", got)
	}
}

func TestScalarArraysAreLossless(t *testing.T) {
	if got := Scalar([]any{"a|b", "c"}); got != `["a|b","c"]` {
		t.Fatalf("array with pipe must be JSON, got %s", got)
	}
	if got := Scalar([]any{nil, "c"}); got != `[null,"c"]` {
		t.Fatalf("array with null must be JSON, got %s", got)
	}
	if got := Scalar([]any{"a", "b"}); got != "a|b" {
		t.Fatalf("plain array should stay pipe-joined, got %s", got)
	}
}

func TestCSVDefaultLinksAndNumericArrays(t *testing.T) {
	cards := []Card{{ID: "1", Source: map[string]any{
		"coverImage": "photo.jpg", "imageList": []any{"one.jpg", "two.jpg"},
		"amenities": []any{true, 2.5}, "nested": map[string]any{"value": 1.0},
	}}}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, cards, Options{}); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(bytes.NewReader(buf.Bytes()[3:])).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("records = %v, error = %v", recs, err)
	}
	got := map[string]string{}
	for i, name := range recs[0] {
		got[name] = recs[1][i]
	}
	if got["listing_url"] != "" || got["coverImage"] != "photo.jpg" ||
		got["imageList"] != "one.jpg|two.jpg" || got["amenities"] != "true|2.5" ||
		got["nested"] != `{"value":1}` {
		t.Fatalf("unexpected row: %v", got)
	}
}
