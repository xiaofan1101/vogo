package content

import (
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
