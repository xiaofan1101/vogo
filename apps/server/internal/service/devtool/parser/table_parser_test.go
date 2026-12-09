package parser

import "testing"

func TestPgTypeToTsTypePreservesBigIntPrecision(t *testing.T) {
	if got := pgTypeToTsType("bigint"); got != "string" {
		t.Fatalf("bigint must be represented as a string in TypeScript, got %q", got)
	}
	if got := pgTypeToTsType("integer"); got != "number" {
		t.Fatalf("integer must remain a TypeScript number, got %q", got)
	}
}
