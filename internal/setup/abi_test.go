package setup

import "testing"

func TestValidateABIJSON(t *testing.T) {
	if err := ValidateABIJSON([]byte(`[{"type":"function","name":"foo"}]`)); err != nil {
		t.Fatalf("expected valid abi: %v", err)
	}
	if err := ValidateABIJSON([]byte(`{}`)); err == nil {
		t.Fatal("expected error for object")
	}
	if err := ValidateABIJSON([]byte(`[]`)); err == nil {
		t.Fatal("expected error for empty array")
	}
	if err := ValidateABIJSON([]byte(`not json`)); err == nil {
		t.Fatal("expected error for invalid json")
	}
}
