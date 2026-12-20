package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/passwordreset"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const memberAccountPassword = "Member-Account-Pass-6153!"

// memberAccountFixture 描述测试会员的初始资料；verified 为真时邮箱已验证。
type memberAccountFixture struct {
	email    string
	verified bool
	points   int64
	balance  int64
}

// createMemberAccountFixture 在默认租户建一个启用、有本地密码的会员，并在 Redis 里放一个密码登录会话。
func createMemberAccountFixture(t *testing.T, ctx context.Context, tx gdb.TX, in memberAccountFixture) (entity.TenantMember, model.MemberPortalAuthenticatedInput, error) {
	t.Helper()
	id := snowflake.GenID()
	userID, err := generateMemberUserID()
	if err != nil {
		return entity.TenantMember{}, model.MemberPortalAuthenticatedInput{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(memberAccountPassword), bcrypt.MinCost)
	if err != nil {
		return entity.TenantMember{}, model.MemberPortalAuthenticatedInput{}, err
	}
	username := fmt.Sprintf("account_member_%d", id)
	data := do.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: userID, Username: username, Password: string(hash),
		Email: in.email, Status: consts.StatusEnabled, LocalLoginEnabled: true, Points: in.points, Balance: in.balance}
	if in.verified {
		data.EmailVerifiedAt = gtime.Now()
	}
	if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
		return entity.TenantMember{}, model.MemberPortalAuthenticatedInput{}, err
	}
	version, err := systemsession.EnsureMemberSessionVersionTx(ctx, tx, consts.DefaultTenantId, id)
	if err != nil {
		return entity.TenantMember{}, model.MemberPortalAuthenticatedInput{}, err
	}
	sessionID := fmt.Sprintf("account-session-%d", id)
	if err := saveMemberSourceSession(ctx, consts.DefaultTenantId, id, sessionID, 600, memberSessionSource{Method: "password"}); err != nil {
		return entity.TenantMember{}, model.MemberPortalAuthenticatedInput{}, err
	}
	t.Cleanup(func() {
		_, _ = g.Redis().Del(context.Background(), membersessions.Key(consts.DefaultTenantId, id, sessionID))
	})
	member := entity.TenantMember{Id: id, TenantId: consts.DefaultTenantId, UserId: userID, Username: username, Email: in.email, Points: in.points, Balance: in.balance, Status: consts.StatusEnabled}
	auth := model.MemberPortalAuthenticatedInput{TenantId: consts.DefaultTenantId, MemberId: id, Username: username, SessionId: sessionID, SessionVersion: version}
	return member, auth, nil
}

// captureMemberEmailCodes 把验证邮箱的投递换成同步记录，并让平台邮件服务按 ready 返回是否可用。
func captureMemberEmailCodes(t *testing.T, ready bool) *[]passwordreset.Delivery {
	t.Helper()
	deliveries := &[]passwordreset.Delivery{}
	previousDeliver, previousReady := memberEmailCodeDeliver, memberEmailReady
	memberEmailCodeDeliver = func(_ context.Context, delivery passwordreset.Delivery) {
		*deliveries = append(*deliveries, delivery)
	}
	memberEmailReady = func(context.Context) bool { return ready }
	t.Cleanup(func() { memberEmailCodeDeliver, memberEmailReady = previousDeliver, previousReady })
	return deliveries
}

func memberEmailState(ctx context.Context, tx gdb.TX, memberID int64) (string, bool, error) {
	row, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: memberID}).
		Fields("email, email_verified_at IS NOT NULL AS verified").One()
	if err != nil {
		return "", false, err
	}
	return row["email"].String(), row["verified"].Bool(), nil
}

func wrongMemberEmailCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

// 获取验证码要先通过再验证（许可只核对不消费），并且平台邮件服务可用；验证码只发到提交的新邮箱，用验证邮箱的用途。
func TestMemberEmailCodeRequiresGrantAndMailPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		deliveries := captureMemberEmailCodes(t, false)
		grant, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		input := model.MemberEmailCodeInput{Auth: auth, Grant: grant, Email: "New.Address@Example.com"}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, input); err == nil || !strings.Contains(err.Error(), "邮件服务") {
			return fmt.Errorf("sending must be refused while platform email is not ready, got %v", err)
		}
		if len(*deliveries) != 0 {
			return fmt.Errorf("a refused request must not send a code, got %d", len(*deliveries))
		}
		deliveries = captureMemberEmailCodes(t, true)
		missing, _ := memberoauth.Random()
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: missing, Email: "new.address@example.com"}); err == nil || !hasErrorKey(err, "member_auth.reauthentication_required") {
			return fmt.Errorf("sending without a re-authentication grant must be refused, got %v", err)
		}
		other, err := memberIssueOperationTx(ctx, tx, auth, "change_phone", "password", 0, "")
		if err != nil {
			return err
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: other, Email: "new.address@example.com"}); err == nil || !hasErrorKey(err, "member_auth.reauthentication_required") {
			return fmt.Errorf("a grant for another action must not send email codes, got %v", err)
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: grant, Email: "not-an-email"}); err == nil {
			return fmt.Errorf("an invalid address must be refused")
		}
		if len(*deliveries) != 0 {
			return fmt.Errorf("refused requests must not send codes, got %d", len(*deliveries))
		}
		out, err := NewMemberAuthService().SendEmailCode(ctx, input)
		if err != nil {
			return fmt.Errorf("a valid grant with ready email must send a code: %w", err)
		}
		if out.RetryAfter != 60 || out.ExpiresIn != 600 {
			return fmt.Errorf("unexpected send result %+v", out)
		}
		if len(*deliveries) != 1 {
			return fmt.Errorf("expected one delivery, got %d", len(*deliveries))
		}
		sent := (*deliveries)[0]
		if sent.Realm != passwordreset.RealmMemberEmail || sent.Channel != passwordreset.ChannelEmail || sent.Receiver != "new.address@example.com" || sent.TenantID != consts.DefaultTenantId || len(sent.Code) != 6 {
			return fmt.Errorf("the code must go to the new address as an email verification, got realm=%s channel=%s", sent.Realm, sent.Channel)
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, input); err == nil || !hasErrorKey(err, "member_auth.auth_rate_limited") {
			return fmt.Errorf("a second code inside the resend gap must be refused, got %v", err)
		}
		// 发送验证码只核对许可，提交验证码时才消费。
		if _, err := memberConsumeOperationTx(ctx, tx, auth, grant, "change_email"); err != nil {
			return fmt.Errorf("sending a code must not consume the grant: %w", err)
		}
		email, verified, err := memberEmailState(ctx, tx, member.Id)
		if err != nil || email != "" || verified {
			return fmt.Errorf("sending a code must not change the stored email (%q, %v, %v)", email, verified, err)
		}
		return nil
	})
}

// 提交验证码：错误、换了邮箱的验证码都不通过；正确时保存邮箱并记为已验证、消费许可；同一许可不能再用。
func TestMemberEmailChangeVerifiesCodeAndConsumesGrantPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		deliveries := captureMemberEmailCodes(t, true)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "old@example.com"})
		if err != nil {
			return err
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: grant, Email: "fresh@example.com"}); err != nil {
			return err
		}
		code := (*deliveries)[len(*deliveries)-1].Code
		change := model.MemberEmailChangeInput{Auth: auth, Grant: grant, Email: "fresh@example.com", Code: wrongMemberEmailCode(code)}
		if err := NewMemberAuthService().ChangeEmail(ctx, change); err == nil || !hasErrorKey(err, "member_auth.email_code_invalid") {
			return fmt.Errorf("a wrong code must be rejected, got %v", err)
		}
		change.Code, change.Email = code, "someone-else@example.com"
		if err := NewMemberAuthService().ChangeEmail(ctx, change); err == nil || !hasErrorKey(err, "member_auth.email_code_invalid") {
			return fmt.Errorf("a code issued for another address must be rejected, got %v", err)
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "old@example.com" || verified {
			return fmt.Errorf("failed attempts must not change the email (%q, %v, %v)", email, verified, err)
		}
		change.Email = "Fresh@Example.com"
		if err := NewMemberAuthService().ChangeEmail(ctx, change); err != nil {
			return fmt.Errorf("the right code must change the email: %w", err)
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "fresh@example.com" || !verified {
			return fmt.Errorf("the new email must be stored and verified (%q, %v, %v)", email, verified, err)
		}
		if err := NewMemberAuthService().ChangeEmail(ctx, change); err == nil {
			return fmt.Errorf("the consumed grant and code must not change the email again")
		}
		if _, err := memberConsumeOperationTx(ctx, tx, auth, grant, "change_email"); err == nil {
			return fmt.Errorf("changing the email must consume the grant")
		}
		profile, err := NewMemberService().PortalProfile(ctx, &model.MemberPortalProfileInput{TenantId: auth.TenantId, MemberId: auth.MemberId, Username: auth.Username, SessionId: auth.SessionId, SessionVersion: auth.SessionVersion})
		if err != nil {
			return err
		}
		if profile.Email != "fresh@example.com" || !profile.EmailVerified || !profile.EmailChangeAvailable {
			return fmt.Errorf("the profile must show the verified email and the change entry, got %+v", profile)
		}
		// 新邮箱与当前已验证的邮箱相同：拒绝，不发验证码。
		again, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		before := len(*deliveries)
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: again, Email: " FRESH@example.com "}); err == nil || !strings.Contains(err.Error(), "相同") {
			return fmt.Errorf("the current verified address must be rejected, got %v", err)
		}
		if len(*deliveries) != before {
			return fmt.Errorf("no code may be sent for the current verified address")
		}
		events, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: consts.DefaultTenantId, MemberId: member.Id, Action: "change_email"}).Count()
		if err != nil || events != 1 {
			return fmt.Errorf("the email change must be audited once, got %d (%v)", events, err)
		}
		return nil
	})
}

// 输错 5 次后验证码作废，之后正确的验证码也不能用；邮箱未验证时可以为同一地址获取验证码（验证后台录入的邮箱）。
func TestMemberEmailCodeIsInvalidatedAfterFiveWrongAttemptsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		deliveries := captureMemberEmailCodes(t, true)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "typed-by-admin@example.com"})
		if err != nil {
			return err
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: auth, Grant: grant, Email: "typed-by-admin@example.com"}); err != nil {
			return fmt.Errorf("an unverified current address may be verified: %w", err)
		}
		code := (*deliveries)[len(*deliveries)-1].Code
		change := model.MemberEmailChangeInput{Auth: auth, Grant: grant, Email: "typed-by-admin@example.com", Code: wrongMemberEmailCode(code)}
		for attempt := 1; attempt <= passwordreset.MaxAttempts; attempt++ {
			if err := NewMemberAuthService().ChangeEmail(ctx, change); err == nil || !hasErrorKey(err, "member_auth.email_code_invalid") {
				return fmt.Errorf("wrong attempt %d must fail, got %v", attempt, err)
			}
		}
		change.Code = code
		if err := NewMemberAuthService().ChangeEmail(ctx, change); err == nil || !hasErrorKey(err, "member_auth.email_code_invalid") {
			return fmt.Errorf("the right code must be rejected after %d wrong attempts, got %v", passwordreset.MaxAttempts, err)
		}
		if _, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || verified {
			return fmt.Errorf("the email must stay unverified (%v, %v)", verified, err)
		}
		return nil
	})
}

// 解除邮箱需要许可：清空邮箱和验证时间并消费许可；没有邮箱时拒绝。两个会员可以验证同一个邮箱。
func TestMemberEmailUnbindAndSharedAddressPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		ctx = memberResetContext(ctx)
		deliveries := captureMemberEmailCodes(t, true)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "shared@example.com", verified: true})
		if err != nil {
			return err
		}
		_, otherAuth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		otherGrant, err := memberIssueOperationTx(ctx, tx, otherAuth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		if _, err := NewMemberAuthService().SendEmailCode(ctx, model.MemberEmailCodeInput{Auth: otherAuth, Grant: otherGrant, Email: "shared@example.com"}); err != nil {
			return err
		}
		if err := NewMemberAuthService().ChangeEmail(ctx, model.MemberEmailChangeInput{Auth: otherAuth, Grant: otherGrant, Email: "shared@example.com", Code: (*deliveries)[len(*deliveries)-1].Code}); err != nil {
			return fmt.Errorf("another member may verify the same address: %w", err)
		}
		wrongAction, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().UnbindEmail(ctx, model.MemberCredentialInput{Auth: auth, Grant: wrongAction}); err == nil || !hasErrorKey(err, "member_auth.reauthentication_required") {
			return fmt.Errorf("unbinding needs its own grant, got %v", err)
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "unbind_email", "password", 0, "")
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().UnbindEmail(ctx, model.MemberCredentialInput{Auth: auth, Grant: grant}); err != nil {
			return err
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "" || verified {
			return fmt.Errorf("unbinding must clear the email and its verification (%q, %v, %v)", email, verified, err)
		}
		if err := NewMemberAuthService().UnbindEmail(ctx, model.MemberCredentialInput{Auth: auth, Grant: grant}); err == nil {
			return fmt.Errorf("the consumed grant must not be reused")
		}
		again, err := memberIssueOperationTx(ctx, tx, auth, "unbind_email", "password", 0, "")
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().UnbindEmail(ctx, model.MemberCredentialInput{Auth: auth, Grant: again}); err == nil || !strings.Contains(err.Error(), "未绑定邮箱") {
			return fmt.Errorf("unbinding without an email must be refused, got %v", err)
		}
		return nil
	})
}

// 会员中心保存资料不再改邮箱：已验证的邮箱保持原值和验证状态。
func TestMemberPortalProfileUpdateKeepsEmailPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "kept@example.com", verified: true})
		if err != nil {
			return err
		}
		if err := NewMemberService().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "新昵称", RealName: "张三"}); err != nil {
			return err
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "kept@example.com" || !verified {
			return fmt.Errorf("saving the profile must keep the verified email (%q, %v, %v)", email, verified, err)
		}
		return nil
	})
}

// 后台编辑：邮箱不变时保持验证状态；改了邮箱（包括清空）验证状态清除。
func TestMemberAdminEditResetsEmailVerificationPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		member, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "admin-kept@example.com", verified: true})
		if err != nil {
			return err
		}
		edit := &model.MemberUpdateInput{Id: member.Id, MemberCreateInput: model.MemberCreateInput{Username: member.Username, Email: "Admin-Kept@example.com", Nickname: "后台改昵称", Status: consts.StatusEnabled}}
		if err := NewMemberService().Update(ctx, edit); err != nil {
			return err
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "admin-kept@example.com" || !verified {
			return fmt.Errorf("an unchanged email must stay verified (%q, %v, %v)", email, verified, err)
		}
		list, err := NewMemberService().List(ctx, &model.MemberListInput{Keyword: member.Username, Page: 1, PageSize: 10, Status: -1})
		if err != nil {
			return err
		}
		if len(list.Items) != 1 || !list.Items[0].EmailVerified {
			return fmt.Errorf("the admin list must show the email as verified, got %+v", list.Items)
		}
		edit.Email = "admin-new@example.com"
		if err := NewMemberService().Update(ctx, edit); err != nil {
			return err
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "admin-new@example.com" || verified {
			return fmt.Errorf("a changed email must lose its verification (%q, %v, %v)", email, verified, err)
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: member.Id}).Data(do.TenantMember{EmailVerifiedAt: gtime.Now()}).Update(); err != nil {
			return err
		}
		edit.Email = ""
		if err := NewMemberService().Update(ctx, edit); err != nil {
			return fmt.Errorf("clearing a verified email must succeed: %w", err)
		}
		if email, verified, err := memberEmailState(ctx, tx, member.Id); err != nil || email != "" || verified {
			return fmt.Errorf("a cleared email must lose its verification (%q, %v, %v)", email, verified, err)
		}
		return nil
	})
}
