package access

import (
	"context"
	"strings"
	"testing"

	"vogo/internal/library/fieldpolicy"
)

// 用大小写或符号改写的参数名（如 Id、Remark）会被 GoFrame 绑定，却躲过按规范键名进行的字段检查，必须直接拒绝。
func TestPrepareFieldParamsRejectsAliasedParamKeys(t *testing.T) {
	route := fieldpolicy.Route{Resource: "system:dept", RecordKey: "id", Inputs: map[string]string{"remark": "system:dept.remark"}}

	_, err := PrepareFieldParams(context.Background(), route, map[string]any{"Id": "5", "Remark": "x"})

	if err == nil || !strings.Contains(err.Error(), "参数名") {
		t.Fatalf("aliased parameter keys must be rejected, got %v", err)
	}
}
