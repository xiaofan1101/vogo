package v1

import (
	"reflect"
	"testing"
)

// Public auth contracts own every nested type. Internal field additions must
// not silently become API responses or generated OpenAPI properties.
func TestAuthResponseTypesBelongToAPI(t *testing.T) {
	roots := []any{AuthOptionsRes{}, AuthStartRes{}, AuthCompleteRes{}, AuthSecurityRes{}, SMSSendRes{}, SMSVerifyRes{}, QRRes{}}
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		if typ.PkgPath() == "vogo/internal/model" {
			t.Errorf("internal model exposed: %s", typ)
		}
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			visit(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				visit(typ.Field(i).Type)
			}
		}
	}
	for _, root := range roots {
		visit(reflect.TypeOf(root))
	}
}
