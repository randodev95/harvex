package setup

import (
	"strings"
	"testing"
)

func TestPrompterReadsValues(t *testing.T) {
	in := strings.NewReader("\n5432\ny\n")
	out := &strings.Builder{}
	p := NewPrompter(in, out)

	s, err := p.AskString("host", "127.0.0.1", true)
	if err != nil {
		t.Fatal(err)
	}
	if s != "127.0.0.1" {
		t.Fatalf("expected default host, got %q", s)
	}
	n, err := p.AskInt("port", 1111, 1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 5432 {
		t.Fatalf("expected 5432, got %d", n)
	}
	b, err := p.AskBool("fetch logs", false)
	if err != nil {
		t.Fatal(err)
	}
	if !b {
		t.Fatalf("expected true")
	}
}

func TestAddressValidation(t *testing.T) {
	if !IsLikelyEVMAddress("0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045") {
		t.Fatal("expected valid address")
	}
	if IsLikelyEVMAddress("abc") {
		t.Fatal("expected invalid short address")
	}
}
