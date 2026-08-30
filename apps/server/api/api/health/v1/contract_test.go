package v1

import (
	"reflect"
	"strings"
	"testing"
)

func TestHealthContract(t *testing.T) {
	meta, ok := reflect.TypeOf(HealthReq{}).FieldByName("Meta")
	if !ok {
		t.Fatal("HealthReq is missing g.Meta")
	}
	tag := string(meta.Tag)
	if !strings.Contains(tag, `path:"/health"`) || !strings.Contains(tag, `method:"get"`) {
		t.Fatalf("HealthReq meta = %s", tag)
	}
	status, ok := reflect.TypeOf(HealthRes{}).FieldByName("Status")
	if !ok || status.Tag.Get("json") != "status" {
		t.Fatal("HealthRes.Status must be exposed as status")
	}
}
