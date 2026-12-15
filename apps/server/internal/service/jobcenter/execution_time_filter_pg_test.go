package jobcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/inputerror"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// 执行记录按开始时间筛选：格式不对的时间以前原样进了 SQL，PostgreSQL 报 invalid input syntax，接口是 500。
// 现在要在查库前报给人看的参数错误；页面送来的两端都包含的 RFC3339 时间照常能查。
func TestExecutionListRejectsUnparsableStartedRangePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		page := jobmodel.PageInput{Page: 1, PageSize: 20}

		_, err := JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: page, StartedFrom: "apisweep"})

		if _, ok := inputerror.Message(err); !ok {
			t.Fatalf("格式不对的开始时间应该是参数错误，实际是：%v", err)
		}
		if _, err = JobCenter().ExecutionList(ctx, jobmodel.ExecutionListInput{PageInput: page,
			StartedFrom: "2026-12-01T00:00:00.000Z", StartedTo: "2026-12-15T23:59:59.999999Z"}); err != nil {
			t.Fatalf("页面送来的时间范围应该能查：%v", err)
		}
		return nil
	})
}
