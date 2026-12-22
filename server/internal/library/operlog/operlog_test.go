package operlog

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/inputerror"
)

// 业务只能把变更交给经过操作日志中间件的请求：动手前用 Require 确认，拿不到本次请求的记录时拒绝，不能悄悄漏记。
func TestRequireRejectsCallsOutsideAnAuditedRequest(t *testing.T) {
	message, ok := inputerror.Message(Require(context.Background()))
	if !ok || message.Key != "access.audit_unavailable" {
		t.Fatalf("require outside a request = %v, want access.audit_unavailable", message)
	}
	// 漏了 Require 时交付不会出错崩溃，只记服务器日志。
	Record(context.Background(), "tenant", "update", "acme", nil, nil)
}

// 一次请求可以改多个对象：变更按交付顺序累积，对象编号去重后保持顺序，供按对象查询。
func TestRecordCollectsEveryChangeOfTheRequest(t *testing.T) {
	ctx, recorder := WithRecorder(context.Background(), 0)
	if err := Require(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"b", "a", "b"} {
		Record(ctx, "tenant_package", "status", id, nil, map[string]any{"status": 1})
	}

	changes := recorder.Changes()
	if len(changes) != 3 || changes[0].Type != "tenant_package" || changes[0].Action != "status" || string(changes[0].After) != `{"status":1}` || changes[0].Before != nil {
		t.Fatalf("changes = %+v", changes)
	}
	if ids := TargetIds(changes); !slices.Equal(ids, []string{"b", "a"}) {
		t.Fatalf("target ids = %v, want unique ids in order", ids)
	}
	encoded, err := json.Marshal(changes[0])
	if err != nil || string(encoded) != `{"type":"tenant_package","id":"b","action":"status","after":{"status":1}}` {
		t.Fatalf("change JSON = %s (%v)", encoded, err)
	}
}

// 改前、改后在交付时就按操作日志的规则脱敏（递归处理嵌套对象和数组）：密钥、私钥、带签名的链接都不进日志。
func TestRecordRedactsSecretsInTheStatesLikeTheOperationLog(t *testing.T) {
	ctx, recorder := WithRecorder(context.Background(), 0)
	Record(ctx, "tenant", "update", "acme", nil, map[string]any{
		"name": "tenant",
		"gateway": map[string]any{
			"privateKey": "gateway-private-key",
			"options":    map[string]any{"clientSecret": "nested-client-secret"},
		},
		"admins":      []any{map[string]any{"password": "array-password"}},
		"apiV3Key":    "wechat-api-v3-key",
		"downloadUrl": "https://files.example.com/a.zip?X-Amz-Signature=signed-url-signature",
	})
	payload := string(recorder.Changes()[0].After)
	for _, leaked := range []string{"gateway-private-key", "nested-client-secret", "array-password", "wechat-api-v3-key", "signed-url-signature"} {
		if strings.Contains(payload, leaked) {
			t.Errorf("operation log must not keep %q: %s", leaked, payload)
		}
	}
	if !strings.Contains(payload, `"name":"tenant"`) {
		t.Errorf("non-sensitive fields must be kept: %s", payload)
	}
}

// 编号是雪花 ID，超过浮点数能精确表示的范围：脱敏时数字原样保留，不能变成近似值。
func TestRecordKeepsLargeIdsExact(t *testing.T) {
	ctx, recorder := WithRecorder(context.Background(), 0)
	Record(ctx, "role", "permissions", "1", nil, map[string]any{"Id": int64(2129520908207919106)})
	if after := string(recorder.Changes()[0].After); after != `{"Id":2129520908207919106}` {
		t.Fatalf("after = %s, want the id unchanged", after)
	}
}

// 结果延后的操作要用执行前写下的那条日志：没有经过中间件、或本次请求没有预先写下日志（查看请求）时拒绝，业务不能继续；
// Defer 之后请求成功结束时日志保持「结果待确认」。
func TestReservedNeedsTheLogWrittenBeforeTheRequestRuns(t *testing.T) {
	readCtx, _ := WithRecorder(context.Background(), 0)
	for _, ctx := range []context.Context{context.Background(), readCtx} {
		if _, err := Reserved(ctx); err == nil {
			t.Fatal("a request without a reserved log must not defer its outcome")
		}
	}
	ctx, recorder := WithRecorder(context.Background(), 42)
	id, err := Reserved(ctx)
	if err != nil || id != 42 {
		t.Fatalf("reserved = %d (%v), want 42", id, err)
	}
	if recorder.Deferred() {
		t.Fatal("a request must not be deferred until the business asks")
	}
	Defer(ctx)
	if !recorder.Deferred() {
		t.Fatal("Defer must keep the log pending")
	}
	// 交来的动作只改标题，不算变更。
	ReportAction(ctx, "resume")
	if recorder.Action() != "resume" || len(recorder.Changes()) != 0 {
		t.Fatalf("action=%q changes=%v", recorder.Action(), recorder.Changes())
	}
}
