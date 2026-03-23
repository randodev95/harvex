package rpc

import "testing"

func TestClassifyAccountFromCode(t *testing.T) {
	tests := []struct {
		code string
		want string
	}{
		{"", AccountKindEOA},
		{"0x", AccountKindEOA},
		{"0X", AccountKindEOA},
		{"  0x  ", AccountKindEOA},
		{"0x00", AccountKindEOA},
		{"0x0000", AccountKindEOA},
		{"0x6080604052", AccountKindContract},
		{"6080604052", AccountKindContract},
	}
	for _, tc := range tests {
		if got := ClassifyAccountFromCode(tc.code); got != tc.want {
			t.Fatalf("ClassifyAccountFromCode(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}
}
