package content

import (
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestSiteSectionSaveIgnoresCreatorDataScope(t *testing.T) {
	source := sourcecheck.Read(t, "site.go")
	for _, method := range []string{"SiteGet", "SiteSectionSave", "SiteSeoSave", "SiteAppearanceSave"} {
		body := sourcecheck.MethodBody(t, source, method)
		if strings.Contains(body, "DataScope") {
			t.Fatalf("%s must be governed by cms:site permissions only, not creator data scope", method)
		}
		if !strings.Contains(body, "WithTenantContext") {
			t.Fatalf("%s must run inside the trusted tenant transaction", method)
		}
	}
}
