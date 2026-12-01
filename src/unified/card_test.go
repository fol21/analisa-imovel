package unified

import (
	"encoding/json"
	"testing"
)

func TestCardMarshalJSON(t *testing.T) {
	area := 100.0
	bedrooms := 3.0
	rent := 2500.0

	card := Card{
		ID:         "test-123",
		Origin:     "quintoandar",
		Page:       1,
		Position:   1,
		ListingURL: "https://example.com/listing/123",
		CoverImage: "https://example.com/image.jpg",
		Address:    "Rua Test, 123",
		City:       "São Paulo",
		Type:       "APARTMENT",
		Area:       &area,
		Bedrooms:   &bedrooms,
		Rent:       &rent,
		ForRent:    true,
	}

	// Test JSON marshaling
	data, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("Failed to marshal Card: %v", err)
	}

	// Verify we can unmarshal it back
	var unmarshaled Card
	err = json.Unmarshal(data, &unmarshaled)
	if err != nil {
		t.Fatalf("Failed to unmarshal Card: %v", err)
	}

	// Verify critical fields
	if unmarshaled.ID != "test-123" {
		t.Errorf("ID mismatch: got %s, want test-123", unmarshaled.ID)
	}
	if unmarshaled.Origin != "quintoandar" {
		t.Errorf("Origin mismatch: got %s, want quintoandar", unmarshaled.Origin)
	}
	if unmarshaled.Area == nil || *unmarshaled.Area != 100.0 {
		t.Errorf("Area mismatch: got %v, want 100.0", unmarshaled.Area)
	}
}

func TestCardWithNilFields(t *testing.T) {
	card := Card{
		ID:     "test-456",
		Origin: "another-source",
		Page:   2,
		City:   "Rio de Janeiro",
	}

	// Test JSON marshaling with nil optional fields
	data, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("Failed to marshal Card with nil fields: %v", err)
	}

	// Verify we can unmarshal it back
	var unmarshaled Card
	err = json.Unmarshal(data, &unmarshaled)
	if err != nil {
		t.Fatalf("Failed to unmarshal Card with nil fields: %v", err)
	}

	// Verify that nil fields remain nil
	if unmarshaled.Area != nil {
		t.Errorf("Area should be nil, got %v", unmarshaled.Area)
	}
	if unmarshaled.Bedrooms != nil {
		t.Errorf("Bedrooms should be nil, got %v", unmarshaled.Bedrooms)
	}
}

func TestCardWithCollections(t *testing.T) {
	card := Card{
		ID:            "test-789",
		Origin:        "source",
		ListingTags:   []string{"featured", "new"},
		Categories:    []string{"luxury", "apartment"},
		Installations: []string{"pool", "gym"},
		ImageList:     []string{"img1.jpg", "img2.jpg"},
	}

	// Test JSON marshaling with collections
	data, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("Failed to marshal Card with collections: %v", err)
	}

	var unmarshaled Card
	err = json.Unmarshal(data, &unmarshaled)
	if err != nil {
		t.Fatalf("Failed to unmarshal Card with collections: %v", err)
	}

	// Verify collections
	if len(unmarshaled.ListingTags) != 2 {
		t.Errorf("ListingTags length mismatch: got %d, want 2", len(unmarshaled.ListingTags))
	}
	if len(unmarshaled.Categories) != 2 {
		t.Errorf("Categories length mismatch: got %d, want 2", len(unmarshaled.Categories))
	}
	if len(unmarshaled.ImageList) != 2 {
		t.Errorf("ImageList length mismatch: got %d, want 2", len(unmarshaled.ImageList))
	}
}

func TestCardExtraFields(t *testing.T) {
	card := Card{
		ID:     "test-extra",
		Origin: "test",
		Extra: map[string]any{
			"custom_field": "custom_value",
			"numeric":      42,
			"flag":         true,
		},
	}

	// Test JSON marshaling with extra fields
	data, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("Failed to marshal Card with extra fields: %v", err)
	}

	var unmarshaled Card
	err = json.Unmarshal(data, &unmarshaled)
	if err != nil {
		t.Fatalf("Failed to unmarshal Card with extra fields: %v", err)
	}

	// Verify extra fields
	if unmarshaled.Extra == nil {
		t.Fatal("Extra fields should not be nil")
	}
	if val, ok := unmarshaled.Extra["custom_field"]; !ok || val != "custom_value" {
		t.Errorf("Extra field mismatch: got %v, want custom_value", val)
	}
}
