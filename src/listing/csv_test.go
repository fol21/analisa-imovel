package listing

import (
	"testing"
)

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