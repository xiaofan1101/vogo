package identity

import (
	"testing"

	"vogo/internal/security/directory"
)

func TestSAMLSigningCertChangeIsDetected(t *testing.T) {
	config := func(cert string) directory.Config {
		return directory.Config{Kind: "saml", Federation: &directory.FederationConfig{SAML: directory.SAMLConfig{IDPCert: cert}}}
	}
	if samlSigningCertChanged(config("CERT-A"), config(" CERT-A\n")) {
		t.Fatal("whitespace around the same certificate is not a change")
	}
	if !samlSigningCertChanged(config("CERT-A"), config("CERT-B")) {
		t.Fatal("replacing the IdP signing certificate must be detected")
	}
	if samlSigningCertChanged(directory.Config{Kind: "oidc"}, directory.Config{Kind: "oidc"}) {
		t.Fatal("non-SAML sources have no IdP signing certificate")
	}
}
