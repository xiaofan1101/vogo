package repocheck

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestPublicLocatorsContainRoutingDataOnly(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../../manifest/sql/public.sql")
		for table, required := range map[string][]string{
			"agent_identity_locator":  {"token_id", "tenant_id", "runtime_environment_id", "node_id", "agent_type", "status"},
			"open_api_access_locator": {"key_id", "tenant_id", "record_id", "kind"},
		} {
			re := regexp.MustCompile(`(?is)CREATE TABLE public\.` + table + `\s*\((.*?)\);`)
			match := re.FindStringSubmatch(publicSQL)
			t.Assert(len(match), 2)
			definition := strings.ToLower(match[1])
			for _, column := range required {
				t.Assert(strings.Contains(definition, column), true)
			}
			for _, forbidden := range []string{"secret", "token_hash", "credential", "payload"} {
				t.Assert(strings.Contains(definition, forbidden), false)
			}
		}
	})
}

func TestAgentCredentialAndCAPrivateKeyStorageContracts(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		publicSQL := readInitSQL(t, "../../../manifest/sql/public.sql")
		sharedSQL := strings.ToLower(readInitSQL(t, "../../../manifest/sql/shared.sql"))
		t.Assert(strings.Contains(publicSQL, "chk_agent_identity_locator_status CHECK (status IN ('active', 'disabled', 'revoked'))"), true)
		for _, required := range []string{
			"secret_hash character varying", "private_key_ciphertext jsonb not null",
			"chk_agent_certificate_authority_ciphertext",
		} {
			t.Assert(strings.Contains(sharedSQL, required), true)
		}
		for _, forbidden := range []string{"private_key_pem", "api_token_plain", "secret_plain"} {
			t.Assert(strings.Contains(sharedSQL, forbidden), false)
		}
	})
}
