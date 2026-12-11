package apitoken_test

import (
	"strings"
	"testing"

	"family-resource-management/pkg/apitoken"
)

func TestGenerateAndHash(t *testing.T) {
	plain, hash, prefix, err := apitoken.Generate()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	if !strings.HasPrefix(plain, "frm_") {
		t.Fatalf("token = %q, want frm_ prefix", plain)
	}
	if hash != apitoken.Hash(plain) {
		t.Fatalf("hash does not match Hash(plain)")
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64", len(hash))
	}
	if prefix != plain[:12] {
		t.Fatalf("prefix = %q, want %q", prefix, plain[:12])
	}
}

func TestGenerateProducesDistinctTokens(t *testing.T) {
	first, _, _, err := apitoken.Generate()
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	second, _, _, err := apitoken.Generate()
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if first == second {
		t.Fatal("generated tokens must differ")
	}
}
