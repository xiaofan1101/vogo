package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// attachTestLoginPhoneTx 给会员绑一个已验证的登录手机号（号码每次随机），返回手机号身份和号码。
func attachTestLoginPhoneTx(ctx context.Context, tx gdb.TX, memberID int64) (entity.TenantMemberPhoneIdentity, string, error) {
	phone := fmt.Sprintf("+86139%08d", snowflake.GenID()%100000000)
	phoneHash, err := memberPhoneHash(ctx, "default", phone)
	if err != nil {
		return entity.TenantMemberPhoneIdentity{}, "", err
	}
	keyVersion, err := memberPhoneKeyVersion(ctx)
	if err != nil {
		return entity.TenantMemberPhoneIdentity{}, "", err
	}
	identity, err := memberAttachPhoneTx(ctx, tx, "default", memberID, entity.TenantMemberSmsChallenge{PhoneHash: phoneHash, KeyVersion: keyVersion}, phone)
	return identity, phone, err
}

// enableTestMemberSMSTx 打开默认租户的会员短信登录（只写配置，不建渠道和模板），enabled 为 false 时关闭。
func enableTestMemberSMSTx(ctx context.Context, tx gdb.TX, enabled bool) error {
	settings := defaultMemberSMSSettings()
	settings.Enabled, settings.ConfigVersion, settings.SecurityVersion = enabled, 1, 1
	return saveMemberSMSConfigTx(ctx, tx, "default", settings)
}

// 一次性操作许可只在签发它的再验证方式仍然可用时有效：短信再验证签发的许可要求那个登录手机号还在用、短信登录还开着；
// 第三方再验证签发的许可要求那个第三方身份还绑着、登录配置还可用。否则改凭据前要重新验证。
func TestOperationGrantRequiresTheReauthenticationSourceStillUsablePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		m, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		if err = enableTestMemberSMSTx(ctx, tx, true); err != nil {
			return err
		}
		phone, _, err := attachTestLoginPhoneTx(ctx, tx, m.Id)
		if err != nil {
			return err
		}
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		social, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: fmt.Sprintf("grant-%d", m.Id)}, gtime.Now())
		if err != nil {
			return err
		}
		for _, source := range []struct {
			kind      string
			id        int64
			revokeTx  func() error
			afterWhat string
		}{
			{"sms", phone.Id, func() error { return enableTestMemberSMSTx(ctx, tx, false) }, "SMS login was turned off"},
			{"social", social.Id, func() error {
				_, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: "default", Id: social.Id}).Data(do.TenantMemberIdentity{Status: "unlinked"}).Update()
				return err
			}, "the external account was unlinked"},
		} {
			usable, err := memberIssueOperationTx(ctx, tx, auth, "change_email", source.kind, source.id, "")
			if err != nil {
				return err
			}
			if _, err = memberConsumeOperationTx(ctx, tx, auth, usable, "change_email"); err != nil {
				return fmt.Errorf("%s grant with a usable source was rejected: %w", source.kind, err)
			}
			stale, err := memberIssueOperationTx(ctx, tx, auth, "change_email", source.kind, source.id, "")
			if err != nil {
				return err
			}
			if err = source.revokeTx(); err != nil {
				return err
			}
			if _, err = memberConsumeOperationTx(ctx, tx, auth, stale, "change_email"); !hasErrorKey(err, "member_auth.reauthentication_required") {
				t.Fatalf("%s grant still accepted after %s: %v", source.kind, source.afterWhat, err)
			}
		}
		return nil
	})
}

// 会员解绑第三方账号：凭密码再验证拿到的 unbind 许可，身份改成 unlinked、security_version 加 1，会员的会话版本加 1，
// 旧会话全部作废（Redis 里的会话也清掉）。
func TestUnbindUnlinksTheExternalIdentityAndEndsSessionsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		m, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		p, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		identity, err := memberAttachExternalTx(ctx, tx, "default", m, p, memberoauth.Identity{Subject: fmt.Sprintf("unbind-%d", m.Id)}, gtime.Now())
		if err != nil {
			return err
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "unbind", "password", 0, "")
		if err != nil {
			return err
		}
		if err = NewMemberAuthService().Unbind(ctx, model.MemberCredentialInput{Auth: auth, Grant: grant, IdentityID: identity.Id}); err != nil {
			return err
		}
		row, err := memberIdentityRowTx(ctx, tx, identity.Id)
		if err != nil {
			return err
		}
		if row.Status != "unlinked" || row.SecurityVersion != identity.SecurityVersion+1 {
			t.Fatalf("unbound identity: status=%s version=%d", row.Status, row.SecurityVersion)
		}
		return assertMemberSessionsEnded(t, ctx, tx, auth)
	})
}

// 会员解绑登录手机号：凭密码再验证拿到的 unbind_phone 许可，正在用的手机号身份改成 unlinked、security_version 加 1，旧会话
// 作废；没绑手机号时报 phone_not_bound。
func TestUnbindPhoneUnlinksTheLoginPhonePostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		m, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		unbind := func() error {
			grant, err := memberIssueOperationTx(ctx, tx, auth, "unbind_phone", "password", 0, "")
			if err != nil {
				return err
			}
			return NewMemberAuthService().PhoneChange(ctx, model.MemberCredentialInput{Auth: auth, Grant: grant, Action: "unbind_phone"})
		}
		if err = unbind(); !hasErrorKey(err, "member_auth.phone_not_bound") {
			t.Fatalf("unbinding a phone that was never bound: %v", err)
		}
		phone, _, err := attachTestLoginPhoneTx(ctx, tx, m.Id)
		if err != nil {
			return err
		}
		if err = unbind(); err != nil {
			return err
		}
		var row entity.TenantMemberPhoneIdentity
		if err = dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: "default", Id: phone.Id}).Fields("status,security_version").Scan(&row); err != nil {
			return err
		}
		if row.Status != "unlinked" || row.SecurityVersion != phone.SecurityVersion+1 {
			t.Fatalf("unbound phone: status=%s version=%d", row.Status, row.SecurityVersion)
		}
		return assertMemberSessionsEnded(t, ctx, tx, auth)
	})
}

// assertMemberSessionsEnded 核对凭据变更后会员的会话版本已经加 1、auth 这个会话已从 Redis 清掉。
func assertMemberSessionsEnded(t *testing.T, ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput) error {
	t.Helper()
	version, err := systemsession.EnsureMemberSessionVersionTx(ctx, tx, auth.TenantId, auth.MemberId)
	if err != nil {
		return err
	}
	if version != auth.SessionVersion+1 {
		t.Fatalf("member session version after a credential change: got %d want %d", version, auth.SessionVersion+1)
	}
	if NewMemberService().matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		t.Fatal("the session from before the credential change still works")
	}
	return nil
}
