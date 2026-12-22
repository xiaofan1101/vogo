package openapi

import (
	"context"
	"testing"
	"time"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"

	"github.com/gogf/gf/v2/database/gdb"
)

// 调用方的 User-Agent、路径里可以有任意字节：一条不是合法 UTF-8 的记录不能让同一批的其他记录和用量都写不进去。
func TestCallLogBatchSurvivesInvalidUTF8Postgres(t *testing.T) {
	ctx, tenant, now := context.Background(), pgtest.NewTenant(t), time.Now()
	batch := []CallRecord{
		{TenantId: tenant, AppId: 1, ApiCode: OpenAPIJobTrigger, Result: CallResultOK, HTTPStatus: 200, At: now, UserAgent: "curl/8"},
		{TenantId: tenant, AppId: 1, ApiCode: OpenAPIJobTrigger, Result: CallResultOK, HTTPStatus: 200, At: now, UserAgent: "caf\xe9/1", Path: "/api/\xff\x00x", TraceId: "t\xff"},
	}
	if err := writeCallBatch(ctx, batch); err != nil {
		t.Fatalf("one record with invalid bytes failed the whole batch: %v", err)
	}
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		agents, err := dao.OpenApiCallLog.Ctx(ctx).TX(tx).Where(do.OpenApiCallLog{TenantId: tenant}).OrderAsc("user_agent").Array("user_agent")
		if err != nil {
			return err
		}
		if len(agents) != 2 || agents[0].String() != "caf/1" || agents[1].String() != "curl/8" {
			t.Errorf("logged user agents = %v, want the invalid byte dropped and both calls kept", agents)
		}
		total, err := dao.OpenApiUsageDaily.Ctx(ctx).TX(tx).Where(do.OpenApiUsageDaily{TenantId: tenant}).Sum("total")
		if err != nil {
			return err
		}
		if total != 2 {
			t.Errorf("usage total = %v, want 2", total)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
