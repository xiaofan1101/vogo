package v1

import (
	"reflect"
	"strings"
	"testing"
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
	for _, response := range []any{PortalSiteConfigRes{}, PortalHomeRes{}, PortalArticleListRes{}, PortalArticleDetailRes{}} {
		visit(reflect.TypeOf(response))
	}
}
