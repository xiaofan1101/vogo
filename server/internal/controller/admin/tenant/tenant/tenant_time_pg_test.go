package tenant

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	tenantv1 "vogo/api/admin/tenant/tenant/v1"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 数据库按会话时区（配置里是 Asia/Shanghai）返回 timestamptz。租户列表和详情以前把它扫描成 string，得到的是会话时区的
// "2006-01-02 15:04:05"，不带时区，浏览器按本地时间解析，浏览器与数据库时区不同时到期时间和剩余天数都会偏。
// 会话时区设成上海，接口仍要返回 UTC 的 RFC 3339。
func TestTenantListAndDetailTimesAreUTCRFC3339Postgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		if _, err := tx.Exec("SET LOCAL TIME ZONE 'Asia/Shanghai'"); err != nil {
			return err
		}
		id := fmt.Sprintf("time_%d", snowflake.GenID()%1_000_000_000)
		expireAt := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		createdAt := time.Date(2026, 12, 9, 3, 30, 47, 0, time.UTC)
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: id, Name: "时间租户", Status: 1, GraceDays: 7}).Insert(); err != nil {
			return err
		}
		// 自动时间字段在插入时取当前时间，这里改成固定时刻，便于断言。
		if _, err := tx.Exec("UPDATE public.tenant SET expire_at=$1, created_at=$2, updated_at=$2 WHERE id=$3", expireAt, createdAt, id); err != nil {
			return err
		}

		list, err := NewV1().GetList(ctx, &tenantv1.GetListReq{Id: id, Page: 1, PageSize: 10})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 {
			t.Fatalf("tenant list returned %d items, want the inserted tenant", len(list.Items))
		}
		item := list.Items[0]
		assertUTCTime(t, "list expireAt", item.ExpireAt, "2027-01-01T00:00:00Z")
		assertUTCTime(t, "list createdAt", item.CreatedAt, "2026-12-09T03:30:47Z")
		assertUTCTime(t, "list updatedAt", item.UpdatedAt, "2026-12-09T03:30:47Z")

		detail, err := NewV1().GetOne(ctx, &tenantv1.GetOneReq{Id: id})
		if err != nil {
			return err
		}
		assertUTCTime(t, "detail expireAt", detail.ExpireAt, "2027-01-01T00:00:00Z")
		assertUTCTime(t, "detail createdAt", detail.CreatedAt, "2026-12-09T03:30:47Z")
		return nil
	})
}

func assertUTCTime(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want UTC RFC 3339 %q", name, got, want)
	}
}
