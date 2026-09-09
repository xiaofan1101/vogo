package system

import (
	"encoding/json"
	"testing"

	api "vogo/api/admin/system"
	"vogo/internal/security/directory"
)

func TestIdentityOrganizationConfigurationDTO(t *testing.T) {
	cfg := directory.Config{Organization: &directory.OrganizationConfig{Mode: "independent", Mappings: []directory.OrganizationMapping{}}}
	dto, err := identityDTO[api.IdentityConnectionConfig](cfg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}
	var decoded directory.Config
	if err = json.Unmarshal(raw, &decoded); err != nil || decoded.Organization == nil || decoded.Organization.Mappings == nil {
		t.Fatalf("directory organization shape lost on API response: %s, %v", raw, err)
	}
	dto, err = identityDTO[api.IdentityConnectionConfig](directory.Config{Kind: "oidc"})
	if err != nil || dto.Organization != nil {
		t.Fatalf("login-only source gained organization configuration: %+v, %v", dto, err)
	}
}
