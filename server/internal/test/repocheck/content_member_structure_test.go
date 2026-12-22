package repocheck

import (
	"go/parser"
	"strconv"
	"strings"
	"testing"
	"vogo/internal/test/sourcecheck"
)

func TestContentAndMemberServicesDoNotDependOnTransportContracts(t *testing.T) {
	for _, fileName := range []string{"../../service/content", "../../service/member"} {
		parsed := sourcecheck.ParsePackage(t, fileName, parser.ImportsOnly)
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", fileName, err)
			}
			if strings.HasPrefix(path, "vogo/api/") || path == "github.com/gogf/gf/v2/net/ghttp" {
				t.Errorf("%s must not depend on transport contract %q", fileName, path)
			}
		}
	}
}
