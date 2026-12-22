package runtime

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 租户用量到了上限的 80%、90%、100% 时各发一次系统站内信给所有启用的管理员：没到 80% 不发；同一级重复检查
// （每次建用户、上传附件都会检查）不重复发；升到更高一级再发一条。防的是每次上传都发一条提醒刷屏，或者提醒发不出去。
func TestQuotaNoticeIsSentOncePerLevelPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	admin, disabled := snowflake.GenID(), snowflake.GenID()
	for id, status := range map[int64]int{admin: 1, disabled: 2} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
			VALUES ($1, $2, $3, 'unusable-test-hash', '配额提醒', $4)`, id, tenantID, fmt.Sprintf("quota_%d", id), status); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := g.DB().Exec(ctx, "INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size) VALUES ($1, $2, 'a.bin', '/a.bin', $3)",
			snowflake.GenID(), tenantID, 3<<20); err != nil {
			t.Fatal(err)
		}
	}
	// 配额读附件用量（附件包在改附件的同一事务里维护）。
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_attachment_usage (tenant_id, storage_config_id, file_count, live_count, total_size)
		VALUES ($1, 0, 2, 2, $2)`, tenantID, 6<<20); err != nil {
		t.Fatal(err)
	}
	notifyWithLimit := func(limitMB int) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, "UPDATE public.tenant SET quota_max_storage=$1 WHERE id=$2", limitMB, tenantID); err != nil {
			t.Fatal(err)
		}
		if err := New().NotifyQuotaThreshold(ctx, tenantID, "max_storage"); err != nil {
			t.Fatal(err)
		}
	}
	notices := func() map[string]int {
		t.Helper()
		rows, err := g.DB().GetAll(ctx, "SELECT remark, COUNT(*) AS total FROM shared.admin_notice WHERE tenant_id=$1 AND source_kind='system' GROUP BY remark", tenantID)
		if err != nil {
			t.Fatal(err)
		}
		result := map[string]int{}
		for _, row := range rows {
			result[row["remark"].String()] = row["total"].Int()
		}
		return result
	}

	notifyWithLimit(100)
	if got := notices(); len(got) != 0 {
		t.Fatalf("6 MB of 100 MB must not send a quota notice, got %v", got)
	}
	notifyWithLimit(7)
	notifyWithLimit(6)
	notifyWithLimit(6)
	got := notices()
	if want := map[string]int{"quota:max_storage:80": 1, "quota:max_storage:100": 1}; !maps.Equal(got, want) {
		t.Fatalf("quota notices = %v, want one at 80%% (6 of 7 MB) and one at 100%% (6 of 6 MB)", got)
	}
	recipients, err := g.DB().GetArray(ctx, `SELECT r.user_id FROM shared.admin_notice_recipient r
		JOIN shared.admin_notice n ON n.tenant_id = r.tenant_id AND n.id = r.notice_id
		WHERE r.tenant_id=$1 AND n.remark='quota:max_storage:100'`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	userIDs := make([]int64, 0, len(recipients))
	for _, value := range recipients {
		userIDs = append(userIDs, value.Int64())
	}
	if !slices.Equal(userIDs, []int64{admin}) {
		t.Fatalf("the 100%% notice went to %v, want only the enabled administrator %d", userIDs, admin)
	}
}
