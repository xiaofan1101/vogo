package pgmodel

import "testing"

func TestPostgresQualifiedMetadataName(t *testing.T) {
	for input, expected := range map[string]string{
		`public"."tenant_refund`:   `"public"."tenant_refund"`,
		`shared"."sys_cron`:        `"shared"."sys_cron"`,
		`t_123"."sys_user`:         `"t_123"."sys_user"`,
		`tenant_refund`:            `tenant_refund`,
		`public.tenant_refund`:     `public.tenant_refund`,
		`"public"."tenant_refund"`: `"public"."tenant_refund"`,
		`public"."table'`:          `public"."table'`,
	} {
		if got := normalizePostgresMetadataTable(input); got != expected {
			t.Fatalf("%q: got %q, want %q", input, got, expected)
		}
	}
}
