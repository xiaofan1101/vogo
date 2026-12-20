package role

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	rolev1 "vogo/api/admin/system/role/v1"
	"vogo/internal/consts"
	"vogo/internal/test/bizfixture"
)

// 列表的创建、修改时间（审计信息）由数据库按会话时区（配置里是 Asia/Shanghai）返回。以前扫描成 string，
// 得到会话时区的 "2006-01-02 15:04:05"，不带时区，浏览器按本地时间解析会偏几个小时。
// 会话时区设成上海，接口仍要返回 UTC 的 RFC 3339。
func TestAuditTimesAreUTCRFC3339Postgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, err := tx.Exec("SET LOCAL TIME ZONE 'Asia/Shanghai'"); err != nil {
			return err
		}
		at := time.Date(2026, 12, 9, 3, 30, 47, 0, time.UTC)
		if _, err := tx.Exec("UPDATE admin_role SET created_at=$1, updated_at=$1 WHERE tenant_id=$2 AND id=$3", at, consts.DefaultTenantId, f.Role); err != nil {
			return err
		}
		res, err := NewV1().GetList(ctx, &rolev1.GetListReq{Code: fmt.Sprintf("deleted_fixture_%d", f.Role), Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(res.Items) != 1 {
			t.Fatalf("role list returned %d items, want the fixture role", len(res.Items))
		}
		const want = "2026-12-09T03:30:47Z"
		if item := res.Items[0]; item.CreatedAt != want || item.UpdatedAt != want {
			t.Errorf("role audit times = %q / %q, want UTC RFC 3339 %q", item.CreatedAt, item.UpdatedAt, want)
		}
		return nil
	})
}
