package v1

import (
	"reflect"
	"strings"
	"testing"
)

func TestHealthContract(t *testing.T) {
	for _, tc := range []struct {
		req  any
		path string
	}{
		{HealthReq{}, `path:"/health"`},
		{LiveReq{}, `path:"/health/live"`},
	} {
		meta, ok := reflect.TypeOf(tc.req).FieldByName("Meta")
		if !ok {
			t.Fatalf("%T is missing g.Meta", tc.req)
		}
		tag := string(meta.Tag)
		if !strings.Contains(tag, tc.path) || !strings.Contains(tag, `method:"get"`) {
			t.Fatalf("%T meta = %s", tc.req, tag)
		}
	}
	for _, tc := range []struct {
		res    any
		fields map[string]string
	}{
		{HealthRes{}, map[string]string{"Status": "status", "Checks": "checks"}},
		{HealthChecks{}, map[string]string{"Database": "database", "Redis": "redis", "MasterKey": "masterKey"}},
		{LiveRes{}, map[string]string{"Status": "status"}},
	} {
		typ := reflect.TypeOf(tc.res)
		if typ.NumField() != len(tc.fields) {
			t.Fatalf("%T must only expose %v", tc.res, tc.fields)
		}
		for name, json := range tc.fields {
			field, ok := typ.FieldByName(name)
			if !ok || field.Tag.Get("json") != json {
				t.Fatalf("%T.%s must be exposed as %s", tc.res, name, json)
			}
		}
	}
}
