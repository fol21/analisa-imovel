package input

import "testing"

func TestRangeIsZero(t *testing.T) {
	value := 0.0
	for _, tc := range []struct {
		name string
		rng  Range
		want bool
	}{
		{name: "both bounds absent", rng: Range{}, want: true},
		{name: "minimum set to zero", rng: Range{Min: &value}, want: false},
		{name: "maximum set", rng: Range{Max: &value}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rng.IsZero(); got != tc.want {
				t.Fatalf("IsZero() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRangeContainsValue(t *testing.T) {
	min, max := 10.0, 20.0
	for _, tc := range []struct {
		name  string
		rng   Range
		value float64
		want  bool
	}{
		{name: "inside bounds", rng: Range{Min: &min, Max: &max}, value: 15, want: true},
		{name: "inclusive minimum", rng: Range{Min: &min, Max: &max}, value: 10, want: true},
		{name: "inclusive maximum", rng: Range{Min: &min, Max: &max}, value: 20, want: true},
		{name: "below minimum", rng: Range{Min: &min}, value: 9, want: false},
		{name: "above maximum", rng: Range{Max: &max}, value: 21, want: false},
		{name: "unbounded", rng: Range{}, value: -100, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rng.ContainsValue(tc.value); got != tc.want {
				t.Fatalf("ContainsValue(%v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
