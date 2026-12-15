package tenant

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// memberDataSnapshot 读出租户的全部会员数据（consts.MemberTables 每张表、会员的会话版本），每张表一个按内容排序的 JSON 数组。
func memberDataSnapshot(t *testing.T, ctx context.Context, tenantID string) map[string]string {
	t.Helper()
	snapshot := map[string]string{}
	queries := map[string]string{"auth_session_version(member)": `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text), '[]')::text
		FROM auth_session_version r WHERE tenant_id = $1 AND principal_type = 'member'`}
	for _, table := range consts.MemberTables {
		queries[table] = fmt.Sprintf(`SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text), '[]')::text FROM %s r WHERE tenant_id = $1`, table)
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for name, query := range queries {
			value, err := tx.GetValue(query, tenantID)
			if err != nil {
				return err
			}
			snapshot[name] = value.String()
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// insertTestAttachment 给租户写一个附件，返回编号。
func insertTestAttachment(t *testing.T, ctx context.Context, tenantID, name string) int64 {
	t.Helper()
	id := snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO sys_attachment (id,tenant_id,name,url,size,ext,mime_type) VALUES ($1,$2,$3,$4,10,'png','image/png')`,
		id, tenantID, name, fmt.Sprintf("/uploads/%d.png", id))
	return id
}

// memberUserID 是满足 tenant_member.user_id 格式的随机号（10 位小写字母和数字，至少各一个）。
func memberUserID() string {
	return fmt.Sprintf("m%09d", snowflake.GenID()%1_000_000_000)
}

// 2026-12-15 维护人定：恢复回原租户时会员相关数据整体不回滚，保持恢复前的现状。备份之后改了会员资料、积分余额和等级，新注册了带
// 手机号、第三方身份、积分流水、会话版本和头像的会员，注销了一个会员（头像已删除、排进删除队列）：恢复后会员数据和恢复前一模一样，
// 会员引用的头像附件都还在，注销会员的头像不会随附件表回来；非会员数据（角色名、备份之后的文章和普通附件）回到备份时的样子。
func TestRestoreKeepsMembersAsTheyAreNowPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rmem")
	suffix := snowflake.GenID()
	levelID, memberID, leaverID, roleID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	oldAvatar, leaverAvatar := insertTestAttachment(t, ctx, tenantID, "old-avatar.png"), insertTestAttachment(t, ctx, tenantID, "leaver-avatar.png")
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member_level (id,tenant_id,name,code) VALUES ($1,$2,'银卡',$3)`, levelID, tenantID, fmt.Sprintf("silver_%d", suffix))
	for _, member := range []struct {
		id, avatar int64
		username   string
	}{{memberID, oldAvatar, fmt.Sprintf("rm_member_%d", suffix)}, {leaverID, leaverAvatar, fmt.Sprintf("rm_leaver_%d", suffix)}} {
		execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member (id,tenant_id,user_id,username,nickname,level_id,points,balance,avatar_attachment_id,local_login_enabled)
			VALUES ($1,$2,$3,$4,'备份时的昵称',$5,10,100,$6,false)`, member.id, tenantID, memberUserID(), member.username, levelID, member.avatar)
	}
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_role (id,tenant_id,name,code) VALUES ($1,$2,'备份时的角色',$3)`, roleID, tenantID, fmt.Sprintf("rm_role_%d", suffix))
	backup, err := tenantbackup.TenantBackup().ExportArchive(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}

	// 备份之后：改会员资料、积分余额、头像和等级，新注册会员，注销一个会员；改角色名，写文章和普通附件。
	newAvatar := insertTestAttachment(t, ctx, tenantID, "new-avatar.png")
	execTenantSQL(t, ctx, tenantID, `UPDATE tenant_member SET nickname='备份后的昵称', points=15, balance=150, avatar_attachment_id=$3 WHERE tenant_id=$1 AND id=$2`,
		tenantID, memberID, newAvatar)
	execTenantSQL(t, ctx, tenantID, `UPDATE tenant_member_level SET name='金卡' WHERE tenant_id=$1 AND id=$2`, tenantID, levelID)
	newcomerID, newcomerAvatar := snowflake.GenID(), insertTestAttachment(t, ctx, tenantID, "newcomer-avatar.png")
	phone := fmt.Sprintf("139%08d", suffix%100_000_000)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member (id,tenant_id,user_id,username,phone,points,avatar_attachment_id,local_login_enabled)
		VALUES ($1,$2,$3,$4,$5,5,$6,false)`, newcomerID, tenantID, memberUserID(), fmt.Sprintf("rm_newcomer_%d", suffix), phone, newcomerAvatar)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member_phone_identity (id,tenant_id,member_id,phone_cipher,phone_hash,hash_key_version,phone_masked,verified_at)
		VALUES ($1,$2,$3,'cipher',$4,'v1','139****0000',NOW())`, snowflake.GenID(), tenantID, newcomerID, fmt.Sprintf("hash-%d", suffix))
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member_identity (id,tenant_id,member_id,provider,identity_namespace,subject,last_provider_id)
		VALUES ($1,$2,$3,'github','github',$4,1)`, snowflake.GenID(), tenantID, newcomerID, fmt.Sprintf("subject-%d", suffix))
	execTenantSQL(t, ctx, tenantID, `INSERT INTO tenant_member_points_log (id,tenant_id,member_id,points,balance,change_type) VALUES ($1,$2,$3,5,5,'checkin')`,
		snowflake.GenID(), tenantID, newcomerID)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO auth_session_version (tenant_id,principal_type,principal_id,version) VALUES ($1,'member',$2,7)`, tenantID, newcomerID)
	execTenantSQL(t, ctx, tenantID, `UPDATE tenant_member SET deleted_at=NOW(), anonymized_at=NOW(), avatar_attachment_id=NULL WHERE tenant_id=$1 AND id=$2`, tenantID, leaverID)
	execTenantSQL(t, ctx, tenantID, `UPDATE sys_attachment SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2`, tenantID, leaverAvatar)
	queueID := snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO sys_attachment_delete_queue (id,tenant_id,attachment_id,url) VALUES ($1,$2,$3,'/uploads/leaver.png')`, queueID, tenantID, leaverAvatar)
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_role SET name='备份后的角色' WHERE tenant_id=$1 AND id=$2`, tenantID, roleID)
	articleID, plainAttachment := snowflake.GenID(), insertTestAttachment(t, ctx, tenantID, "plain.png")
	execTenantSQL(t, ctx, tenantID, `INSERT INTO cms_article (id,tenant_id,title,slug) VALUES ($1,$2,'备份后的文章',$3)`, articleID, tenantID, fmt.Sprintf("rm-%d", suffix))
	before := memberDataSnapshot(t, ctx, tenantID)

	restored, err := restoreBackupAndWait(ctx, backup.Id)
	if err != nil {
		t.Fatal(err)
	}
	if restored.TenantId != tenantID {
		t.Errorf("a backup must be restored into its own tenant %s, got %s", tenantID, restored.TenantId)
	}

	after := memberDataSnapshot(t, ctx, tenantID)
	for table, want := range before {
		if after[table] != want {
			t.Errorf("restoring must keep %s as it was before the restore\nbefore=%s\n after=%s", table, want, after[table])
		}
	}
	liveAttachment := func(id int64) (live, exists bool) {
		row, err := g.DB().GetOne(ctx, "SELECT deleted_at IS NULL AS live FROM shared.sys_attachment WHERE tenant_id=$1 AND id=$2", tenantID, id)
		if err != nil {
			t.Fatal(err)
		}
		return !row.IsEmpty() && row["live"].Bool(), !row.IsEmpty()
	}
	for name, id := range map[string]int64{"the member's new avatar": newAvatar, "the newcomer's avatar": newcomerAvatar, "the member's old avatar": oldAvatar} {
		if live, _ := liveAttachment(id); !live {
			t.Errorf("%s %d must still be there after the restore", name, id)
		}
	}
	if live, exists := liveAttachment(leaverAvatar); live || !exists {
		t.Errorf("the anonymized member's avatar must stay deleted, live=%v exists=%v", live, exists)
	}
	if countValue(t, ctx, "SELECT COUNT(*) FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND id=$2", tenantID, queueID) != 1 {
		t.Error("the deletion queue entry of the anonymized member's avatar must be kept")
	}
	if _, exists := liveAttachment(plainAttachment); exists {
		t.Error("an attachment uploaded after the backup that no member uses must be rolled back")
	}
	if countValue(t, ctx, "SELECT COUNT(*) FROM shared.admin_role WHERE tenant_id=$1 AND id=$2 AND name='备份时的角色'", tenantID, roleID) != 1 {
		t.Error("the role must be rolled back to its name in the backup")
	}
	if countValue(t, ctx, "SELECT COUNT(*) FROM shared.cms_article WHERE tenant_id=$1 AND id=$2", tenantID, articleID) != 0 {
		t.Error("an article written after the backup must be rolled back")
	}
}

func countValue(t *testing.T, ctx context.Context, query string, args ...any) int {
	t.Helper()
	value, err := g.DB().GetValue(ctx, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	return value.Int()
}
