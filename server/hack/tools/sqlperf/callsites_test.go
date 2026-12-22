package main

import (
	"strings"
	"testing"
)

// 数据库调用点检查（callsites -strict）：名单外没执行过的调用点、名单里没写理由的条目、名单里已经执行过或已删除的条目都要报出来；
// 名单按「路径 函数 方法」匹配，不看行号。
func TestCheckAllowedCallsitesReportsUntestedAndStaleEntries(t *testing.T) {
	missing := map[string][]callsite{"service/x": {
		{File: "vogo/internal/service/x/a.go", Line: 10, Function: "sX.Send", Method: "Model.Update"},
		{File: "vogo/internal/service/x/a.go", Line: 20, Function: "sX.Load", Method: "Model.Scan"},
	}}

	if err := checkAllowedCallsites(missing, []allowedCallsite{
		{Site: "service/x/a.go sX.Send Model.Update", Reason: "要真实短信服务商"},
		{Site: "service/x/a.go sX.Load Model.Scan", Reason: "要 Agent 网关"},
	}); err != nil {
		t.Fatalf("every untested site is listed with a reason, got %v", err)
	}

	err := checkAllowedCallsites(missing, []allowedCallsite{
		{Site: "service/x/a.go sX.Send Model.Update"},
		{Site: "service/x/gone.go sX.Old Model.Delete", Reason: "已删"},
	})
	if err == nil {
		t.Fatal("an unlisted site, an entry without a reason and a stale entry must fail")
	}
	for _, want := range []string{"a.go:20 sX.Load 的 Model.Scan 没有被任何连库测试执行过", "「service/x/a.go sX.Send Model.Update」没写理由", "「service/x/gone.go sX.Old Model.Delete」已经被测试执行到或已不存在"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error must mention %q, got:\n%v", want, err)
		}
	}
}
