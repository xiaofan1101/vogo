package content

import (
	"os"
	"strings"
	"testing"
)

func TestDocumentListProjectionDoesNotLeakMarkdownBodies(t *testing.T) {
	if fields := cmsDocumentFields(false); strings.Contains(fields, "a.content") || !strings.Contains(fields, "'' AS content") {
		t.Fatalf("tree/search projection must omit Markdown bodies: %s", fields)
	}
	if fields := cmsDocumentFields(true); !strings.Contains(fields, "a.content") {
		t.Fatalf("detail projection must include Markdown body: %s", fields)
	}
}

func TestPublicDocumentQueriesArePublishedTenantScopedAndParameterized(t *testing.T) {
	content, err := os.ReadFile("cms_document.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	for _, expected := range []string{
		"tenantruntime.Service().PublicConfig", "tenancy.Service().WithTenantContext", "Where(\"a.type\", contentschema.DocumentType)",
		`Where("a.status", consts.StatusEnabled)`, `a.content ILIKE ?`, `Where("a.slug", slug)`,
	} {
		if !strings.Contains(source, expected) {
			t.Fatalf("public document contract missing %q", expected)
		}
	}
}
