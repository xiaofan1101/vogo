package service

import (
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func TestContentAndMemberServicesDoNotDependOnTransportContracts(t *testing.T) {
	for _, fileName := range []string{"cms.go", "member.go"} {
		parsed, err := parser.ParseFile(token.NewFileSet(), fileName, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", fileName, err)
		}
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", fileName, err)
			}
			if strings.HasPrefix(path, "vogo/api/") || path == "github.com/gogf/gf/v2/net/ghttp" {
				t.Errorf("service/%s must not depend on transport contract %q", fileName, path)
			}
		}
	}
}
