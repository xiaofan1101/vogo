package packed

import (
	"os"
	"testing"

	"github.com/gogf/gf/v2/os/gres"
)

func TestEmbeddedAdminFrontend(t *testing.T) {
	if os.Getenv("VOGO_VERIFY_PACKED_FRONTEND") != "1" {
		t.Skip("set VOGO_VERIFY_PACKED_FRONTEND=1 while the release resource is packed")
	}
	const indexPath = "resource/public/admin/index.html"
	if !gres.Contains(indexPath) {
		t.Fatalf("GoFrame resource %q is missing", indexPath)
	}
	if len(gres.GetContent(indexPath)) == 0 {
		t.Fatalf("GoFrame resource %q is empty", indexPath)
	}
}
