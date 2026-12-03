package member

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/memberoauth"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// captureMemberAvatarPurges 把注销后的头像清理换成同步记录。
func captureMemberAvatarPurges(t *testing.T) *[]int64 {
	t.Helper()
	purged := &[]int64{}
	previous := memberPurgeAvatar
	memberPurgeAvatar = func(_ context.Context, _ string, attachmentID int64) error {
		*purged = append(*purged, attachmentID)
		return nil
	}
	t.Cleanup(func() { memberPurgeAvatar = previous })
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
		err = MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: grant, Username: member.Username})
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

// 注销：许可只能用于注销且要输入本人账号；成功后资料匿名化并软删除，积分清零留流水，登录记录、签到、收件记录删除，
// 流水保留，会话失效，登录手机号和第三方账号释放后可以注册新会员，账号名可以重新使用。
func TestMemberSelfDeleteAnonymizesAndReleasesPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		purged := captureMemberAvatarPurges(t)
		member, auth, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{email: "gone@example.com", verified: true, points: 30})
		if err != nil {
			return err
		}
		tenant := consts.DefaultTenantId
		where := do.TenantMember{TenantId: tenant, Id: member.Id}
		const avatarID int64 = 987654321
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(where).Data(do.TenantMember{Phone: "+8613900001111", Nickname: "小明", RealName: "王小明",
			Gender: 1, Birthday: gtime.New("1990-01-02"), RegisterIp: "203.0.113.9", Remark: "VIP 客户，电话 13900001111", AvatarAttachmentId: avatarID}).Update(); err != nil {
			return err
		}
		// 登录手机号：一个当前使用，一个早先已解绑（仍留着号码密文）。
		lookupKey, err := memberIdentityHashKey()
		if err != nil {
			return err
		}
		phone := memberResetPhone()
		phoneHash := memberPhoneHash(lookupKey, tenant, phone)
		for _, row := range []do.TenantMemberPhoneIdentity{
			{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, PhoneCipher: "cipher-active", PhoneHash: phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()},
			{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, PhoneCipher: "cipher-old", PhoneHash: memberPhoneHash(lookupKey, tenant, memberResetPhone()), HashKeyVersion: "test", PhoneMasked: "+86***2222", Status: "unlinked", VerifiedAt: gtime.Now()},
		} {
			if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		provider, err := memberAuthTestProvider(ctx, tx, "github")
		if err != nil {
			return err
		}
		subject := fmt.Sprintf("github-subject-%d", member.Id)
		if _, err := memberAttachExternalTx(ctx, tx, tenant, member, provider, memberoauth.Identity{Subject: subject, Nickname: "github-nick", UnionID: "union-1"}); err != nil {
			return err
		}
		// 登录记录、签到、收件记录、流水。
		if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, Username: member.Username, Ip: "203.0.113.9", UserAgent: "test", Success: true}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, CheckinDate: gtime.Now(), RewardPoints: 1}).Insert(); err != nil {
			return err
		}
		noticeID := utility.GenID()
		if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(do.TenantMemberNotice{Id: noticeID, TenantId: tenant, Title: "注销测试通知", TargetType: "all", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Data(do.TenantMemberNoticeRecipient{Id: utility.GenID(), TenantId: tenant, NoticeId: noticeID, MemberId: member.Id}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, ChangeType: "checkin", Points: 30, Balance: 30, Reason: "每日签到奖励"}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).Data(do.TenantMemberBalanceLog{Id: utility.GenID(), TenantId: tenant, MemberId: member.Id, ChangeType: "adjust", Amount: 0, BeforeBalance: 0, AfterBalance: 0, BizNo: fmt.Sprintf("biz-%d", member.Id)}).Insert(); err != nil {
			return err
		}
		// 进行中的短信验证、第三方授权和其他未用许可。
		challengeID := utility.GenID()
		if _, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsChallenge{Id: challengeID, TenantId: tenant, PhoneHash: phoneHash, KeyVersion: "test", PhoneCipher: "pending-cipher",
			Purpose: "change_phone", Generation: 1, CodeMac: "mac", BrowserChallenge: "challenge", MemberId: member.Id, ConfigVersion: 1, RequestId: fmt.Sprintf("req-%d", challengeID),
			Status: "active", ExpiresAt: gtime.New(time.Now().Add(5 * time.Minute))}).Insert(); err != nil {
			return err
		}
		flowID := utility.GenID()
		if _, err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: flowID, TenantId: tenant, ProviderId: provider.Row.Id, ConfigVersion: 1, StateHash: fmt.Sprintf("state-%d", flowID),
			CompletionChallenge: "challenge", EntryHash: fmt.Sprintf("entry-%d", flowID), Purpose: "bind", Scene: "web", MemberId: member.Id, Origin: "https://member.example.invalid",
			Status: "started", PrivateCipher: "private", ExpiresAt: gtime.New(time.Now().Add(5 * time.Minute))}).Insert(); err != nil {
			return err
		}
		otherGrant, err := memberIssueOperationTx(ctx, tx, auth, "change_email", "password", 0, "")
		if err != nil {
			return err
		}
		// 许可只能用于注销；账号确认必须与本人账号一致。
		if err := MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: otherGrant, Username: member.Username}); err == nil || !strings.Contains(err.Error(), "reauthentication_required") {
			return fmt.Errorf("a grant for another action must not delete the account, got %v", err)
		}
		grant, err := memberIssueOperationTx(ctx, tx, auth, "delete_account", "password", 0, "")
		if err != nil {
			return err
		}
		if err := MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: grant, Username: "someone_else"}); err == nil || !strings.Contains(err.Error(), "账号") {
			return fmt.Errorf("a wrong username confirmation must be refused, got %v", err)
		}
		before, err := systemservice.CurrentSessionVersionTx(ctx, tx, tenant, systemservice.SessionPrincipalMember, member.Id)
		if err != nil {
			return err
		}
		if err := MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: grant, Username: " " + strings.ToUpper(member.Username) + " "}); err != nil {
			return fmt.Errorf("deleting with points and no balance must succeed: %w", err)
		}

		// 会员行：匿名化并软删除。
		row, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(where).Fields(`username, phone, email, email_verified_at IS NULL AS email_cleared, nickname, real_name, gender,
			birthday IS NULL AS birthday_cleared, avatar_attachment_id IS NULL AS avatar_cleared, password IS NULL AS password_cleared, local_login_enabled, register_ip, remark,
			points, balance, deleted_at IS NOT NULL AS deleted, deleted_by IS NULL AS no_deleter`).One()
		if err != nil {
			return err
		}
		if row["username"].String() != "deleted_"+member.UserId || row["phone"].String() != "" || row["email"].String() != "" || !row["email_cleared"].Bool() ||
			row["nickname"].String() != "" || row["real_name"].String() != "" || row["gender"].Int() != 0 || !row["birthday_cleared"].Bool() || !row["avatar_cleared"].Bool() ||
			!row["password_cleared"].Bool() || row["local_login_enabled"].Bool() || row["register_ip"].String() != "" || row["remark"].String() != "" ||
			row["points"].Int64() != 0 || row["balance"].Int64() != 0 || !row["deleted"].Bool() || !row["no_deleter"].Bool() {
			return fmt.Errorf("the member row must be anonymized and soft-deleted, got %v", row.Map())
		}
		// 积分清零写一条流水；原有积分、资金流水保留。
		clearing, err := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenant, MemberId: member.Id, ChangeType: "account_deleted"}).Fields("points, balance").One()
		if err != nil || clearing.IsEmpty() || clearing["points"].Int64() != -30 || clearing["balance"].Int64() != 0 {
			return fmt.Errorf("clearing the points must be recorded once, got %v (%v)", clearing, err)
		}
		for name, query := range map[string]*gdb.Model{
			"points logs":  dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: tenant, MemberId: member.Id}),
			"balance logs": dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).Where(do.TenantMemberBalanceLog{TenantId: tenant, MemberId: member.Id}),
		} {
			want := 1
			if name == "points logs" {
				want = 2
			}
			if count, err := memberRowCount(ctx, query); err != nil || count != want {
				return fmt.Errorf("%s must be kept, got %d (%v)", name, count, err)
			}
		}
		for name, query := range map[string]*gdb.Model{
			"login logs": dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant, MemberId: member.Id}),
			"check-ins":  dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Where(do.TenantMemberCheckin{TenantId: tenant, MemberId: member.Id}),
			"recipients": dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMemberNoticeRecipient{TenantId: tenant, MemberId: member.Id}),
		} {
			if count, err := memberRowCount(ctx, query); err != nil || count != 0 {
				return fmt.Errorf("%s must be deleted, got %d (%v)", name, count, err)
			}
		}
		events, err := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant, MemberId: member.Id}).Fields("action, provider, result_code, identity_id").All()
		if err != nil || len(events) != 1 || events[0]["action"].String() != "account_deleted" || events[0]["identity_id"].Int64() != 0 {
			return fmt.Errorf("only one self-deletion event may remain, got %v (%v)", events, err)
		}
		// 登录手机号和第三方账号：全部解绑并清除个人数据。
		phones, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: member.Id}).Fields("status, phone_hash, phone_cipher, phone_masked").All()
		if err != nil || len(phones) != 2 {
			return fmt.Errorf("expected both phone identities, got %d (%v)", len(phones), err)
		}
		for _, p := range phones {
			if p["status"].String() != "unlinked" || p["phone_hash"].String() != "" || p["phone_cipher"].String() != "" || p["phone_masked"].String() != "" {
				return fmt.Errorf("phone identities must be released and cleared, got %v", p.Map())
			}
		}
		identities, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: member.Id}).Fields("status, subject, union_subject, display_name, credential_cipher").All()
		if err != nil || len(identities) != 1 {
			return fmt.Errorf("expected the third-party identity, got %d (%v)", len(identities), err)
		}
		if i := identities[0]; i["status"].String() != "unlinked" || i["subject"].String() != "" || i["union_subject"].String() != "" || i["display_name"].String() != "" || i["credential_cipher"].String() != "" {
			return fmt.Errorf("the third-party identity must be released and cleared, got %v", i.Map())
		}
		// 进行中的验证作废，许可全部用掉，会话失效。
		challenge, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant, Id: challengeID}).Fields("status, phone_cipher, code_mac").One()
		if err != nil || challenge["status"].String() != "expired" || challenge["phone_cipher"].String() != "" || challenge["code_mac"].String() != "" {
			return fmt.Errorf("pending SMS challenges must be voided, got %v (%v)", challenge, err)
		}
		flow, err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant, Id: flowID}).Fields("status, private_cipher").One()
		if err != nil || flow["status"].String() != "expired" || flow["private_cipher"].String() != "" {
			return fmt.Errorf("pending OAuth flows must be voided, got %v (%v)", flow, err)
		}
		unused, err := dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: tenant, MemberId: member.Id}).WhereNull("consumed_at").Count()
		if err != nil || unused != 0 {
			return fmt.Errorf("every grant must be used up, %d left (%v)", unused, err)
		}
		after, err := systemservice.CurrentSessionVersionTx(ctx, tx, tenant, systemservice.SessionPrincipalMember, member.Id)
		if err != nil || after <= before {
			return fmt.Errorf("deletion must revoke every session, version %d -> %d (%v)", before, after, err)
		}
		if Member().matchPortalMemberSession(ctx, tenant, member.Id, auth.SessionId) {
			return fmt.Errorf("the server-side session must be removed")
		}
		if err := MemberAuth().DeleteAccount(ctx, model.MemberAccountDeleteInput{Auth: auth, Grant: grant, Username: member.Username}); err == nil {
			return fmt.Errorf("the deletion must not be replayed")
		}
		if len(*purged) != 1 || (*purged)[0] != avatarID {
			return fmt.Errorf("the avatar must be purged after commit, got %v", *purged)
		}
		// 同一手机号、同一第三方账号可以注册新会员；原账号名可以重新使用。
		fresh, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
		if err != nil {
			return err
		}
		if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: utility.GenID(), TenantId: tenant, MemberId: fresh.Id, PhoneCipher: "cipher-new", PhoneHash: phoneHash,
			HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()}).Insert(); err != nil {
			return fmt.Errorf("the released phone must be usable by a new member: %w", err)
		}
		if existing, err := memberExternalIdentityTx(ctx, tx, tenant, provider, subject); err != nil || existing.Id != 0 {
			return fmt.Errorf("the released third-party account must be able to register again, got %d (%v)", existing.Id, err)
		}
		if _, err := memberAttachExternalTx(ctx, tx, tenant, fresh, provider, memberoauth.Identity{Subject: subject}); err != nil {
			return fmt.Errorf("the released third-party account must attach to a new member: %w", err)
		}
		if err := Member().Edit(ctx, &model.MemberEditInput{Username: member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); err != nil {
			return fmt.Errorf("the deleted member's username must be reusable: %w", err)
		}
		_ = f
		return nil
	})
}
