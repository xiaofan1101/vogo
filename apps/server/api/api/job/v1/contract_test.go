package v1

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

func TestPublicJobTriggerContract(t *testing.T) {
	meta, ok := reflect.TypeOf(TriggerReq{}).FieldByName("Meta")
	if !ok {
		t.Fatal("TriggerReq is missing g.Meta")
	}
	tag := string(meta.Tag)
	if !strings.Contains(tag, `path:"/job/v1/trigger"`) || !strings.Contains(tag, `method:"post"`) {
		t.Fatalf("TriggerReq meta = %s", tag)
	}
	field, ok := reflect.TypeOf(TriggerRes{}).FieldByName("ExecutionId")
	if !ok || !strings.Contains(field.Tag.Get("json"), ",string") {
		t.Fatal("TriggerRes.ExecutionId must serialize as a JSON string")
	}
	if math.MaxInt64 <= 0 {
		t.Fatal("test assumption failed")
	}
}

func TestTriggerParamsUseSerializedByteServiceValidation(t *testing.T) {
	field, ok := reflect.TypeOf(TriggerReq{}).FieldByName("Params")
	if !ok || strings.Contains(field.Tag.Get("v"), "length:") {
		t.Fatalf("trigger parameter maps must not use string-length validation: %s", field.Tag.Get("v"))
	}
	request := TriggerReq{RequestId: "request-1", Params: map[string]any{"payload": strings.Repeat("x", 2048)}}
	if err := g.Validator().Data(request).Run(context.Background()); err != nil {
		t.Fatalf("valid trigger params below the service byte limit rejected: %v", err)
	}
}
