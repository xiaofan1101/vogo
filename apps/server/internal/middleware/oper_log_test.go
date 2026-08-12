package middleware

import (
	"strings"
	"testing"
)

func TestSanitizeOperationBodyRedactsNestedConfigValuesAndTokens(t *testing.T) {
	body := `{"items":[{"key":"db.password","value":"plain-text"}],"token":"vcfg_secret","grayRule":{"labels":{"region":["sg"]}}}`
	got := sanitizeOperationBody("/api/v1/admin/config-center/items/import", body)
	if strings.Contains(got, "plain-text") || strings.Contains(got, "vcfg_secret") {
		t.Fatalf("sensitive data leaked: %s", got)
	}
	if !strings.Contains(got, "region") {
		t.Fatalf("non-sensitive metadata should remain auditable: %s", got)
	}
}

func TestSanitizeOperationBodyKeepsOrdinaryValueFieldsOutsideConfigCenter(t *testing.T) {
	body := `{"value":"visible","password":"hidden"}`
	got := sanitizeOperationBody("/api/v1/admin/example/edit", body)
	if !strings.Contains(got, "visible") || strings.Contains(got, "hidden") {
		t.Fatalf("unexpected sanitization result: %s", got)
	}
}
