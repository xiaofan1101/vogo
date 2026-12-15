package backup

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// memberRestoreContext 是平台超级管理员 admin 经过操作日志中间件的请求上下文。
func memberRestoreContext() context.Context {
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"}), 0)
	return ctx
}

// newMemberRestoreTenant 建一个已提交的测试租户，测试结束后删掉它的备份记录和会员资料恢复任务。
func newMemberRestoreTenant(t *testing.T) string {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"tenant_member_restore", "tenant_restore", "tenant_maintenance", "tenant_backup_record"} {
			if _, err := g.DB().Exec(context.Background(), fmt.Sprintf("DELETE FROM public.%s WHERE tenant_id=$1", table), tenantID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	return tenantID
}

func execMemberSQL(t *testing.T, tenantID, statement string, args ...any) {
	t.Helper()
	if err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx, statement, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// insertRestoreMember 写一个会员：编号、账号名、手机号、昵称、等级、头像，邮箱已验证，积分 10、余额 100。
func insertRestoreMember(t *testing.T, tenantID string, id int64, username, phone, nickname string, level, avatar any) {
	t.Helper()
	execMemberSQL(t, tenantID, `INSERT INTO tenant_member (id,tenant_id,user_id,username,phone,email,email_verified_at,password,nickname,real_name,gender,
		level_id,status,avatar_attachment_id,remark,points,balance,local_login_enabled)
		VALUES ($1,$2,$3,$4,$5,$6,NOW(),'hash-old',$7,'备份时的姓名',1,$8,1,$9,'备份时的备注',10,100,false)`,
		id, tenantID, fmt.Sprintf("r%09d", id%1_000_000_000), username, phone, username+"@example.com", nickname, level, avatar)
}

func runMemberRestores(t *testing.T, ctx context.Context) {
	t.Helper()
	for range 10 {
		processed, err := TenantBackup().ProcessMemberRestore(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !processed {
			return
		}
	}
	t.Fatal("member restore tasks did not finish")
}

func memberRow(t *testing.T, tenantID string, id int64) gdb.Record {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), `SELECT username, phone, email, email_verified_at IS NOT NULL AS email_verified, password, nickname,
		real_name, gender, COALESCE(level_id, 0) AS level_id, status, remark, points, balance FROM shared.tenant_member WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// 从备份恢复指定会员的资料：资料列改回备份里的值，密码、积分余额、登录方式和流水不动；会员不在备份里、现在不存在、已清除个人数据、
// 已删除时整个会员跳过；改回后和别的会员重复、手机号是登录手机号、等级指向已删除的记录时这一列跳过，各自记下原因。
// 别的租户里编号相同的会员不受影响；每个改回的会员在租户的操作日志里记一条。
func TestMemberProfileRestoreRestoresProfilesAndRecordsSkipsPostgres(t *testing.T) {
	tenantID, otherTenant := newMemberRestoreTenant(t), newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	base := snowflake.GenID()
	m := func(n int64) int64 { return base + n*2 }
	keptLevel, deletedLevel, avatar := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	for _, level := range []int64{keptLevel, deletedLevel} {
		execMemberSQL(t, tenantID, `INSERT INTO tenant_member_level (id,tenant_id,name,code) VALUES ($1,$2,'等级',$3)`, level, tenantID, fmt.Sprintf("lv_%d", level))
	}
	execMemberSQL(t, tenantID, `INSERT INTO sys_attachment (id,tenant_id,name,url) VALUES ($1,$2,'avatar.png','/uploads/avatar.png')`, avatar, tenantID)
	insertRestoreMember(t, tenantID, m(1), fmt.Sprintf("rm1_%d", base), fmt.Sprintf("1380%07d", base%10_000_000), "备份时的昵称", keptLevel, avatar)
	for n := int64(2); n <= 8; n++ {
		if n == 6 || n == 7 {
			continue
		}
		level := any(nil)
		if n == 5 {
			level = deletedLevel
		}
		insertRestoreMember(t, tenantID, m(n), fmt.Sprintf("rm%d_%d", n, base), fmt.Sprintf("1390%06d%d", base%1_000_000, n), "备份时的昵称", level, nil)
	}
	insertRestoreMember(t, otherTenant, m(1), fmt.Sprintf("other_%d", base), "", "别的租户的昵称", nil, nil)
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "会员资料恢复测试")
	if err != nil {
		t.Fatal(err)
	}

	// 备份之后：m1 的资料、密码、积分余额都被改了，还绑了第三方登录、记了积分流水；m2 删除、m3 清除个人数据；m4 改了昵称和
	// 手机号，并用新手机号登录；m5 改了账号名和等级，新会员 m6 占了 m5 原来的账号名，m5 备份时的等级被删除；m7 是新会员；m8 被删掉。
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='导入写错的昵称', phone='13700000000', email='wrong@example.com', real_name='错的姓名',
		gender=2, status=2, remark='错的备注', password='hash-new', points=99, balance=999 WHERE tenant_id=$1 AND id=$2`, tenantID, m(1))
	execMemberSQL(t, tenantID, `INSERT INTO tenant_member_identity (id,tenant_id,member_id,provider,identity_namespace,subject,last_provider_id)
		VALUES ($1,$2,$3,'github','github',$4,1)`, snowflake.GenID(), tenantID, m(1), fmt.Sprintf("subject-%d", base))
	execMemberSQL(t, tenantID, `INSERT INTO tenant_member_points_log (id,tenant_id,member_id,points,balance,change_type) VALUES ($1,$2,$3,89,99,'checkin')`,
		snowflake.GenID(), tenantID, m(1))
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='错的昵称', deleted_at=NOW() WHERE tenant_id=$1 AND id=$2`, tenantID, m(2))
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET deleted_at=NOW(), anonymized_at=NOW(), nickname='' WHERE tenant_id=$1 AND id=$2`, tenantID, m(3))
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='错的昵称', phone='13600000004' WHERE tenant_id=$1 AND id=$2`, tenantID, m(4))
	execMemberSQL(t, tenantID, `INSERT INTO tenant_member_phone_identity (id,tenant_id,member_id,phone_cipher,phone_hash,hash_key_version,phone_masked,verified_at)
		VALUES ($1,$2,$3,'cipher',$4,'v1','136****0004',NOW())`, snowflake.GenID(), tenantID, m(4), fmt.Sprintf("hash-%d", base))
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET username=$3, level_id=$4 WHERE tenant_id=$1 AND id=$2`, tenantID, m(5), fmt.Sprintf("rm5_new_%d", base), keptLevel)
	insertRestoreMember(t, tenantID, m(6), fmt.Sprintf("rm5_%d", base), "", "新会员", nil, nil)
	execMemberSQL(t, tenantID, `UPDATE tenant_member_level SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2`, tenantID, deletedLevel)
	insertRestoreMember(t, tenantID, m(7), fmt.Sprintf("rm7_%d", base), "", "新会员", nil, nil)
	execMemberSQL(t, tenantID, `DELETE FROM tenant_member WHERE tenant_id=$1 AND id=$2`, tenantID, m(8))
	execMemberSQL(t, otherTenant, `UPDATE tenant_member SET nickname='别的租户改过的昵称' WHERE tenant_id=$1 AND id=$2`, otherTenant, m(1))

	ids := []string{}
	for _, n := range []int64{1, 2, 3, 4, 5, 7, 8, 1} {
		ids = append(ids, fmt.Sprint(m(n)))
	}
	created, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeMembers, MemberIds: ids})
	if err != nil {
		t.Fatal(err)
	}
	runMemberRestores(t, ctx)

	restored := memberRow(t, tenantID, m(1))
	for column, want := range map[string]string{"nickname": "备份时的昵称", "phone": fmt.Sprintf("1380%07d", base%10_000_000), "email": fmt.Sprintf("rm1_%d@example.com", base),
		"real_name": "备份时的姓名", "gender": "1", "status": "1", "remark": "备份时的备注", "level_id": fmt.Sprint(keptLevel),
		"password": "hash-new", "points": "99", "balance": "999", "email_verified": "false"} {
		if got := restored[column].String(); got != want {
			t.Errorf("member 1 %s = %q after the restore, want %q", column, got, want)
		}
	}
	if count := countMemberRows(t, tenantID, "tenant_member_identity", m(1)) + countMemberRows(t, tenantID, "tenant_member_points_log", m(1)); count != 2 {
		t.Errorf("the restore must not touch sign-in methods or ledgers, got %d of 2 rows", count)
	}
	if got := memberRow(t, tenantID, m(4)); got["nickname"].String() != "备份时的昵称" || got["phone"].String() != "13600000004" {
		t.Errorf("member 4 must get its nickname back and keep its sign-in phone, got %v", got.Map())
	}
	if got := memberRow(t, tenantID, m(5)); got["username"].String() != fmt.Sprintf("rm5_new_%d", base) || got["level_id"].Int64() != keptLevel {
		t.Errorf("member 5 must keep its username and level, got %v", got.Map())
	}
	if got := memberRow(t, tenantID, m(2)); got["nickname"].String() != "错的昵称" {
		t.Errorf("a deleted member must be skipped, got %v", got.Map())
	}
	if got := memberRow(t, otherTenant, m(1)); got["nickname"].String() != "别的租户改过的昵称" {
		t.Errorf("another tenant's member with the same id must not change, got %v", got.Map())
	}

	detail, err := TenantBackup().MemberRestoreDetail(viewerContext("zh-CN"), created.Id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != "success" || detail.TotalCount != 7 || detail.ProcessedCount != 7 || detail.RestoredCount != 2 || detail.SkippedCount != 7 {
		t.Errorf("unexpected progress %+v", detail.TenantMemberRestoreItem)
	}
	want := []string{
		fmt.Sprintf("%d||会员已删除，请先在回收站恢复会员，再恢复资料", m(2)),
		fmt.Sprintf("%d||会员已清除个人数据，不能恢复资料", m(3)),
		fmt.Sprintf("%d|phone|会员现在用手机号登录，资料里的手机号不改回，免得和登录手机号对不上", m(4)),
		fmt.Sprintf("%d|username|改回后会和别的会员重复，这一列没有改回", m(5)),
		fmt.Sprintf("%d|level_id|备份里指向的记录现在已不存在或已删除，这一列没有改回", m(5)),
		fmt.Sprintf("%d||备份里没有这个会员", m(7)),
		fmt.Sprintf("%d||会员现在不存在", m(8)),
	}
	var got []string
	for _, skip := range detail.Skips {
		got = append(got, fmt.Sprintf("%s|%s|%s", skip.MemberId, skip.Column, skip.Reason))
	}
	if !slices.Equal(got, want) {
		t.Errorf("skips =\n%v\nwant\n%v", got, want)
	}
	for _, n := range []int64{1, 4} {
		if count := memberRestoreAuditCount(t, tenantID, m(n)); count != 1 {
			t.Errorf("member %d must have exactly one operation log entry for the restore, got %d", n, count)
		}
	}
}

func countMemberRows(t *testing.T, tenantID, table string, memberID int64) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), fmt.Sprintf("SELECT COUNT(*) FROM shared.%s WHERE tenant_id=$1 AND member_id=$2", table), tenantID, memberID)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

func memberRestoreAuditCount(t *testing.T, tenantID string, memberID int64) int {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), `SELECT COUNT(*) FROM shared.sys_log WHERE tenant_id=$1 AND target_type='tenant_member'
		AND target_ids @> $2::jsonb AND url=$3`, tenantID, fmt.Sprintf(`["%d"]`, memberID), memberRestoreCreateRoute)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}

// 资料和现在不同的全部会员分批改回：一批做到一半中断时这批整个回滚，重试从上一批之后接着做，已经改回的会员不会再改一次、
// 也不会多记操作日志。资料和备份一样的会员不算改回。同一租户同时只能有一个排队或进行中的任务。
func TestMemberProfileRestoreResumesBatchesWithoutRepeatingPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	base := snowflake.GenID()
	var members []int64
	for n := range int64(6) {
		id := base + n*2
		members = append(members, id)
		insertRestoreMember(t, tenantID, id, fmt.Sprintf("rb%d_%d", n, base), "", "备份时的昵称", nil, nil)
	}
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "分批测试")
	if err != nil {
		t.Fatal(err)
	}
	execMemberSQL(t, tenantID, `UPDATE tenant_member SET nickname='错的昵称' WHERE tenant_id=$1 AND id <> $2`, tenantID, members[5])
	created, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if err != nil {
		t.Fatal(err)
	}
	_, err = TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if e := bizfixture.ExpectClientError(err, "backup.restore_in_progress"); e != nil {
		t.Fatal(e)
	}

	previousSize := memberRestoreBatchSize
	memberRestoreBatchSize = 2
	memberRestoreBatchHook = func(batch int) error {
		if batch == 1 {
			return errors.New("模拟第二批中断")
		}
		return nil
	}
	t.Cleanup(func() { memberRestoreBatchSize, memberRestoreBatchHook = previousSize, nil })
	if _, err := TenantBackup().ProcessMemberRestore(ctx); err == nil {
		t.Fatal("the interrupted attempt must report its error")
	}
	memberRestoreBatchHook = nil
	interrupted, err := TenantBackup().MemberRestoreDetail(ctx, created.Id)
	if err != nil {
		t.Fatal(err)
	}
	if interrupted.Status != "queued" || interrupted.RestoredCount != 2 || interrupted.ProcessedCount != 2 {
		t.Fatalf("the first batch must stay committed and the task must wait for a retry, got %+v", interrupted.TenantMemberRestoreItem)
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_member_restore SET next_attempt_at=NOW() WHERE id=$1", created.Id); err != nil {
		t.Fatal(err)
	}
	runMemberRestores(t, ctx)

	done, err := TenantBackup().MemberRestoreDetail(ctx, created.Id)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "success" || done.Attempts != 2 || done.TotalCount != 6 || done.ProcessedCount != 6 || done.RestoredCount != 5 || done.SkippedCount != 0 {
		t.Errorf("unexpected progress after the retry %+v", done.TenantMemberRestoreItem)
	}
	for i, id := range members {
		if got := memberRow(t, tenantID, id)["nickname"].String(); got != "备份时的昵称" {
			t.Errorf("member %d nickname = %q after the restore", i, got)
		}
		want := 1
		if i == 5 {
			want = 0
		}
		if count := memberRestoreAuditCount(t, tenantID, id); count != want {
			t.Errorf("member %d must have %d operation log entries for the restore, got %d", i, want, count)
		}
	}
}

// 进程在执行中退出、租约过期而次数已经用完的任务，下次领取时标成失败，原因按查看人的语言显示；列表里列出这份备份的任务。
func TestMemberProfileRestoreFailsAfterTheAttemptLimitPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "次数上限")
	if err != nil {
		t.Fatal(err)
	}
	created, err := TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant_member_restore SET status='running', attempts=$2, lease_token='lost',
		lease_until=NOW()-INTERVAL '1 minute' WHERE id=$1`, created.Id, memberRestoreMaxAttempts); err != nil {
		t.Fatal(err)
	}
	runMemberRestores(t, ctx)
	list, err := TenantBackup().ListMemberRestores(viewerContext("zh-CN"), &model.TenantMemberRestoreListInput{BackupId: backup.Id, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != created.Id || list.Items[0].Status != "failed" ||
		list.Items[0].Error != "会员资料恢复执行中断且已达到重试上限，请重新发起" {
		t.Fatalf("a task out of attempts must be listed as failed with the reason, got %+v", list.Items)
	}
}

// 数据已清除的租户不能从备份恢复会员资料，和恢复备份一样返回明确的编码。
func TestMemberProfileRestoreRejectsAPurgedTenantPostgres(t *testing.T) {
	tenantID := newMemberRestoreTenant(t)
	ctx := memberRestoreContext()
	backup, err := TenantBackup().ExportArchive(ctx, tenantID, "清除前")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET deleted_at=NOW(), archive_status='purged', archived_at=NOW(),
		purge_after=NOW()-INTERVAL '1 minute' WHERE id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	_, err = TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{BackupId: backup.Id, Scope: memberRestoreScopeChanged})
	if e := bizfixture.ExpectClientError(err, "backup.tenant_purged_cannot_restore"); e != nil {
		t.Fatal(e)
	}
}
