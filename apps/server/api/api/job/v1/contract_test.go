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
	if !strings.Contains(tag, `path:"/job/trigger"`) || !strings.Contains(tag, `method:"post"`) {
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

// 修复前开放接口的幂等键允许 128 个字符，服务端拼上 "api:" 和任务 ID 后超过 trigger_key 的列宽；上限与后台手动触发一致。
func TestTriggerRequestIdMatchesManualTriggerLimit(t *testing.T) {
	ctx := context.Background()
	if err := g.Validator().Data(TriggerReq{RequestId: strings.Repeat("键", 64)}).Run(ctx); err != nil {
		t.Fatalf("request id at the limit rejected: %v", err)
	}
	if err := g.Validator().Data(TriggerReq{RequestId: strings.Repeat("r", 65)}).Run(ctx); err == nil {
		t.Fatal("request id longer than 64 characters accepted")
	}
}
