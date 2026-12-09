package agentmanager

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestAgentPackageReadinessStreamsTemplateHashesOutsideTenantTransactions(t *testing.T) {
	source := sourcecheck.Read(t, "package.go")
	readiness := sourcecheck.MethodBody(t, source, "ConfigurationPackageReadiness")
	if !strings.Contains(readiness, "loadAgentPackageReadinessState") || !strings.Contains(readiness, "buildAgentPackageReadiness") {
		t.Fatal("package readiness must load its database snapshot before inspecting template files")
	}

	builder := sourcecheck.FunctionBody(t, source, "buildAgentPackageReadiness")
	if !strings.Contains(builder, "inspectAgentTemplateSHA256") {
		t.Fatal("package readiness must stream template hashes instead of loading every binary into memory")
	}
	for _, forbidden := range []string{"inspectAgentTemplate(ctx", "sha256.Sum256(content)"} {
		if strings.Contains(builder, forbidden) {
			t.Fatalf("package readiness must not retain template binaries in memory: found %s", forbidden)
		}
	}

	loader := sourcecheck.MethodBody(t, source, "loadAgentPackageReadinessState")
	for _, forbidden := range []string{"parseCACertificate", "DecryptWithKeyring", "parsePrivateKey"} {
		if strings.Contains(loader, forbidden) {
			t.Fatalf("CA parsing and decryption must run after the readiness snapshot transaction commits: found %s", forbidden)
		}
	}
}
