package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/memberoauth"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// backdateMemberDeletionDays 把会员的删除时间改到 days 天前（按事务开始的时间算），模拟冷静期已满或未满。
func backdateMemberDeletionDays(ctx context.Context, tx gdb.TX, memberID int64, days int) error {
	_, err := tx.ExecContext(ctx, "UPDATE tenant_member SET deleted_at = now() - make_interval(days => $1) WHERE tenant_id = $2 AND id = $3", days, consts.DefaultTenantId, memberID)
	return err
}

// releasedAtOf 读会员行和他名下身份的释放时间是否已写上：会员、在用的登录手机号、换绑前已解绑的旧号、第三方账号。
type memberReleaseState struct {
	Member      bool `json:"member"`
	Phone       bool `json:"phone"`
	OldPhone    bool `json:"old_phone"`
	ThirdParty  bool `json:"third_party"`
	ActivePhone int  `json:"active_phone"`
}

func memberReleaseStateOf(ctx context.Context, tx gdb.TX, tenant string, memberID int64) (memberReleaseState, error) {
	var state memberReleaseState
	err := tx.GetScan(&state, `SELECT
		(SELECT released_at IS NOT NULL FROM shared.tenant_member WHERE tenant_id=$1 AND id=$2) AS member,
		COALESCE((SELECT bool_and(released_at IS NOT NULL) FROM shared.tenant_member_phone_identity WHERE tenant_id=$1 AND member_id=$2 AND status='active'), false) AS phone,
		COALESCE((SELECT bool_or(released_at IS NOT NULL) FROM shared.tenant_member_phone_identity WHERE tenant_id=$1 AND member_id=$2 AND status='unlinked'), false) AS old_phone,
		COALESCE((SELECT bool_and(released_at IS NOT NULL) FROM shared.tenant_member_identity WHERE tenant_id=$1 AND member_id=$2 AND status='active'), false) AS third_party,
		(SELECT COUNT(*) FROM shared.tenant_member_phone_identity WHERE tenant_id=$1 AND member_id=$2 AND status='active') AS active_phone`, tenant, memberID)
	return state, err
}

// 删除不满 30 天（第 29 天）账号名、联系电话、登录手机号和第三方账号仍被占用；满 30 天由每日任务释放：会员记录保留原账号名
// 和手机号，本人登录不能再恢复，同一个账号名、手机号可以注册新会员，第三方账号和登录手机号可以绑定给新会员。
func TestDeletedMemberIsReleasedAfterTheCoolingOffPeriodPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		fx, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		if err := deleteOwnAccount(ctx, tx, fx); err != nil {
			return err
		}
		if err := backdateMemberDeletionDays(ctx, tx, fx.member.Id, memberDeletedReleaseDays-1); err != nil {
			return err
		}
		if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
			return err
		}
		if state, err := memberReleaseStateOf(ctx, tx, tenant, fx.member.Id); err != nil || state.Member || state.Phone || state.ThirdParty {
			return fmt.Errorf("a member deleted 29 days ago must stay reserved, got %+v (%v)", state, err)
		}
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fx.member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); !hasErrorKey(err, "member.username_taken_admin") {
			return fmt.Errorf("the username must stay taken on day 29, got %v", err)
		}
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fmt.Sprintf("reuse_phone_%d", fx.member.Id), Password: "Member-Reuse-Pass-4471!",
			Phone: fx.member.Phone, Status: consts.StatusEnabled}); !hasErrorKey(err, "member.phone_taken_admin") {
			return fmt.Errorf("the contact phone must stay taken on day 29, got %v", err)
		}
		if identity, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || identity.MemberId != fx.member.Id {
			return fmt.Errorf("the third-party account must stay bound on day 29, got %d (%v)", identity.MemberId, err)
		}

		if err := backdateMemberDeletionDays(ctx, tx, fx.member.Id, memberDeletedReleaseDays); err != nil {
			return err
		}
		if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
			return err
		}
		state, err := memberReleaseStateOf(ctx, tx, tenant, fx.member.Id)
		if err != nil || !state.Member || !state.Phone || !state.ThirdParty || state.OldPhone {
			return fmt.Errorf("on day 30 the member and its active sign-in methods must be released (unlinked ones untouched), got %+v (%v)", state, err)
		}
		var row entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).Scan(&row); err != nil {
			return err
		}
		if row.DeletedAt == nil || row.AnonymizedAt != nil || row.Username != fx.member.Username || row.Phone != fx.member.Phone || row.Nickname != "小明" {
			return fmt.Errorf("the released member must keep its original username and phone, got %+v", row)
		}
		// 本人登录不能再恢复：账号名按不存在处理，经登录手机号、第三方账号进来的也不行。
		if _, err := NewMemberService().PortalLogin(ctx, &model.MemberPortalLoginInput{TenantId: tenant, Username: fx.member.Username, Password: memberAccountPassword}); !hasErrorKey(err, portalLoginFailureKey) {
			return fmt.Errorf("a released member must not sign back in with its password, got %v", err)
		}
		if _, _, err := memberLoginMemberTx(ctx, tx, tenant, fx.member.Id); !hasErrorKey(err, "member_auth.member_unavailable") {
			return fmt.Errorf("a released member must not be restored by a phone or third-party sign-in, got %v", err)
		}
		// 同一个账号名和联系电话可以注册新会员，第三方账号和登录手机号可以绑定给新会员。
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fx.member.Username, Password: "Member-Reuse-Pass-4471!",
			Phone: fx.member.Phone, Status: consts.StatusEnabled}); err != nil {
			return fmt.Errorf("the released username and phone must be reusable: %w", err)
		}
		var newcomer entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Username: fx.member.Username}).Scan(&newcomer); err != nil || newcomer.Id == 0 || newcomer.Id == fx.member.Id {
			return fmt.Errorf("the new member must own the released username, got %d (%v)", newcomer.Id, err)
		}
		if existing, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || existing.Id != 0 {
			return fmt.Errorf("the released third-party account must look free, got %d (%v)", existing.Id, err)
		}
		if _, err := memberAttachExternalTx(ctx, tx, tenant, newcomer, fx.provider, memberoauth.Identity{Subject: fx.subject, Nickname: "new-owner"}, gtime.Now()); err != nil {
			return fmt.Errorf("the released third-party account must be bindable to a new member: %w", err)
		}
		if identity, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || identity.MemberId != newcomer.Id {
			return fmt.Errorf("the third-party account must now sign in the new member, got %d (%v)", identity.MemberId, err)
		}
		if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: snowflake.GenID(), TenantId: tenant, MemberId: newcomer.Id, PhoneCipher: "",
			PhoneHash: fx.phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()}).Insert(); err != nil {
			return fmt.Errorf("the released sign-in phone must be bindable to a new member: %w", err)
		}
		// 已释放的会员不再被取到：再跑一次什么也不改。
		if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
			return err
		}
		return nil
	})
}

// occupyReleasedMemberValue 让另一个会员用上已释放会员原来的某一项：账号名、联系电话、登录手机号或第三方账号。
func occupyReleasedMemberValue(t *testing.T, ctx context.Context, tx gdb.TX, fx memberDeletionFixture, kind string) error {
	if kind == "username" || kind == "phone" {
		in := &model.MemberCreateInput{Username: fmt.Sprintf("occupier_%d", snowflake.GenID()), Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}
		if kind == "username" {
			in.Username = fx.member.Username
		} else {
			in.Phone = fx.member.Phone
		}
		return NewMemberService().Create(ctx, in)
	}
	other, _, err := createMemberAccountFixture(t, ctx, tx, memberAccountFixture{})
	if err != nil {
		return err
	}
	if kind == "identity" {
		_, err = memberAttachExternalTx(ctx, tx, consts.DefaultTenantId, other, fx.provider, memberoauth.Identity{Subject: fx.subject}, gtime.Now())
		return err
	}
	_, err = dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, MemberId: other.Id, PhoneCipher: "",
		PhoneHash: fx.phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()}).Insert()
	return err
}

// 回收站恢复已释放的会员：原账号名、联系电话、登录手机号和第三方账号都没被别人用上就恢复成功，重新占用这些值、
// 登录方式照常可用；任何一项被别人用上就拒绝恢复并说明是哪一项，会员仍在回收站、仍是已释放。
func TestReleasedMemberRestoreFromRecycleBinPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		for _, item := range []struct{ occupied, key string }{
			{"username", "member.restore_username_taken"},
			{"phone", "member.restore_phone_taken"},
			{"login_phone", "member.restore_login_phone_taken"},
			{"identity", "member.restore_identity_taken"},
			{"", ""},
		} {
			fx, err := seedMemberForDeletion(t, ctx, tx)
			if err != nil {
				return err
			}
			// 夹具的头像附件编号是假的，回收站恢复会因头像不存在拒绝；这里只看释放的几项。
			if _, err := tx.ExecContext(ctx, "UPDATE tenant_member SET avatar_attachment_id = NULL WHERE tenant_id = $1 AND id = $2", tenant, fx.member.Id); err != nil {
				return err
			}
			if err := NewMemberService().Delete(ctx, []int64{fx.member.Id}); err != nil {
				return err
			}
			if err := backdateMemberDeletionDays(ctx, tx, fx.member.Id, memberDeletedReleaseDays+1); err != nil {
				return err
			}
			if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
				return err
			}
			if item.occupied != "" {
				if err := occupyReleasedMemberValue(t, ctx, tx, fx, item.occupied); err != nil {
					return fmt.Errorf("occupy %s: %w", item.occupied, err)
				}
			}
			err = recycleservice.New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{fx.member.Id}})
			state, stateErr := memberReleaseStateOf(ctx, tx, tenant, fx.member.Id)
			if stateErr != nil {
				return stateErr
			}
			if item.occupied != "" {
				if !hasErrorKey(err, item.key) {
					return fmt.Errorf("restoring with the %s taken must be refused with %s, got %v", item.occupied, item.key, err)
				}
				deleted, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).WhereNotNull("deleted_at").Count()
				if err != nil || deleted != 1 || !state.Member || !state.Phone || !state.ThirdParty {
					return fmt.Errorf("a refused restore must leave the member deleted and released, got deleted=%d %+v (%v)", deleted, state, err)
				}
				continue
			}
			if err != nil {
				return fmt.Errorf("a released member whose values are free must be restorable: %w", err)
			}
			if live, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id, Username: fx.member.Username, Phone: fx.member.Phone}).Count(); err != nil || live != 1 {
				return fmt.Errorf("the restored member must be live with its original username and phone, got %d (%v)", live, err)
			}
			if state.Member || state.Phone || state.ThirdParty || state.ActivePhone != 1 {
				return fmt.Errorf("the restore must reclaim the username and sign-in methods, got %+v", state)
			}
			if identity, err := memberExternalIdentityTx(ctx, tx, tenant, fx.provider, fx.subject); err != nil || identity.MemberId != fx.member.Id {
				return fmt.Errorf("the restored member must sign in with its third-party account again, got %d (%v)", identity.MemberId, err)
			}
			if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fx.member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); !hasErrorKey(err, "member.username_taken_admin") {
				return fmt.Errorf("the restored member's username must be taken again, got %v", err)
			}
		}
		return nil
	})
}

// 删除满保留年数时已释放的会员照常清除个人数据；释放之后号码给了新会员，发给新会员的短信记录和新会员的登录手机号、账号名都不动。
func TestReleasedMemberIsAnonymizedWithoutTouchingTheNewOwnerPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		captureMemberAvatarPurges(t)
		tenant := consts.DefaultTenantId
		fx, err := seedMemberForDeletion(t, ctx, tx)
		if err != nil {
			return err
		}
		if err := deleteOwnAccount(ctx, tx, fx); err != nil {
			return err
		}
		if err := backdateMemberDeletion(ctx, tx, fx.member.Id, 11); err != nil {
			return err
		}
		if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
			return err
		}
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: fx.member.Username, Password: "Member-Reuse-Pass-4471!", Status: consts.StatusEnabled}); err != nil {
			return err
		}
		var newcomer entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Username: fx.member.Username}).Scan(&newcomer); err != nil {
			return err
		}
		newPhoneID := snowflake.GenID()
		if _, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: newPhoneID, TenantId: tenant, MemberId: newcomer.Id, PhoneCipher: "",
			PhoneHash: fx.phoneHash, HashKeyVersion: "test", PhoneMasked: "+86***1111", Status: "active", VerifiedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		// 释放之后发给新会员的短信：发送时间晚于释放时间。
		afterRelease := snowflake.GenID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_code, phone_masked, phone_hash, status, created_at)
			SELECT $1, $2::text, $3, 'notice', '139****1111', phone_hash, 'sent', (SELECT released_at FROM shared.tenant_member WHERE tenant_id=$2::text AND id=$4) + interval '1 hour'
			FROM shared.sms_send_log WHERE tenant_id=$2::text AND id=$5`, afterRelease, tenant, fmt.Sprintf("after-release-%d", afterRelease), fx.member.Id, fx.toMemberPhone); err != nil {
			return err
		}
		if err := NewMemberAuthService().cleanupExpiredDeletedMembers(ctx, tenant); err != nil {
			return err
		}
		var row entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: fx.member.Id}).Scan(&row); err != nil {
			return err
		}
		if row.AnonymizedAt == nil || row.ReleasedAt == nil || row.Username != "deleted_"+fx.member.UserId || row.Phone != "" || row.Nickname != "" {
			return fmt.Errorf("the released member must still be anonymized, got %+v", row)
		}
		if active, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: fx.member.Id, Status: "active"}).Count(); err != nil || active != 0 {
			return fmt.Errorf("the released member's sign-in phones must be unlinked, %d left (%v)", active, err)
		}
		if mine, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: fx.toMemberPhone}).Fields("phone_hash").Value(); err != nil || mine.String() != "" {
			return fmt.Errorf("SMS sent to the member before the release must be cleared, got %q (%v)", mine.String(), err)
		}
		if theirs, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenant, Id: afterRelease}).Fields("phone_masked").Value(); err != nil || theirs.String() != "139****1111" {
			return fmt.Errorf("SMS sent to the new owner after the release must be kept, got %q (%v)", theirs.String(), err)
		}
		if kept, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, Id: newPhoneID, Status: "active", PhoneHash: fx.phoneHash}).Count(); err != nil || kept != 1 {
			return fmt.Errorf("the new owner's sign-in phone must stay, got %d (%v)", kept, err)
		}
		if kept, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: newcomer.Id, Username: fx.member.Username}).Count(); err != nil || kept != 1 {
			return fmt.Errorf("the new owner's username must stay, got %d (%v)", kept, err)
		}
		return nil
	})
}

// deletedMemberBatch 是直接写进租户的一批 days 天前删除的会员：编号从 base+1 起，账号名 prefix_序号，会员号以 prefix 的
// 首字母开头，联系电话 phonePrefix 加序号，每个带一个在用的登录手机号（编号接在会员后面）。
type deletedMemberBatch struct {
	tenant, prefix, phonePrefix string
	base                        int64
	count, days                 int
}

func insertDeletedMembersTx(ctx context.Context, tx gdb.TX, b deletedMemberBatch) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO shared.tenant_member (id, tenant_id, user_id, username, phone, status, local_login_enabled, deleted_at)
		SELECT $1::bigint + i, $2, left($3, 1) || lpad(i::text, 9, '0'), $3 || '_' || i, $4 || lpad(i::text, 8, '0'), 1, false, now() - make_interval(days => $5::int)
		FROM generate_series(1, $6::int) AS i`, b.base, b.tenant, b.prefix, b.phonePrefix, b.days, b.count); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO shared.tenant_member_phone_identity (id, tenant_id, member_id, phone_cipher, phone_hash, hash_key_version, phone_masked, status, verified_at)
		SELECT $1::bigint + $4::int + i, $2, $1::bigint + i, '', $3 || '-phone-' || i, 'test', '+86***0000', 'active', now() FROM generate_series(1, $4::int) AS i`,
		b.base, b.tenant, b.prefix, b.count)
	return err
}

// 每日任务逐个租户分批释放：一个租户里超过一批（500 个）的到期会员一次跑完，未满 30 天的不动；维护中的租户跳过，
// 维护结束后下一次照常释放；不同租户里同名、同号的会员互不影响。
func TestReleaseDeletedMembersCronBatchesAndSkipsTenantsInMaintenancePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		suffix := snowflake.GenID() % 1_000_000_000
		writable, maintained := fmt.Sprintf("release_a_%d", suffix), fmt.Sprintf("release_b_%d", suffix)
		for _, tenant := range []string{writable, maintained} {
			if err := pgtest.CreateTenantTx(ctx, tx, tenant); err != nil {
				return err
			}
		}
		// 维护中的租户里是同名、同号、同编号的到期会员。
		base := snowflake.GenID()
		for _, batch := range []deletedMemberBatch{
			{tenant: writable, prefix: "due", phonePrefix: "+86138", base: base, count: memberDeletedReleaseBatch + 1, days: memberDeletedReleaseDays + 1},
			{tenant: writable, prefix: "recent", phonePrefix: "+86139", base: base + 10_000, count: 1, days: memberDeletedReleaseDays - 10},
			{tenant: maintained, prefix: "due", phonePrefix: "+86138", base: base, count: 2, days: memberDeletedReleaseDays + 1},
		} {
			if err := insertDeletedMembersTx(ctx, tx, batch); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, maintained); err != nil {
			return err
		}
		released := func(tenant, prefix string) (int, int, error) {
			counts, err := tx.GetOne(`SELECT COUNT(*) FILTER (WHERE m.released_at IS NOT NULL) AS members,
				(SELECT COUNT(*) FROM shared.tenant_member_phone_identity p WHERE p.tenant_id=$1 AND p.released_at IS NOT NULL AND p.phone_hash LIKE $2 || '-phone-%') AS phones
				FROM shared.tenant_member m WHERE m.tenant_id=$1 AND m.username LIKE $2 || '\_%'`, tenant, prefix)
			return counts["members"].Int(), counts["phones"].Int(), err
		}
		if err := ReleaseDeletedMembersCron(ctx); err != nil {
			return err
		}
		if members, phones, err := released(writable, "due"); err != nil || members != memberDeletedReleaseBatch+1 || phones != memberDeletedReleaseBatch+1 {
			return fmt.Errorf("every due member across batches must be released with its phone, got %d members %d phones (%v)", members, phones, err)
		}
		if members, _, err := released(writable, "recent"); err != nil || members != 0 {
			return fmt.Errorf("a member deleted 20 days ago must not be released, got %d (%v)", members, err)
		}
		if members, phones, err := released(maintained, "due"); err != nil || members != 0 || phones != 0 {
			return fmt.Errorf("a tenant in maintenance must be skipped and untouched by other tenants, got %d members %d phones (%v)", members, phones, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM public.tenant_maintenance WHERE tenant_id=$1`, maintained); err != nil {
			return err
		}
		if err := ReleaseDeletedMembersCron(ctx); err != nil {
			return err
		}
		if members, phones, err := released(maintained, "due"); err != nil || members != 2 || phones != 2 {
			return fmt.Errorf("after the maintenance the tenant must be released, got %d members %d phones (%v)", members, phones, err)
		}
		return nil
	})
}

// 已释放会员的 Apple 账号被新会员重新绑定后，满保留年数清除旧会员只给共享授权减一个引用：新会员还在用，不向 Apple 撤销，
// 也不排撤销任务，新会员的身份照常可用。
func TestClearingAReleasedMemberKeepsTheNewOwnersAppleAuthorizationPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		p, err := appleTestProviderTx(ctx, tx, fmt.Sprintf("TEAM%d", snowflake.GenID()%100000), "com.example.member.primary")
		if err != nil {
			return err
		}
		subject := fmt.Sprintf("apple-subject-%d", snowflake.GenID())
		old, err := appleTestIdentityTx(ctx, tx, p, subject)
		if err != nil {
			return err
		}
		if err := NewMemberService().Delete(ctx, []int64{old.MemberId}); err != nil {
			return err
		}
		if err := backdateMemberDeletion(ctx, tx, old.MemberId, 11); err != nil {
			return err
		}
		if err := releaseDeletedMembers(ctx, tenant, memberDeletedReleaseCutoff()); err != nil {
			return err
		}
		newcomer, err := appleTestIdentityTx(ctx, tx, p, subject)
		if err != nil {
			return fmt.Errorf("the released Apple account must be bindable to a new member: %w", err)
		}
		if newcomer.UpstreamGrantId != old.UpstreamGrantId {
			return fmt.Errorf("both identities must share the Apple authorization, got %d and %d", old.UpstreamGrantId, newcomer.UpstreamGrantId)
		}
		if err := NewMemberAuthService().cleanupExpiredDeletedMembers(ctx, tenant); err != nil {
			return err
		}
		if cleared, err := memberIdentityRowTx(ctx, tx, old.Id); err != nil || cleared.Status != "unlinked" || cleared.Subject != "" {
			return fmt.Errorf("the old member's Apple identity must be unlinked and cleared, got %+v (%v)", cleared, err)
		}
		grant, err := appleGrantTx(ctx, tx, old.UpstreamGrantId)
		if err != nil || grant.Status != "active" || grant.ActiveReferenceCount != 1 {
			return fmt.Errorf("the shared authorization must stay active for the new member, got %+v (%v)", grant, err)
		}
		if tasks, err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, GrantId: old.UpstreamGrantId}).Count(); err != nil || tasks != 0 {
			return fmt.Errorf("clearing the old member must not queue an Apple revocation, got %d (%v)", tasks, err)
		}
		if identity, err := memberExternalIdentityTx(ctx, tx, tenant, p, subject); err != nil || identity.Id != newcomer.Id || identity.Status != "active" {
			return fmt.Errorf("the new member must keep signing in with Apple, got %+v (%v)", identity, err)
		}
		return nil
	})
}
