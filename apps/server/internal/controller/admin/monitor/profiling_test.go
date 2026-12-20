package monitor

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	profilingv1 "vogo/api/admin/monitor/profiling/v1"
)

// 多选的剖析类型和批量删除的编号是数组：校验标签只能限制个数和每项长度，取值由服务层校验。
func TestProfilingRequestsAcceptSeveralProfileTypesAndIDs(t *testing.T) {
	ctx := context.Background()
	collect := &profilingv1.CollectReq{TargetId: "0", ProfileTypes: []string{"cpu", "heap", "goroutine", "mutex", "block"}, Seconds: 30}
	if err := g.Validator().Data(collect).Run(ctx); err != nil {
		t.Fatalf("five profile types rejected: %v", err)
	}
	tooMany := &profilingv1.CollectReq{TargetId: "0", ProfileTypes: []string{"cpu", "heap", "goroutine", "mutex", "block", "cpu"}}
	if err := g.Validator().Data(tooMany).Run(ctx); err == nil {
		t.Fatal("six profile types must be rejected")
	}
	empty := &profilingv1.CollectReq{TargetId: "0"}
	if err := g.Validator().Data(empty).Run(ctx); err == nil {
		t.Fatal("no profile type must be rejected")
	}
	remove := &profilingv1.DeleteReq{Ids: []string{"2129953577483894784", "2129953969424826368"}}
	if err := g.Validator().Data(remove).Run(ctx); err != nil {
		t.Fatalf("two ids rejected: %v", err)
	}
}
