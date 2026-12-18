package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemauth "vogo/internal/service/system/auth"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func fixtureClientIP(ctx context.Context) context.Context {
	id := snowflake.GenID()
	return bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.18.%d.%d", id%250, id/250%250)})
}

func setFixtureUserPassword(ctx context.Context, tx gdb.TX, userID int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		return err
	}
	_, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID}).
		Data(do.AdminUser{Password: string(hash), LocalLoginEnabled: true}).Update()
	return err
}

// 「要求后台账号开启二次验证」默认关闭（新装系统偏宽松），开启后未绑定的本地账号仍拿到令牌，但带着必须先绑定的标记；
// 已开启的账号和企业身份源账号不受影响。配置按平台和每个租户分别设置，不继承。
func TestAdminMfaRequirementFlagsUnboundAccountsPostgres(t *testing.T) {
	if def, ok := systemconfig.DefinitionFor(systemconfig.AdminMfaRequiredKey); !ok || def.Inherit || def.Default != "false" {
		t.Fatalf("security.mfa.requireAdmin must default to off and be set per tenant, got %+v", def)
	}
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		const password = "Mfa-Required-6620!"
		if err := setFixtureUserPassword(ctx, tx, f.User, password); err != nil {
			return err
		}
		if systemcredential.AdminMfaRequiredTx(ctx, tx, tenant) || systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenant, 0, nil, false) {
			return errors.New("MFA must not be required by default")
		}
		if err := requireAdminMfaTx(ctx, tx, tenant); err != nil {
			return err
		}
		if !systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenant, 0, nil, false) {
			return errors.New("an unbound local account must be asked to bind MFA")
		}
		if systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenant, 42, nil, false) {
			return errors.New("enterprise identity accounts must not be asked to bind MFA")
		}
		if systemcredential.AccountMfaSetupRequiredTx(ctx, tx, tenant, 0, gtime.Now(), false) {
			return errors.New("an account with MFA enabled must not be asked again")
		}
		out, err := systemauth.Auth().Login(fixtureClientIP(ctx), model.LoginInput{TenantID: tenant, Username: f.Username, Password: password})
		if err != nil {
			return err
		}
		if out.AccessToken == "" || !out.MfaSetupRequired || out.MfaRequired {
			return fmt.Errorf("an unbound account must get a token flagged for MFA setup, got %+v", out)
		}
		self := bizctx.WithValues(ctx, bizctx.Values{UserID: f.User, Username: f.Username})
		info, err := systemuser.User().GetUserInfo(self, f.User)
		if err != nil {
			return err
		}
		if !info.MfaSetupRequired {
			return errors.New("user info must carry the MFA setup flag for the frontend redirect")
		}
		status, err := systemuser.AccountMfa().Status(self)
		if err != nil {
			return err
		}
		if !status.Required || status.Enabled {
			return fmt.Errorf("status must show MFA as required and not enabled, got %+v", status)
		}
		return nil
	})
}

// 管理员重置：清空密钥、恢复码和防重放记录，提升会话版本让令牌失效，并给本人发站内消息；不能重置自己，也受数据范围限制。
func TestResetUserMfaPostgres(t *testing.T) {
	var notices []int64
	previous := systemuser.RegisteredAccountSecurityNotifier
	systemuser.RegisteredAccountSecurityNotifier = func(_ context.Context, _ string, userId int64, sourceKey string, text inbox.SystemText) error {
		if !strings.HasPrefix(sourceKey, "account-mfa-reset:") || text.TitleKey != systemuser.AccountMfaResetNotice.TitleKey {
			return fmt.Errorf("unexpected notice %q %q", sourceKey, text.TitleKey)
		}
		notices = append(notices, userId)
		return nil
	}
	t.Cleanup(func() { systemuser.RegisteredAccountSecurityNotifier = previous })

	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		if err := seedAccountMfaTx(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		before, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, tenant, f.User)
		if err != nil {
			return err
		}
		if err := systemuser.User().ResetMfa(ctx, f.Actor); err == nil {
			return errors.New("an administrator must not reset their own MFA from the user list")
		}
		if err := systemuser.User().ResetMfa(ctx, f.User); err != nil {
			return fmt.Errorf("reset MFA: %w", err)
		}
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenant, f.User)
		if err != nil {
			return err
		}
		if state.MfaSecret != "" || state.MfaEnabledAt != nil || state.MfaLastUsedStep != 0 || len(state.RecoveryHashes()) != 0 {
			return fmt.Errorf("reset must clear every MFA column, got %+v", state)
		}
		after, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalAdmin, f.User)
		if err != nil {
			return err
		}
		if after <= before {
			return fmt.Errorf("reset must revoke sessions, version %d -> %d", before, after)
		}
		if len(notices) != 1 || notices[0] != f.User {
			return fmt.Errorf("reset must notify the account owner once, got %v", notices)
		}
		if err := systemuser.User().ResetMfa(ctx, f.User); err == nil || !strings.Contains(err.Error(), "无需重置") {
			return fmt.Errorf("resetting an account without MFA must be reported, got %v", err)
		}
		if err := systemuser.ResetUserMfa(ctx, tenant, f.User); err != nil || len(notices) != 1 {
			return fmt.Errorf("ResetUserMfa without MFA must be a silent no-op, err=%v notices=%v", err, notices)
		}

		if err := seedAccountMfaTx(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:user:resetMfa"}); err != nil {
			return err
		}
		if err := systemuser.User().ResetMfa(ctx, f.User); err == nil {
			return errors.New("an administrator limited to their own data must not reset another account")
		}
		if state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenant, f.User); err != nil || !state.Enabled() {
			return fmt.Errorf("a rejected reset must leave MFA on, err=%v", err)
		}
		return nil
	})
}

// 管理员只能重置本租户的账号：另一个租户的账号 ID 查不到，二次验证保持不变。
func TestResetUserMfaCannotCrossTenantsPostgres(t *testing.T) {
	other := pgtest.NewTenant(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		outsider := snowflake.GenID()
		if err := tenancy.SetTenantScopeTx(ctx, tx, other); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: outsider, TenantId: other, Username: fmt.Sprintf("mfa_outsider_%d", outsider), Password: "unusable-test-hash", RealName: "其他租户账号", Status: 1}).Insert(); err != nil {
			return err
		}
		if err := seedAccountMfaTx(ctx, tx, other, outsider); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		if err := systemuser.User().ResetMfa(ctx, outsider); err == nil {
			return errors.New("an administrator must not reset an account in another tenant")
		}
		if err := systemuser.ResetUserMfa(ctx, consts.DefaultTenantId, outsider); err == nil {
			return errors.New("ResetUserMfa must not find an account of another tenant")
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, other); err != nil {
			return err
		}
		state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, other, outsider)
		if err != nil {
			return err
		}
		if !state.Enabled() {
			return errors.New("the other tenant's MFA must be left untouched")
		}
		return tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId)
	})
}

// 企业身份源（SSO/LDAP）登录由身份源负责认证强度：即使账号留有二次验证数据、租户要求二次验证，也直接签发令牌。
func TestExternalIdentityLoginSkipsMfaPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		sourceID, identityID := snowflake.GenID(), snowflake.GenID()
		if err := pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Data(do.AdminIdentitySource{Id: sourceID, TenantId: tenant, Name: "目录", Kind: "ldap", Status: 1, Version: 1, Settings: gjson.New(map[string]any{})}).Insert()); err != nil {
			return err
		}
		if err := pgmodel.RequireOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{
			Id: identityID, TenantId: tenant, SourceId: sourceID, ExternalId: "mfa-person", Username: f.Username, UserId: f.User,
			Status: "active", SourceVersion: 1, VerifiedAt: gtime.Now(), ValidUntil: gtime.Now().Add(time.Hour),
		}).Insert()); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{IdentitySourceId: sourceID, LocalLoginEnabled: false}).Update(); err != nil {
			return err
		}
		if err := seedAccountMfaTx(ctx, tx, tenant, f.User); err != nil {
			return err
		}
		if err := requireAdminMfaTx(ctx, tx, tenant); err != nil {
			return err
		}
		out, err := systemauth.Auth().Login(fixtureClientIP(ctx), model.LoginInput{TenantID: tenant, Username: f.Username, ExternalIdentityID: identityID})
		if err != nil {
			return fmt.Errorf("external identity login: %w", err)
		}
		if out.MfaRequired || out.MfaSetupRequired || out.AccessToken == "" {
			return fmt.Errorf("an external identity login must not ask for MFA, got %+v", out)
		}
		return nil
	})
}
