package member

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	smsservice "vogo/internal/service/sms"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// captureMemberAvatarPurges 把清除个人数据后的头像软删除换成同步记录。
func captureMemberAvatarPurges(t *testing.T) *[]int64 {
	t.Helper()
	purged := &[]int64{}
	previous := memberSoftDeleteAvatar
	memberSoftDeleteAvatar = func(_ context.Context, _ string, attachmentID int64) error {
		*purged = append(*purged, attachmentID)
		return nil
	}
	t.Cleanup(func() { memberSoftDeleteAvatar = previous })
	return purged
}

func memberRowCount(ctx context.Context, model *gdb.Model) (int, error) {
	return model.Ctx(ctx).Count()
}

// 余额未结清时拒绝注销，会员保持原样；许可也没有被消费。
func TestMemberSelfDeleteRefusedWhileBalanceRemainsPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		captureMemberAvatarPurges(t)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{points: 5, balance: 100})
		if err != nil {
			return err
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "delete_account", "password", 0, "")
		if err != nil {
			return err
		}
		err = NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: grant, Username: member.Username})
		if err == nil || !strings.Contains(err.Error(), "余额") || !strings.Contains(err.Error(), "联系商家") {
			return fmt.Errorf("deleting with a balance must be refused with a clear message, got %v", err)
		}
		count, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: member.Id, Username: member.Username, Points: 5}).Count()
		if err != nil || count != 1 {
			return fmt.Errorf("the member must stay unchanged, got %d (%v)", count, err)
		}
		if _, err := memberConsumeOperationTx(ctx, tx, auth, grant, "delete_account"); err != nil {
			return fmt.Errorf("a refused deletion must not use up the grant: %w", err)
		}
		return nil
	})
}

// memberDeletionFixture 是一个资料、积分、登录方式和各类记录都齐全的会员，用来核对删除时不动、到期清除时清干净。
type memberDeletionFixture struct {
	member                                            entity.TenantMember
	auth                                              model.MemberPortalAuthenticatedInput
	avatarID                                          int64
	phoneHash                                         string
	provider                                          memberResolvedProvider
	subject                                           string
	toMemberPhone, toOldPhone, fromChallenge, toOther int64
	challengeID, flowID                               int64
}

const memberDeletionAvatarID int64 = 987654321

func seedMemberForDeletion(t *testing.T, ctx context.Context, tx gdb.TX) (memberDeletionFixture, error) {
	t.Helper()
	var fx memberDeletionFixture
	member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "gone@example.com", verified: true, points: 30})
	if err != nil {
		return fx, err
	}
	fx.member, fx.auth, fx.avatarID = member, auth, memberDeletionAvatarID
	tenant := consts.DefaultTenantId
	contactPhone := fmt.Sprintf("+86138%08d", member.Id%100_000_000)
	if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: member.Id}).Data(do.TenantMember{Phone: contactPhone, Nickname: "小明", RealName: "王小明",
		Gender: 1, Birthday: gtime.New("1990-01-02"), RegisterIp: "203.0.113.9", Remark: "VIP 客户", AvatarAttachmentId: fx.avatarID}).Update(); err != nil {
		return fx, err
	}
	fx.member.Phone = contactPhone
	// 登录手机号：一个当前使用，一个换绑前的旧号（身份已解绑，号码密文还在）。
	phone, oldPhone := memberResetPhone(), memberResetPhone()
	if fx.phoneHash, err = memberPhoneHash(ctx, tenant, phone); err != nil {
		return fx, err
	}
	oldPhoneHash, err := memberPhoneHash(ctx, tenant, oldPhone)
	if err != nil {
		return fx, err
	}
	activeID, oldID := snowflake.GenID(), snowflake.GenID()
	activeCipher, err := memberSeal(ctx, tenant, activeID, "login-phone", phone)
	if err != nil {
		return fx, err
	}
	oldCipher, err := memberSeal(ctx, tenant, oldID, "login-phone", oldPhone)
	if err != nil {
		return fx, err
	}
	for _, row := range []do.TenantMemberPhoneIdentity{
		{Id: activeID, TenantId: tenant, MemberId: member.Id, PhoneCipher: activeCipher, PhoneHash: fx.phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()},
		{Id: oldID, TenantId: tenant, MemberId: member.Id, PhoneCipher: oldCipher, PhoneHash: oldPhoneHash, HashKeyVersion: "test", PhoneMasked: "+86***2222", Status: "unlinked", VerifiedAt: gtime.Now()},
	} {
		if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
			return fx, err
		}
	}
	if fx.provider, err = memberAuthTestProvider(ctx, tx, "github"); err != nil {
		return fx, err
	}
	fx.subject = fmt.Sprintf("github-subject-%d", member.Id)
	if _, err := memberAttachExternalTx(ctx, tx, tenant, member, fx.provider, memberoauth.Identity{Subject: fx.subject, Nickname: "github-nick", UnionID: "union-1"}, gtime.Now()); err != nil {
		return fx, err
	}
	// 登录记录、签到、收件记录、流水。
	if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{Id: snowflake.GenID(), TenantId: tenant, MemberId: member.Id, Username: member.Username, Ip: "203.0.113.9", UserAgent: "test", Success: true}).Insert(); err != nil {
		return fx, err
	}
	if _, err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: snowflake.GenID(), TenantId: tenant, MemberId: member.Id, CheckinDate: gtime.Now(), RewardPoints: 1}).Insert(); err != nil {
		return fx, err
	}
	noticeID := snowflake.GenID()
	if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(do.TenantMemberNotice{Id: noticeID, TenantId: tenant, Title: "注销测试通知", TargetType: "all", Status: 1}).Insert(); err != nil {
		return fx, err
	}
	if _, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Data(do.TenantMemberNoticeRecipient{Id: snowflake.GenID(), TenantId: tenant, NoticeId: noticeID, MemberId: member.Id}).Insert(); err != nil {
		return fx, err
	}
	if _, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: snowflake.GenID(), TenantId: tenant, MemberId: member.Id, ChangeType: memberPointsChangeCheckin, Points: 30, Balance: 30, Reason: memberPointsReasonCheckin}).Insert(); err != nil {
		return fx, err
	}
	// 短信发送记录：发到登录手机号的、发到旧号国内写法的、会员短信验证发出的（号码不同）、发给别人的。
	smsHashes := make([]string, 0, 3)
	for _, target := range []string{phone, strings.TrimPrefix(oldPhone, "+86"), "+8613700002222"} {
		hash, err := smsservice.HashSMSPhone(ctx, target)
		if err != nil {
			return fx, err
		}
		smsHashes = append(smsHashes, hash)
	}
	smsLog := func(phoneHash string) (int64, error) {
		id := snowflake.GenID()
		_, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: id, TenantId: tenant, RequestId: fmt.Sprintf("member-delete-%d", id), TemplateCode: "notice",
			PhoneMasked: "139****1111", PhoneHash: phoneHash, Status: "sent"}).Insert()
		return id, err
	}
	for target, hash := range map[*int64]string{
		&fx.toMemberPhone: smsHashes[0],
		&fx.toOldPhone:    smsHashes[1],
		&fx.fromChallenge: "challenge-phone-hash",
		&fx.toOther:       smsHashes[2],
	} {
		if *target, err = smsLog(hash); err != nil {
			return fx, err
		}
	}
	// 进行中的短信验证和第三方授权。
	fx.challengeID = snowflake.GenID()
	if _, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsChallenge{Id: fx.challengeID, TenantId: tenant, PhoneHash: fx.phoneHash, KeyVersion: "test", PhoneCipher: "pending-cipher",
		Purpose: "change_phone", Generation: 1, CodeMac: "mac", BrowserChallenge: "challenge", MemberId: member.Id, ConfigVersion: 1, RequestId: fmt.Sprintf("req-%d", fx.challengeID),
		SendLogId: fx.fromChallenge, Status: "active", ExpiresAt: gtime.New(time.Now().Add(5 * time.Minute))}).Insert(); err != nil {
		return fx, err
	}
	fx.flowID = snowflake.GenID()
	_, err = dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: fx.flowID, TenantId: tenant, ProviderId: fx.provider.Row.Id, ConfigVersion: 1, StateHash: fmt.Sprintf("state-%d", fx.flowID),
		CompletionChallenge: "challenge", EntryHash: fmt.Sprintf("entry-%d", fx.flowID), Purpose: "bind", Scene: "web", MemberId: member.Id, Origin: "https://member.example.invalid",
		Status: "started", PrivateCipher: "private", ExpiresAt: gtime.New(time.Now().Add(5 * time.Minute))}).Insert()
	return fx, err
}

// deleteOwnAccount 用注销许可注销 fx 的会员。
func deleteOwnAccount(ctx context.Context, tx gdb.TX, fx memberDeletionFixture) error {
	grant, err := memberIssueOperationTx(ctx, tx, fx.auth, "delete_account", "password", 0, "")
	if err != nil {
		return err
	}
	return NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: fx.auth, Grant: grant, Username: fx.member.Username})
}

// backdateMemberDeletion 把会员的删除时间改到 years 年前，模拟保留期已满或未满。
func backdateMemberDeletion(ctx context.Context, tx gdb.TX, memberID int64, years int) error {
	_, err := tx.ExecContext(ctx, "UPDATE tenant_member SET deleted_at = now() - make_interval(years => $1) WHERE tenant_id = $2 AND id = $3", years, consts.DefaultTenantId, memberID)
	return err
}

// 注销只打删除标记：许可只能用于注销且要输入本人账号；成功后删除人为空，资料、积分、头像、登录方式和各类记录都不动，
// 进行中的验证作废、许可用掉、会话失效。账号名和登录方式仍被占用，别人不能拿来注册。
func TestMemberSelfDeleteOnlyMarksTheAccountPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		purged := captureMemberAvatarPurges(t)
		fx, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		tenant, member := consts.DefaultTenantId, fx.member
		otherGrant, err := memberIssueOperationTx(ctx, tx, fx.auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: fx.auth, Grant: otherGrant, Username: member.Username}); err == nil || !hasErrorKey(err, "member_auth.reauthentication_required") {
			return fmt.Errorf("a grant for another action must not delete the account, got %v", err)
		}
		grant, err := memberIssueOperationTx(ctx, tx, fx.auth, "delete_account", "password", 0, "")
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: fx.auth, Grant: grant, Username: "someone_else"}); err == nil || !strings.Contains(err.Error(), "账号") {
			return fmt.Errorf("a wrong username confirmation must be refused, got %v", err)
		}
		before, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalMember, member.Id)
		if err != nil {
			return err
		}
		if err := NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: fx.auth, Grant: grant, Username: " " + strings.ToUpper(member.Username) + " "}); err != nil {
			return fmt.Errorf("deleting with points and no balance must succeed: %w", err)
		}

		var row entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: member.Id}).Scan(&row); err != nil {
			return err
		}
		if row.DeletedAt == nil || row.DeletedBy != 0 || row.AnonymizedAt != nil || row.Username != member.Username || row.Phone != member.Phone || row.Email != "gone@example.com" ||
			row.Nickname != "小明" || row.RealName != "王小明" || row.Points != 30 || row.AvatarAttachmentId != fx.avatarID || row.Password == "" || !row.LocalLoginEnabled {
			return fmt.Errorf("the member must only be marked deleted by its owner, got %+v", row)
		}
		logins, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant, MemberId: member.Id}).Fields("username, ip").All()
		if err != nil || len(logins) != 1 || logins[0]["username"].String() != member.Username || logins[0]["ip"].String() != "203.0.113.9" {
			return fmt.Errorf("login logs must stay unchanged, got %v (%v)", logins, err)
		}
		if live, err := memberRowCount(ctx, dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: tenant, MemberId: member.Id})); err != nil || live != 1 {
			return fmt.Errorf("notice recipients must stay, got %d (%v)", live, err)
		}
		for _, id := range []int64{fx.toMemberPhone, fx.toOldPhone, fx.fromChallenge} {
			if sent, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: id}).Fields("phone_masked").One(); err != nil || sent["phone_masked"].String() != "139****1111" {
				return fmt.Errorf("SMS log %d must stay unchanged until the retention ends, got %v (%v)", id, sent, err)
			}
		}
		if active, err := memberRowCount(ctx, dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: member.Id, Status: "active", PhoneHash: fx.phoneHash})); err != nil || active != 1 {
			return fmt.Errorf("the sign-in phone must stay bound, got %d (%v)", active, err)
		}
		if identity, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || identity.MemberId != member.Id {
			return fmt.Errorf("the third-party account must stay bound to the deleted member, got %d (%v)", identity.MemberId, err)
		}
		// 进行中的验证作废，许可全部用掉，会话失效，头像不动。
		if challenge, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: fx.challengeID}).Fields("status").One(); err != nil || challenge["status"].String() != "expired" {
			return fmt.Errorf("pending SMS challenges must be voided, got %v (%v)", challenge, err)
		}
		if flow, err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant, Id: fx.flowID}).Fields("status").One(); err != nil || flow["status"].String() != "expired" {
			return fmt.Errorf("pending OAuth flows must be voided, got %v (%v)", flow, err)
		}
		if unused, err := dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: tenant, MemberId: member.Id}).WhereNull("consumed_at").Count(); err != nil || unused != 0 {
			return fmt.Errorf("every grant must be used up, %d left (%v)", unused, err)
		}
		if after, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, systemsession.SessionPrincipalMember, member.Id); err != nil || after <= before {
			return fmt.Errorf("deletion must revoke every session, version %d -> %d (%v)", before, after, err)
		}
		if NewMemberService().matchPortalMemberSession(ctx, tenant, member.Id, fx.auth.SessionId, fx.auth.SessionVersion) {
			return fmt.Errorf("the server-side session must be removed")
		}
		if err := NewMemberAuthService().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: fx.auth, Grant: grant, Username: member.Username}); err == nil {
			return fmt.Errorf("the deletion must not be replayed")
		}
		if len(*purged) != 0 {
			return fmt.Errorf("the avatar must stay until the retention ends, got %v", *purged)
		}
		// 账号名仍被占用：别人注册同名账号被拒绝。
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); err == nil || !strings.Contains(err.Error(), "账号名已被占用") {
			return fmt.Errorf("the deleted member's username must stay taken, got %v", err)
		}
		return nil
	})
}

// 无已绑定验证器的会员用密码或网页第三方登录后恢复，保留原资料和积分。受限会话仍须先改密、再绑定验证器。
func TestSelfDeletedMemberIsRestoredBySigningInPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "localhost:5178", ClientIP: fmt.Sprintf("self-restore-%d", snowflake.GenID())})
		for _, method := range []string{"password", "identity"} {
			fx, err := seedMemberForDeletion(t, ctx, tx)
			if err != nil {
				return err
			}
			if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).
				Data(do.TenantMember{MfaRequired: true, PasswordChangeRequestId: snowflake.GenID()}).Update(); err != nil {
				return err
			}
			if err := deleteOwnAccount(ctx, tx, fx); err != nil {
				return err
			}
			var accessToken string
			switch method {
			case "password":
				out, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: fx.member.Username, Password: memberAccountPassword})
				if err != nil || !out.Restored {
					return fmt.Errorf("password login must restore the original account: %v", err)
				}
				accessToken = out.AccessToken
			case "identity":
				out, err := webLoginWithExternalTx(t, ctx, tx, fx.provider, memberoauth.Identity{Subject: fx.subject})
				if err != nil || !out.Restored {
					return fmt.Errorf("third-party login must restore the original account: %v", err)
				}
				accessToken = out.AccessToken
			}
			session := portalSessionFromToken(t, ctx, accessToken)
			if _, pw, mfa, err := NewMemberService().AccessRequirements(ctx, session, "/api/v1/member/checkin"); !pw || !mfa || !hasErrorKey(err, "access.password_change_requested") {
				return fmt.Errorf("%s bypassed the password and MFA setup gates: %v", method, err)
			}
			if err := NewMemberAuthService().Logout(ctx, session); err != nil {
				return err
			}
			var row entity.TenantMember
			if err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).Scan(&row); err != nil || row.Id == 0 || row.Points != 30 || row.Nickname != "小明" {
				return fmt.Errorf("%s: the restored member must be live with its data, got %+v (%v)", method, row, err)
			}
			if count, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, MemberId: fx.member.Id, Action: "account_restored"}).Count(); err != nil || count != 1 {
				return fmt.Errorf("%s: the restore must be audited once, got %d (%v)", method, count, err)
			}
			if _, again, err := memberLoginMemberTx(ctx, tx, tenant, fx.member.Id); err != nil || again {
				return fmt.Errorf("%s: a live member must not be reported as restored again (%v)", method, err)
			}
		}
		return nil
	})
}

// 后台删除的会员只打删除标记、登录方式不动，回收站能恢复；本人登录不能撤销管理员的删除，密码对了也只提示联系商家。
func TestAdminDeletedMemberCannotRestoreItselfPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		fx, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		if err := NewMemberService().Delete(ctx, []int64{fx.member.Id}); err != nil {
			return err
		}
		var row entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).Scan(&row); err != nil {
			return err
		}
		if row.DeletedAt == nil || row.DeletedBy != f.Actor || row.Username != fx.member.Username {
			return fmt.Errorf("an admin deletion must only mark the member with the admin, got %+v", row)
		}
		if active, err := memberRowCount(ctx, dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: fx.member.Id, Status: "active"})); err != nil || active != 1 {
			return fmt.Errorf("an admin deletion must keep the sign-in phone, got %d (%v)", active, err)
		}
		if _, _, err := memberLoginMemberTx(ctx, tx, tenant, fx.member.Id); err == nil || !hasErrorKey(err, "member_auth.member_unavailable") {
			return fmt.Errorf("signing in must not undo an admin deletion, got %v", err)
		}
		if _, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: fx.member.Username, Password: memberAccountPassword}); err == nil || !strings.Contains(err.Error(), "联系商家") {
			return fmt.Errorf("the password sign-in must tell the member to contact the merchant, got %v", err)
		}
		if _, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: fx.member.Username, Password: "wrong-password"}); err == nil || strings.Contains(err.Error(), "联系商家") {
			return fmt.Errorf("a wrong password must not reveal the deletion, got %v", err)
		}
		if err := checkDeletedMemberRestorableTx(ctx, tx, gdb.Record{"id": gvar.New(fx.member.Id)}); err != nil {
			return fmt.Errorf("the recycle bin must be able to restore it: %w", err)
		}
		return nil
	})
}

// 删除满保留年数后清除个人数据，全程不物理删除记录：资料匿名化、积分清零留流水，登录记录和短信发送记录去掉个人数据，
// 收件记录软删除，登录手机号和第三方账号释放，头像进回收站。未满年数的不动；清除后回收站不能再恢复，本人也登录不回来。
func TestExpiredDeletedMemberPersonalDataIsClearedPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		purged := captureMemberAvatarPurges(t)
		tenant := consts.DefaultTenantId
		fx, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		recent, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		for _, item := range []struct {
			fx    memberDeletionFixture
			years int
		}{{fx, 11}, {recent, 9}} {
			if err := deleteOwnAccount(ctx, tx, item.fx); err != nil {
				return err
			}
			if err := backdateMemberDeletion(ctx, tx, item.fx.member.Id, item.years); err != nil {
				return err
			}
		}
		// 后来加的凭据和定位数据：历史密码、二次验证密钥和恢复码、登录归属地和设备指纹、短信正文快照和变量。
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			{`UPDATE shared.tenant_member SET password_history='["old-hash"]', mfa_secret='mfa-cipher', mfa_enabled_at=NOW(), mfa_recovery_codes='["code-hash"]', mfa_last_used_step=42
				WHERE tenant_id=$1 AND id=$2`, []any{tenant, fx.member.Id}},
			{`UPDATE shared.tenant_member_login_log SET location='杭州', device_hash='device-fingerprint' WHERE tenant_id=$1 AND member_id=$2`, []any{tenant, fx.member.Id}},
			{`UPDATE shared.sms_send_log SET template_snapshot='您好小明', variables='{"name":"小明"}' WHERE tenant_id=$1 AND id=ANY($2)`,
				[]any{tenant, fmt.Sprintf("{%d,%d,%d}", fx.toMemberPhone, fx.toOldPhone, fx.fromChallenge)}},
		} {
			if _, err := tx.Exec(statement.sql, statement.args...); err != nil {
				return err
			}
		}
		if err := NewMemberAuthService().cleanupExpiredDeletedMembers(ctx, tenant); err != nil {
			return err
		}
		credentials, err := tx.GetOne(`SELECT password_history::text AS history, mfa_secret IS NULL AS no_secret, mfa_enabled_at IS NULL AS no_mfa,
			mfa_recovery_codes::text AS codes, mfa_last_used_step AS step FROM shared.tenant_member WHERE tenant_id=$1 AND id=$2`, tenant, fx.member.Id)
		if err != nil || credentials["history"].String() != "[]" || !credentials["no_secret"].Bool() || !credentials["no_mfa"].Bool() ||
			credentials["codes"].String() != "[]" || credentials["step"].Int() != 0 {
			return fmt.Errorf("the member's credentials must be cleared, got %v (%v)", credentials, err)
		}
		if located, err := tx.GetValue(`SELECT COUNT(*) FROM shared.tenant_member_login_log WHERE tenant_id=$1 AND member_id=$2 AND (location<>'' OR device_hash<>'')`, tenant, fx.member.Id); err != nil || located.Int() != 0 {
			return fmt.Errorf("login locations and device fingerprints must be cleared, %d left (%v)", located.Int(), err)
		}
		if texts, err := tx.GetValue(`SELECT COUNT(*) FROM shared.sms_send_log WHERE tenant_id=$1 AND id=ANY($2) AND (template_snapshot<>'' OR variables<>'{}'::jsonb)`,
			tenant, fmt.Sprintf("{%d,%d,%d}", fx.toMemberPhone, fx.toOldPhone, fx.fromChallenge)); err != nil || texts.Int() != 0 {
			return fmt.Errorf("SMS texts and variables must be cleared, %d left (%v)", texts.Int(), err)
		}

		var row entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).Scan(&row); err != nil {
			return err
		}
		if row.AnonymizedAt == nil || row.DeletedAt == nil || row.Username != "deleted_"+fx.member.UserId || row.Phone != "" || row.Email != "" || row.EmailVerifiedAt != nil ||
			row.Nickname != "" || row.RealName != "" || row.Gender != 0 || row.Birthday != nil || row.AvatarAttachmentId != 0 || row.Password != "" || row.LocalLoginEnabled ||
			row.RegisterIp != "" || row.Remark != "" || row.Points != 0 {
			return fmt.Errorf("the expired member must be anonymized, got %+v", row)
		}
		clearing, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenant, MemberId: fx.member.Id, ChangeType: memberPointsChangeDataCleared}).Fields("points, balance, reason").One()
		if err != nil || clearing.IsEmpty() || clearing["points"].Int64() != -30 || clearing["balance"].Int64() != 0 || clearing["reason"].String() != memberPointsReasonDataCleared {
			return fmt.Errorf("clearing the points must be recorded once, got %v (%v)", clearing, err)
		}
		if count, err := memberRowCount(ctx, dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenant, MemberId: fx.member.Id})); err != nil || count != 2 {
			return fmt.Errorf("earlier points logs must be kept, got %d (%v)", count, err)
		}
		logins, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant, MemberId: fx.member.Id}).Fields("username, ip, user_agent").All()
		if err != nil || len(logins) != 1 || logins[0]["username"].String() != "" || logins[0]["ip"].String() != "" || logins[0]["user_agent"].String() != "" {
			return fmt.Errorf("login logs must be kept without personal data, got %v (%v)", logins, err)
		}
		if count, err := memberRowCount(ctx, dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Where(do.TenantMemberCheckin{TenantId: tenant, MemberId: fx.member.Id})); err != nil || count != 1 {
			return fmt.Errorf("check-ins must be kept, got %d (%v)", count, err)
		}
		recipients := func() *gdb.Model {
			return dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: tenant, MemberId: fx.member.Id})
		}
		if live, err := memberRowCount(ctx, recipients()); err != nil || live != 0 {
			return fmt.Errorf("notice recipients must be soft-deleted, %d still live (%v)", live, err)
		}
		if kept, err := memberRowCount(ctx, recipients().Unscoped()); err != nil || kept != 1 {
			return fmt.Errorf("soft-deleted notice recipients must be kept, got %d (%v)", kept, err)
		}
		for _, id := range []int64{fx.toMemberPhone, fx.toOldPhone, fx.fromChallenge} {
			sent, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: id}).Fields("phone_masked, phone_hash").One()
			if err != nil || sent.IsEmpty() || sent["phone_masked"].String() != "" || sent["phone_hash"].String() != "" {
				return fmt.Errorf("the member's SMS log %d must be kept without the number, got %v (%v)", id, sent, err)
			}
		}
		if other, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: fx.toOther}).Fields("phone_masked").One(); err != nil || other["phone_masked"].String() != "139****1111" {
			return fmt.Errorf("SMS logs of other people must stay unchanged, got %v (%v)", other, err)
		}
		phones, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: fx.member.Id}).Fields("status, phone_hash, phone_cipher, phone_masked").All()
		if err != nil || len(phones) != 2 {
			return fmt.Errorf("expected both phone identities, got %d (%v)", len(phones), err)
		}
		for _, p := range phones {
			if p["status"].String() != "unlinked" || p["phone_hash"].String() != "" || p["phone_cipher"].String() != "" || p["phone_masked"].String() != "" {
				return fmt.Errorf("phone identities must be released and cleared, got %v", p.Map())
			}
		}
		identities, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: fx.member.Id}).Fields("status, subject, union_subject, display_name, credential_cipher").All()
		if err != nil || len(identities) != 1 {
			return fmt.Errorf("expected the third-party identity, got %d (%v)", len(identities), err)
		}
		if i := identities[0]; i["status"].String() != "unlinked" || i["subject"].String() != "" || i["union_subject"].String() != "" || i["display_name"].String() != "" || i["credential_cipher"].String() != "" {
			return fmt.Errorf("the third-party identity must be released and cleared, got %v", i.Map())
		}
		if count, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, MemberId: fx.member.Id, Action: "data_cleared"}).Count(); err != nil || count != 1 {
			return fmt.Errorf("the clearing must be audited once, got %d (%v)", count, err)
		}
		if len(*purged) != 1 || (*purged)[0] != fx.avatarID {
			return fmt.Errorf("the avatar must be soft-deleted after the clearing, got %v", *purged)
		}
		// 未满保留年数的会员不动。
		var kept entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: recent.member.Id}).Scan(&kept); err != nil || kept.AnonymizedAt != nil || kept.Nickname != "小明" {
			return fmt.Errorf("a member deleted 9 years ago must be kept intact, got %+v (%v)", kept, err)
		}
		// 清除后不能恢复：回收站拒绝，本人用原登录方式也登录不回来；释放的号码、第三方账号和账号名可以给新会员用。
		if err := checkDeletedMemberRestorableTx(ctx, tx, gdb.Record{"id": gvar.New(fx.member.Id)}); err == nil || !strings.Contains(err.Error(), "不能恢复") {
			return fmt.Errorf("the recycle bin must refuse to restore a cleared member, got %v", err)
		}
		if _, _, err := memberLoginMemberTx(ctx, tx, tenant, fx.member.Id); err == nil {
			return fmt.Errorf("a cleared member must not sign back in")
		}
		if existing, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || existing.Id != 0 {
			return fmt.Errorf("the released third-party account must be able to register again, got %d (%v)", existing.Id, err)
		}
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fx.member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); err != nil {
			return fmt.Errorf("the cleared member's username must be reusable: %w", err)
		}
		return nil
	})
}

// 一批会员持续清除失败（这里是登录手机号密文解不开）时，后面到期的会员下一轮照样能清除：每轮接着上一轮的位置往后取，
// 不会每轮都被同一批失败的会员占满。
func TestExpiredMemberCleanupMovesPastMembersThatKeepFailingPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		for range memberDeletedCleanupBatch {
			member, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
			if err != nil {
				return err
			}
			if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: snowflake.GenID(), TenantId: tenant, MemberId: member.Id,
				PhoneCipher: "not-a-valid-cipher", PhoneHash: fmt.Sprintf("broken-%d", member.Id), HashKeyVersion: "test", PhoneMasked: "+86***0000", Status: "unlinked", VerifiedAt: gtime.Now()}).Insert(); err != nil {
				return err
			}
			if err := backdateMemberDeletion(ctx, tx, member.Id, 12); err != nil {
				return err
			}
		}
		later, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		if err := backdateMemberDeletion(ctx, tx, later.Id, 11); err != nil {
			return err
		}
		service := NewMemberAuthService()
		for range 2 {
			_ = service.cleanupExpiredDeletedMembers(ctx, tenant)
		}
		stuck, err := tx.GetValue(`SELECT COUNT(*) FROM shared.tenant_member m JOIN shared.tenant_member_phone_identity p ON p.tenant_id=m.tenant_id AND p.member_id=m.id
			WHERE m.tenant_id=$1 AND p.phone_cipher='not-a-valid-cipher' AND m.anonymized_at IS NULL`, tenant)
		if err != nil || stuck.Int() != memberDeletedCleanupBatch {
			return fmt.Errorf("the members with a broken cipher must keep failing, %d still pending (%v)", stuck.Int(), err)
		}
		cleared, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: later.Id}).WhereNotNull("anonymized_at").Count()
		if err != nil || cleared != 1 {
			return fmt.Errorf("a member behind a full batch of failing members must be cleared in the next round, cleared=%d (%v)", cleared, err)
		}
		return nil
	})
}
