package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemauth "vogo/internal/service/system/auth"
	"vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// adminSessionVersion 读管理员现在的会话版本。
func adminSessionVersion(t *testing.T, ctx context.Context, tenantID string, adminID int64) int64 {
	t.Helper()
	var version int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		version, err = systemsession.EnsureAdminSessionVersionTx(ctx, tx, tenantID, adminID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return version
}

// 2026-12-15 维护人定：恢复回原租户时管理员的密码和两步验证不回滚，恢复后这个租户的所有管理员都要重新登录。备份之后管理员改了密码、
// 开了两步验证：恢复后新密码有效、旧密码无效、两步验证仍开着；恢复前已登录的会话失效（会话版本换新、在线会话缓存清掉）；
// 角色名这类非凭据数据回到备份时的样子；只在备份里有、现在已被永久删除的管理员用备份里的密码，但下次登录要改密码。
func TestRestoreKeepsAdminCredentialsAndSignsAdminsOutPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLocalBackupDirectory(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "radm")
	adminID := tenantAdminID(t, ctx, tenantID)
	oldHash, err := credential.HashPassword("Old-Admin-Pass-2741!")
	if err != nil {
		t.Fatal(err)
	}
	newHash, err := credential.HashPassword("New-Admin-Pass-8306!")
	if err != nil {
		t.Fatal(err)
	}
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_user SET password=$3, must_change_password=false, mfa_secret=NULL, mfa_enabled_at=NULL
		WHERE tenant_id=$1 AND id=$2`, tenantID, adminID, oldHash)
	removedID, roleID := snowflake.GenID(), snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_user (id,tenant_id,username,password,must_change_password) VALUES ($1,$2,$3,$4,false)`,
		removedID, tenantID, fmt.Sprintf("removed_%d", removedID), oldHash)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_employee (id,tenant_id,user_id) VALUES ($1,$2,$3)`, snowflake.GenID(), tenantID, removedID)
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_role (id,tenant_id,name,code) VALUES ($1,$2,'备份时的角色',$3)`, roleID, tenantID, fmt.Sprintf("radm_role_%d", roleID))
	backup, err := tenantbackup.TenantBackup().ExportArchive(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}

	// 备份之后：管理员改了密码、开了两步验证、改了姓名；另一个管理员被永久删除；角色改了名。管理员已经登录。
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_user SET password=$3, password_changed_at=NOW(), mfa_secret='sealed-secret', mfa_enabled_at=NOW(),
		real_name='备份后的姓名' WHERE tenant_id=$1 AND id=$2`, tenantID, adminID, newHash)
	execTenantSQL(t, ctx, tenantID, `DELETE FROM admin_employee WHERE tenant_id=$1 AND user_id=$2`, tenantID, removedID)
	execTenantSQL(t, ctx, tenantID, `DELETE FROM admin_user WHERE tenant_id=$1 AND id=$2`, tenantID, removedID)
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_role SET name='备份后的角色' WHERE tenant_id=$1 AND id=$2`, tenantID, roleID)
	versionBefore := adminSessionVersion(t, ctx, tenantID, adminID)
	sessionID := fmt.Sprintf("before-restore-%d", snowflake.GenID())
	if err := systemsession.Online().SaveSession(ctx, tenantID, adminID, sessionID, "admin", "", "", "", 600, false); err != nil {
		t.Fatal(err)
	}

	if _, err := restoreBackupAndWait(ctx, backup.Id); err != nil {
		t.Fatal(err)
	}

	admin, err := g.DB().GetOne(ctx, `SELECT password, mfa_enabled_at IS NOT NULL AS mfa_on, mfa_secret, real_name FROM shared.admin_user
		WHERE tenant_id=$1 AND id=$2`, tenantID, adminID)
	if err != nil {
		t.Fatal(err)
	}
	if credential.VerifyPassword(admin["password"].String(), "New-Admin-Pass-8306!") != nil {
		t.Error("the password set after the backup must still work after the restore")
	}
	if credential.VerifyPassword(admin["password"].String(), "Old-Admin-Pass-2741!") == nil {
		t.Error("the password from the backup must not come back")
	}
	if !admin["mfa_on"].Bool() || admin["mfa_secret"].String() != "sealed-secret" {
		t.Errorf("two-factor authentication turned on after the backup must stay on, got %v", admin.Map())
	}
	if admin["real_name"].String() == "备份后的姓名" {
		t.Error("the administrator's profile must be rolled back to the backup")
	}
	if versionAfter := adminSessionVersion(t, ctx, tenantID, adminID); versionAfter <= versionBefore {
		t.Errorf("the restore must renew the administrator's session version, before=%d after=%d", versionBefore, versionAfter)
	}
	if systemsession.Online().MatchSession(ctx, tenantID, adminID, sessionID) {
		t.Error("an administrator signed in before the restore must sign in again")
	}
	removed, err := g.DB().GetOne(ctx, "SELECT password, must_change_password FROM shared.admin_user WHERE tenant_id=$1 AND id=$2", tenantID, removedID)
	if err != nil {
		t.Fatal(err)
	}
	if removed.IsEmpty() || removed["password"].String() != oldHash || !removed["must_change_password"].Bool() {
		t.Errorf("an administrator only in the backup must come back with the backup password and must change it, got %v", removed.Map())
	}
	if countValue(t, ctx, "SELECT COUNT(*) FROM shared.admin_role WHERE tenant_id=$1 AND id=$2 AND name='备份时的角色'", tenantID, roleID) != 1 {
		t.Error("the role must be rolled back to its name in the backup")
	}
}

// useLocalBackupDirectoryAndAdminLogin 和 useLocalBackupDirectory 一样把备份写到临时目录，另配上签发后台访问令牌的测试密钥，
// 恢复后能真的登录。测试结束恢复原配置。
func useLocalBackupDirectoryAndAdminLogin(t *testing.T) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"tenant": map[string]any{"backup": map[string]any{"path": t.TempDir(), "driver": "local"}},
		"jwt":    map[string]any{"accessSecret": "tenant-restore-test-access-secret-0123456789"},
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := gcfg.NewAdapterContent(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// 2026-12-15 维护人定：账号名也是登录凭据，恢复时不回滚。备份之后管理员改了账号名和密码：恢复后仍用新账号名加新密码登录，旧账号名登不上。
// 只在备份里有、现在已被永久删除的管理员用备份里的账号名写回，它被现在的管理员占着时恢复照常成功：写回的管理员换成「原名_restored」，
// 用备份里的密码能登录、要求改密码，这次恢复的操作日志里记着他的编号、原账号名和新账号名；用户列表按「恢复时自动改名」能筛出他、
// 显示原账号名，标记为已处理后不再筛出。
func TestRestoreKeepsAdminUsernamesAndRenamesCollidingAdminsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLocalBackupDirectoryAndAdminLogin(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "rnam")
	adminID := tenantAdminID(t, ctx, tenantID)
	const adminOldPassword, adminNewPassword, leaverPassword = "Old-Admin-Pass-5137!", "New-Admin-Pass-6294!", "Leaver-Pass-7408!"
	hash := func(password string) string {
		value, err := credential.HashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_user SET password=$3, must_change_password=false WHERE tenant_id=$1 AND id=$2`,
		tenantID, adminID, hash(adminOldPassword))
	leaverID := snowflake.GenID()
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_user (id,tenant_id,username,password,must_change_password) VALUES ($1,$2,'ops',$3,false)`,
		leaverID, tenantID, hash(leaverPassword))
	execTenantSQL(t, ctx, tenantID, `INSERT INTO admin_employee (id,tenant_id,user_id) VALUES ($1,$2,$3)`, snowflake.GenID(), tenantID, leaverID)
	backup, err := tenantbackup.TenantBackup().ExportArchive(ctx, tenantID, "恢复前")
	if err != nil {
		t.Fatal(err)
	}

	// 备份之后：ops 离职被永久删除，管理员改用他的账号名 ops，并改了密码。
	execTenantSQL(t, ctx, tenantID, `DELETE FROM admin_employee WHERE tenant_id=$1 AND user_id=$2`, tenantID, leaverID)
	execTenantSQL(t, ctx, tenantID, `DELETE FROM admin_user WHERE tenant_id=$1 AND id=$2`, tenantID, leaverID)
	execTenantSQL(t, ctx, tenantID, `UPDATE admin_user SET username='ops', password=$3, password_changed_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, adminID, hash(adminNewPassword))

	if _, err := restoreBackupAndWait(ctx, backup.Id); err != nil {
		t.Fatal(err)
	}

	loginCtx := bizctx.WithValues(context.Background(), bizctx.Values{ClientIP: fmt.Sprintf("198.51.%d.%d", snowflake.GenID()%250, snowflake.GenID()/250%250)})
	login := func(username, password string) (*model.LoginOutput, error) {
		return systemauth.Auth().Login(loginCtx, model.LoginInput{TenantID: tenantID, Username: username, Password: password})
	}
	admin, err := login("ops", adminNewPassword)
	if err != nil || admin.UserID != adminID || admin.MustChangePassword {
		t.Fatalf("the administrator must still sign in with the username and password set after the backup, got %+v err=%v", admin, err)
	}
	if _, err := login("admin", adminNewPassword); err == nil {
		t.Error("the username from the backup must not come back")
	}
	leaver, err := login("ops_restored", leaverPassword)
	if err != nil || leaver.UserID != leaverID || !leaver.MustChangePassword {
		t.Fatalf("the administrator only in the backup must come back as ops_restored with the backup password and must change it, got %+v err=%v", leaver, err)
	}
	// 恢复在后台任务里做完，换名记在恢复完成的操作日志（平台租户）里。
	var after struct {
		RenamedAdmins []struct{ Id, From, To string } `json:"renamedAdmins"`
	}
	detail, err := g.DB().GetValue(ctx, `SELECT change_detail::text FROM shared.sys_log WHERE tenant_id='default' AND target_type='tenant_backup'
		AND request_body LIKE $1 ORDER BY created_at DESC LIMIT 1`, "%"+backup.Id+"%")
	if err != nil {
		t.Fatal(err)
	}
	var changes []operlog.Change
	if err := json.Unmarshal([]byte(detail.String()), &changes); err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		if change.Type == "tenant_backup" && change.Action == "restore" {
			if err := json.Unmarshal(change.After, &after); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(after.RenamedAdmins) != 1 || after.RenamedAdmins[0].Id != strconv.FormatInt(leaverID, 10) ||
		after.RenamedAdmins[0].From != "ops" || after.RenamedAdmins[0].To != "ops_restored" {
		t.Errorf("the restore operation log must name the renamed administrator, got %+v", after)
	}

	// 用户列表按「恢复时自动改名」筛得出写回的管理员，带着原账号名；没改名的管理员不在里面。标记为已处理后不再筛出来。
	adminCtx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: adminID, Username: "ops"})
	renamedUsers := func() []model.UserItem {
		out, err := systemuser.User().List(adminCtx, &model.UserListInput{Page: 1, PageSize: 20, Filters: `{"restoreRenamed":"true"}`})
		if err != nil {
			t.Fatal(err)
		}
		return out.Items
	}
	if items := renamedUsers(); len(items) != 1 || items[0].Id != leaverID || items[0].Username != "ops_restored" ||
		items[0].RestoreRenamedFrom != "ops" || items[0].RestoreRenamedAt == nil {
		t.Fatalf("the user list must filter the administrator renamed by the restore with its original username, got %+v", items)
	}
	if err := systemuser.User().MarkRestoreRenameHandled(adminCtx, leaverID); err != nil {
		t.Fatal(err)
	}
	if items := renamedUsers(); len(items) != 0 {
		t.Errorf("an administrator marked handled must leave the renamed filter, got %+v", items)
	}
}
