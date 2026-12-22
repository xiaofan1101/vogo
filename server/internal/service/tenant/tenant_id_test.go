package tenant

import (
	"strings"
	"testing"

	tenantvalidation "vogo/internal/library/tenancy/validation"
)

// 系统生成的租户号是 10 位，只用小写字母和数字里不容易看错的 31 个字符，符合租户号的格式规则，每次都不一样。
func TestGenerateTenantIdUsesUnambiguousCharacters(t *testing.T) {
	if len(tenantIdAlphabet) != 31 || strings.ContainsAny(tenantIdAlphabet, "0o1li") {
		t.Fatalf("alphabet must be the 31 unambiguous characters, got %q", tenantIdAlphabet)
	}
	seen := map[string]bool{}
	for range 200 {
		id, err := generateTenantId()
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 10 || strings.Trim(id, tenantIdAlphabet) != "" {
			t.Fatalf("generated tenant id %q must be 10 characters from the alphabet", id)
		}
		if err = tenantvalidation.ValidateTenantId(id); err != nil {
			t.Fatalf("generated tenant id %q must pass the tenant id rule: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("generated tenant id %q repeated", id)
		}
		seen[id] = true
	}
}
