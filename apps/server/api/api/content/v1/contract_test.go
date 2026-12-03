package v1

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestPublicContentContractOwnsAllResponseTypes(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		if pkg := typ.PkgPath(); strings.HasPrefix(pkg, "vogo/") && pkg != "vogo/api/api/content/v1" {
			t.Fatalf("public content depends on non-public response type %s", typ)
		}
		switch typ.Kind() {
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				visit(typ.Field(i).Type)
			}
		case reflect.Pointer, reflect.Slice, reflect.Array:
			visit(typ.Elem())
		case reflect.Map:
			visit(typ.Key())
			visit(typ.Elem())
		}
	}
	for _, response := range []any{PortalSiteConfigRes{}, PortalHomeRes{}, PortalArticleListRes{}, PortalArticleDetailRes{}, PortalLegalRes{}, PortalLegalVersionsRes{}} {
		visit(reflect.TypeOf(response))
	}
}

// 官网接口匿名可调用，租户、域名、关键字和文章标识都按列宽限长。
func TestPortalContentRequestsBoundAnonymousInput(t *testing.T) {
	ctx := context.Background()
	valid := PortalArticleListReq{TenantId: strings.Repeat("t", 32), Host: strings.Repeat("h", 255), Page: 1, PageSize: 10, Keyword: strings.Repeat("k", 100)}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("article list at every limit rejected: %v", err)
	}
	for _, kind := range []string{"terms", "privacy"} {
		if err := g.Validator().Data(PortalLegalReq{TenantId: strings.Repeat("t", 32), Host: strings.Repeat("h", 255), Kind: kind}).Run(ctx); err != nil {
			t.Fatalf("legal document %s at every limit rejected: %v", kind, err)
		}
	}
	for name, req := range map[string]any{
		"tenant":     PortalSiteConfigReq{TenantId: strings.Repeat("t", 33)},
		"host":       PortalHomeReq{Host: strings.Repeat("h", 256)},
		"keyword":    PortalArticleListReq{Page: 1, PageSize: 10, Keyword: strings.Repeat("k", 101)},
		"slug":       PortalArticleDetailReq{Slug: strings.Repeat("s", 221)},
		"legal":      PortalLegalReq{Kind: "cookies"},
		"legal host": PortalLegalVersionsReq{Host: strings.Repeat("h", 256)},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit accepted", name)
		}
	}
}
