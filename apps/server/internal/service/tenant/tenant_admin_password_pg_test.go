package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"github.com/gogf/gf/v2/errors/gerror"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/service/system/protection"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// resetTargetTenant 在测试事务里建一个租户和若干后台用户；withAdmin 为 true 时给第一个用户绑定内置租户管理员角色。
// 返回租户 ID 和用户 ID（第一个是管理员候选，第二个是普通用户）。
func resetTargetTenant(ctx context.Context, tx gdb.TX, withAdmin bool) (string, []int64, error) {
	tenantID := fmt.Sprintf("pwreset_%d", snowflake.GenID()%1_000_000_000)
	if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
		return "", nil, err
	}
	users := []int64{snowflake.GenID(), snowflake.GenID()}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for i, id := range users {
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: tenantID, Username: fmt.Sprintf("u%d_%d", i, id), Password: "unusable-test-hash",
				RealName: "租户用户", Status: consts.StatusEnabled, LocalLoginEnabled: true, LockedUntil: gtime.New(time.Now().Add(time.Hour))}).Insert(); err != nil {
				return err
			}
		}
		if !withAdmin {
			return nil
		}
		roleID := snowflake.GenID()
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: roleID, TenantId: tenantID, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin, DataScope: 1, Status: 1, IsBuiltin: true}).Insert(); err != nil {
			return err
		}
		_, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: tenantID, UserId: users[0], RoleId: roleID}).Insert()
		return err
	})
	return tenantID, users, err
}

func confirmedPlatformActor(ctx context.Context, tx gdb.TX, code string) (context.Context, error) {
	if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
		return nil, err
	}
	ctx, _ = tenancy.WithAfterCommitHooks(ctx)
	return protection.Confirm(ctx, code)
}

// 平台管理员为租户管理员生成临时密码：只显示一次、满足密码规则；账号要求下次改密、解除锁定、旧会话失效，
// 把重置交给操作日志（不含密码）并给该用户发站内信。普通用户不在候选范围内，不能被重置。
func TestPlatformResetsTenantAdminPasswordPostgres(t *testing.T) {
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID, users, err := resetTargetTenant(ctx, tx, true)
		if err != nil {
			return err
		}
		if _, e := Default().ResetAdminPassword(ctx, tenantID, users[0], false, ""); gerror.Code(e).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("expected step-up, got %v", e)
		}
		ctx, err = confirmedPlatformActor(ctx, tx, f.OperatorCode)
		if err != nil {
			return err
		}
		candidates, err := Default().AdminCandidates(ctx, tenantID)
		if err != nil {
			return err
		}
		if candidates.FallbackAll || len(candidates.Items) != 1 || candidates.Items[0].UserID != users[0] || !candidates.Items[0].IsTenantAdmin {
			return fmt.Errorf("candidates must be exactly the tenant admin: %+v", candidates)
		}
		if _, err := Default().ResetAdminPassword(ctx, tenantID, users[1], false, ""); err == nil || !strings.Contains(err.Error(), "只能重置该租户管理员的密码") {
			return fmt.Errorf("an ordinary user must not be reset while the tenant has an admin, got %v", err)
		}
		const versionBefore = 1
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.Exec("INSERT INTO shared.auth_session_version (tenant_id, principal_type, principal_id, version) VALUES ($1, 'admin', $2, $3)", tenantID, users[0], versionBefore)
			return err
		}); err != nil {
			return err
		}
		out, err := Default().ResetAdminPassword(ctx, tenantID, users[0], false, "")
		if err != nil {
			return err
		}
		if len(out.TemporaryPassword) != systemcredential.TemporaryPasswordLength || out.UserID != users[0] {
			return fmt.Errorf("unexpected reset result for user %d, password length %d", out.UserID, len(out.TemporaryPassword))
		}
		if err := systemcredential.ValidatePassword(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID}), out.TemporaryPassword); err != nil {
			return fmt.Errorf("temporary password must satisfy the policy: %w", err)
		}
		return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			return assertTenantAdminReset(ctx, tx, tenantID, users[0], versionBefore, out.TemporaryPassword, f.OperationLog.Changes())
		})
	})
}

// 账号开启了二次验证时，平台重置密码一并清除密钥、恢复码和防重放记录，返回值说明已清除，站内信只发一条并提到二次验证。
// 没有二次验证的账号返回 MfaCleared=false。
func TestPlatformResetTenantAdminPasswordClearsMfaPostgres(t *testing.T) {
	available := envelope.UseProbeKeyForTest(t)
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID, users, err := resetTargetTenant(ctx, tx, true)
		if err != nil {
			return err
		}
		ctx, err = confirmedPlatformActor(ctx, tx, "")
		if err != nil {
			return err
		}
		admin := users[0]
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Id: admin}).
				Data(g.Map{"mfa_secret": "sealed-test-secret", "mfa_enabled_at": gtime.Now(), "mfa_last_used_step": 42, "mfa_recovery_codes": `["unused-hash"]`}).Update()
			if err != nil {
				return err
			}
			// 租户把后台登录 IP 白名单设到了管理员现在不在的网段：平台重置密码时可以一并清空。
			return systemconfig.New().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: tenantID, Key: systemconfig.AdminIPAllowlistKey, Value: "203.0.113.0/24", Name: "后台登录 IP 白名单", Group: "security", Type: "textarea"})
		}); err != nil {
			return err
		}
		available(false)
		if _, err := Default().ResetAdminPassword(ctx, tenantID, admin, true, f.OperatorCode); err == nil {
			return errors.New("master key failure must block password reset")
		}
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Id: admin}).Fields("password,mfa_secret").One()
			if err != nil {
				return err
			}
			if row["password"].String() != "unusable-test-hash" || row["mfa_secret"].String() != "sealed-test-secret" {
				return errors.New("failed reset changed tenant credentials")
			}
			return nil
		}); err != nil {
			return err
		}
		available(true)
		ctx, err = confirmedPlatformActor(ctx, tx, f.OperatorCode)
		if err != nil {
			return err
		}
		out, err := Default().ResetAdminPassword(ctx, tenantID, admin, true, "")
		if err != nil {
			return err
		}
		if !out.MfaCleared || !out.IPAllowlistCleared {
			return fmt.Errorf("the result must say the second factor and the IP allowlist were cleared: %+v", out)
		}
		if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Id: admin}).
				Fields("mfa_secret, mfa_enabled_at, mfa_last_used_step, mfa_recovery_codes::text AS codes").One()
			if err != nil {
				return err
			}
			if !row["mfa_secret"].IsEmpty() || !row["mfa_enabled_at"].IsNil() || row["mfa_last_used_step"].Int64() != 0 || row["codes"].String() != "[]" {
				return fmt.Errorf("the second factor must be cleared: %v", row.Map())
			}
			notices, err := tx.GetAll(`SELECT n.content, n.text_params::text AS params FROM admin_notice n JOIN admin_notice_recipient r ON r.tenant_id=n.tenant_id AND r.notice_id=n.id
				WHERE r.tenant_id=$1 AND r.user_id=$2`, tenantID, admin)
			if err != nil {
				return err
			}
			// 站内信存编码和参数，按查看人的语言读出。
			if len(notices) != 1 {
				return fmt.Errorf("exactly one inbox message expected: %v", notices)
			}
			content := i18n.Stored(ctx, notices[0]["content"].String(), notices[0]["params"].String())
			if !strings.Contains(content, "二次验证") || !strings.Contains(content, "IP 白名单") {
				return fmt.Errorf("one inbox message must mention the cleared second factor and IP allowlist: %q", content)
			}
			english := i18n.Stored(bizctx.WithValues(ctx, bizctx.Values{Language: string(i18n.EnUS)}), notices[0]["content"].String(), notices[0]["params"].String())
			if !strings.Contains(english, "Two-factor verification") || !strings.Contains(english, "IP allowlist") {
				return fmt.Errorf("the English reading must mention both too: %q", english)
			}
			if systemconfig.New().RuntimeStringForTenantTx(ctx, tx, tenantID, systemconfig.AdminIPAllowlistKey, "") != "" {
				return errors.New("the tenant's IP allowlist must be cleared")
			}
			return nil
		}); err != nil {
			return err
		}
		available(false)
		again, err := Default().ResetAdminPassword(ctx, tenantID, admin, true, "")
		if err != nil {
			return err
		}
		if again.MfaCleared || again.IPAllowlistCleared {
			return errors.New("nothing left to clear must not be reported as cleared")
		}
		return nil
	})
}

func assertTenantAdminReset(ctx context.Context, tx gdb.TX, tenantID string, userID, versionBefore int64, password string, changes []operlog.Change) error {
	row, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Id: userID}).Fields("password,must_change_password,locked_until,login_failure_reset_at").One()
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(row["password"].String()), []byte(password)) != nil {
		return errors.New("the temporary password must be stored")
	}
	if !row["must_change_password"].Bool() || row["login_failure_reset_at"].IsNil() || row["locked_until"].GTime().After(gtime.Now()) {
		return fmt.Errorf("reset must require a password change and clear the lock: %v", row.Map())
	}
	version, err := tx.GetValue("SELECT version FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_type='admin' AND principal_id=$2", tenantID, userID)
	if err != nil || version.Int64() <= versionBefore {
		return fmt.Errorf("reset must revoke existing sessions: %d -> %v (%v)", versionBefore, version, err)
	}
	if len(changes) != 1 || changes[0].Type != "tenant" || changes[0].Action != "reset-admin-password" || changes[0].Id != tenantID {
		return fmt.Errorf("reset must hand one change to the operation log, got %+v", changes)
	}
	if after := string(changes[0].After); strings.Contains(after, password) || !strings.Contains(after, fmt.Sprint(userID)) {
		return fmt.Errorf("the operation log must name the user and must not contain the password: %s", after)
	}
	notices, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenantID, UserId: userID}).Count()
	if err != nil || notices != 1 {
		return fmt.Errorf("reset must send one inbox message, got %d (%v)", notices, err)
	}
	return nil
}

// 租户里没有可识别的租户管理员时，列出全部启用的本地用户，可以从中选择重置。
func TestPlatformResetFallsBackToEnabledUsersPostgres(t *testing.T) {
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID, users, err := resetTargetTenant(ctx, tx, false)
		if err != nil {
			return err
		}
		if _, e := Default().ResetAdminPassword(ctx, tenantID, users[0], false, ""); gerror.Code(e).Code() != consts.CodeStepUpRequired {
			return fmt.Errorf("expected step-up, got %v", e)
		}
		ctx, err = confirmedPlatformActor(ctx, tx, f.OperatorCode)
		if err != nil {
			return err
		}
		candidates, err := Default().AdminCandidates(ctx, tenantID)
		if err != nil {
			return err
		}
		if !candidates.FallbackAll || len(candidates.Items) != 2 || candidates.Items[0].IsTenantAdmin {
			return fmt.Errorf("candidates must fall back to every enabled user: %+v", candidates)
		}
		_, err = Default().ResetAdminPassword(ctx, tenantID, users[1], false, "")
		return err
	})
}

// 只有平台（默认租户）用户、且持有 tenant:admin-password:reset 才能重置；平台租户自己的用户不能在这里重置。
func TestPlatformResetTenantAdminPasswordRequiresPlatformPermissionPostgres(t *testing.T) {
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenantID, users, err := resetTargetTenant(ctx, tx, true)
		if err != nil {
			return err
		}
		tenantActor := bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID, UserID: users[0]})
		if _, err := Default().ResetAdminPassword(tenantActor, tenantID, users[0], false, ""); err == nil || !strings.Contains(err.Error(), "只有平台管理员") {
			return fmt.Errorf("a tenant user must be rejected, got %v", err)
		}
		if _, err := Default().AdminCandidates(tenantActor, tenantID); err == nil || !strings.Contains(err.Error(), "只有平台管理员") {
			return fmt.Errorf("a tenant user must not list admins, got %v", err)
		}
		if _, err := Default().ResetAdminPassword(ctx, consts.DefaultTenantId, 1, false, ""); err == nil || !strings.Contains(err.Error(), "平台租户不能") {
			return fmt.Errorf("the platform tenant itself must be rejected, got %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"tenant:list"}); err != nil {
			return err
		}
		if _, err := Default().ResetAdminPassword(ctx, tenantID, users[0], false, ""); err == nil || !strings.Contains(err.Error(), "没有重置租户管理员密码的权限") {
			return fmt.Errorf("a platform user without the permission code must be rejected, got %v", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{TenantAdminPasswordResetCode}); err != nil {
			return err
		}
		ctx, err = confirmedPlatformActor(ctx, tx, f.OperatorCode)
		if err != nil {
			return err
		}
		_, err = Default().ResetAdminPassword(ctx, tenantID, users[0], false, "")
		return err
	})
}
