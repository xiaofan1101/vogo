package member

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	smsservice "vogo/internal/service/sms"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

// memberDeletedUsernamePrefix 清除个人数据后的账号名前缀：账号名改为 deleted_<用户ID>，原账号名可以重新注册。
const memberDeletedUsernamePrefix = "deleted_"

// memberDeletedCleanupBatch 每个租户每轮最多清除的会员数；后台任务每 10 秒处理一批租户，积压的下一轮继续。
const memberDeletedCleanupBatch = 20

// memberSoftDeleteAvatar 清除个人数据提交后把没有其他引用的头像附件软删除进回收站；测试替换。
var memberSoftDeleteAvatar = func(ctx context.Context, tenantId string, attachmentID int64) error {
	return systemattachment.Default().SoftDeleteUnreferencedForTenant(ctx, tenantId, attachmentID)
}

// memberDeletedRetentionYears 读平台配置的删除会员保留年数。读不到或不在取值范围内时返回错误、本轮不清理：
// 宁可晚清，也不能因为读错配置提前清掉还能恢复的会员。
func memberDeletedRetentionYears(ctx context.Context) (int, error) {
	def, _ := systemconfig.DefinitionFor(systemconfig.MemberDeletedRetentionYearsKey)
	value, err := configSvc.RuntimeStringForTenantStrict(ctx, consts.DefaultTenantId, def.Key, def.Default)
	if err != nil {
		return 0, err
	}
	years, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || int64(years) < def.Min || int64(years) > def.Max {
		return 0, gerror.Newf("删除会员保留年数配置无效: %q", value)
	}
	return years, nil
}

// memberCleanupCursor 是清除过期删除会员已经取到的位置（按删除时间、编号排序）。
type memberCleanupCursor struct {
	DeletedAt *gtime.Time
	Id        int64
}

type memberCleanupCandidate struct {
	Id        int64       `json:"id"`
	DeletedAt *gtime.Time `json:"deleted_at"`
}

// cleanupExpiredDeletedMembers 清除删除满保留年数的会员的个人数据。每个会员单独一个事务，一个失败不影响其他会员；
// 返回第一个错误由后台任务记日志。每轮接着上一轮的位置往后取一批，取到末尾再从头开始：一直清除失败的会员只在
// 从头开始时重试，不会每轮都占满一批，让后面到期的会员一直轮不到。
func (s *MemberAuthService) cleanupExpiredDeletedMembers(ctx context.Context, tenant string) error {
	years, err := memberDeletedRetentionYears(ctx)
	if err != nil {
		return err
	}
	cutoff := gtime.New(time.Now().AddDate(-years, 0, 0))
	var candidates []memberCleanupCandidate
	stored, _ := s.cleanupCursors.Load(tenant)
	cursor, _ := stored.(memberCleanupCursor)
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant}).
			WhereLT("deleted_at", cutoff).WhereNull("anonymized_at")
		if cursor.DeletedAt != nil {
			query = query.Where("(deleted_at, id) > (?, ?)", cursor.DeletedAt, cursor.Id)
		}
		err := query.Fields("id, deleted_at").OrderAsc("deleted_at").OrderAsc("id").Limit(memberDeletedCleanupBatch).Scan(&candidates)
		if pgmodel.IsNoRows(err) {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	if len(candidates) < memberDeletedCleanupBatch {
		s.cleanupCursors.Delete(tenant)
	} else {
		last := candidates[len(candidates)-1]
		s.cleanupCursors.Store(tenant, memberCleanupCursor{DeletedAt: last.DeletedAt, Id: last.Id})
	}
	ids := make([]int64, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.Id)
	}
	var firstErr error
	for _, id := range ids {
		if err := s.anonymizeExpiredMember(ctx, tenant, id, cutoff); err != nil {
			g.Log().Warningf(ctx, "清除过期删除会员的个人数据失败 tenant=%s member_id=%d: %s", tenant, id, safelog.DiagnosticError(err))
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// anonymizeExpiredMember 在一个事务里清除一个过期删除会员的个人数据，提交后把头像附件软删除进回收站。
// 事务里锁住会员行再复核：期间被恢复或已经清除过的会员跳过。
func (s *MemberAuthService) anonymizeExpiredMember(ctx context.Context, tenant string, memberID int64, cutoff *gtime.Time) error {
	var avatarID int64
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var member entity.TenantMember
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: tenant, Id: memberID}).
			WhereLT("deleted_at", cutoff).WhereNull("anonymized_at").LockUpdate().Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if member.Id == 0 {
			return nil
		}
		avatarID = member.AvatarAttachmentId
		return anonymizeExpiredMemberTx(ctx, tx, member)
	})
	if err != nil || avatarID <= 0 {
		return err
	}
	// 头像删除失败不影响清除结果，只记录日志，由管理员在文件管理中处理。
	if err := memberSoftDeleteAvatar(ctx, tenant, avatarID); err != nil {
		g.Log().Warningf(ctx, "清除删除会员的个人数据后删除头像失败 tenant=%s attachment_id=%d: %s", tenant, avatarID, safelog.DiagnosticError(err))
	}
	return nil
}

// anonymizeExpiredMemberTx 清除一个删除满保留年数的会员的个人数据，全程不物理删除记录：积分清零留流水，
// 清除短信发送记录里的号码，释放登录手机号和第三方账号（Apple 撤销授权，撤销完成后授权记录不再保留账号摘要），
// 登录记录和收件记录去掉个人数据，会员行匿名化。调用方已锁住会员行并在会员认证锁内。
func anonymizeExpiredMemberTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	tenant, memberID := member.TenantId, member.Id
	if err := clearMemberPointsForCleanupTx(ctx, tx, member); err != nil {
		return err
	}
	// 先按号码清短信发送记录：释放登录方式会清掉号码密文，之后就查不到会员用过哪些号码。
	if err := clearMemberSmsLogPhonesTx(ctx, tx, member); err != nil {
		return err
	}
	if err := releaseMemberLoginMethodsTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := voidMemberPendingAuthTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := anonymizeMemberActivityTx(ctx, tx, tenant, memberID); err != nil {
		return err
	}
	if err := anonymizeMemberRowTx(ctx, tx, member); err != nil {
		return err
	}
	return memberAuthAuditTx(ctx, tx, tenant, memberID, 0, "", "data_cleared", "retention_expired")
}

// clearMemberPointsForCleanupTx 积分不为零时写一条清零流水；会员行的积分在匿名化时清零。
func clearMemberPointsForCleanupTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	if member.Points <= 0 {
		return nil
	}
	return pgmodel.RequireOne(dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: snowflake.GenID(), TenantId: member.TenantId, MemberId: member.Id,
		ChangeType: memberPointsChangeDataCleared, Points: -member.Points, Balance: 0, Reason: memberPointsReasonDataCleared}).Insert())
}

// clearMemberSmsLogPhonesTx 清除短信发送记录里这个会员的号码掩码和号码摘要，记录本身保留。发到会员联系电话、
// 登录手机号（含换绑前的旧号）的记录按号码摘要匹配，已释放的会员只匹配释放之前发出的；会员短信验证发出的记录按验证记录里的
// 发送记录编号匹配。
func clearMemberSmsLogPhonesTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	hashes, err := memberSmsPhoneHashesTx(ctx, tx, member)
	if err != nil {
		return err
	}
	sendLogIDs, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: member.TenantId, MemberId: member.Id}).
		WhereGT("send_log_id", 0).Fields("send_log_id").Array()
	if err != nil {
		return err
	}
	// 号码之外，正文快照和变量里也可能有会员的个人数据（姓名、验证码、地址等），一起清空。
	cleared := do.SmsSendLog{PhoneMasked: "", PhoneHash: "", TemplateSnapshot: "", Variables: gjson.New(map[string]string{})}
	if len(hashes) > 0 {
		byPhone := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: member.TenantId}).WhereIn("phone_hash", hashes)
		// 删除满 30 天释放后，这些号码可能已经给了新会员：释放之后发到这些号码的短信不是发给这个会员的，不清。
		if member.ReleasedAt != nil {
			byPhone = byPhone.WhereLTE("created_at", member.ReleasedAt)
		}
		if _, err := byPhone.Data(cleared).Update(); err != nil {
			return err
		}
	}
	if len(sendLogIDs) > 0 {
		if _, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: member.TenantId}).WhereIn("id", sendLogIDs).Data(cleared).Update(); err != nil {
			return err
		}
	}
	return nil
}

// memberSmsPhoneHashesTx 算出会员用过的号码在短信发送记录里的摘要：联系电话和解密后的登录手机号。
// 解密失败时整个注销失败，不留下没清干净的号码。
func memberSmsPhoneHashesTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) ([]string, error) {
	phones := []string{member.Phone}
	var identities []entity.TenantMemberPhoneIdentity
	if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: member.TenantId, MemberId: member.Id}).
		WhereNot("phone_cipher", "").Fields("id, phone_cipher").Scan(&identities); err != nil {
		return nil, err
	}
	for _, identity := range identities {
		var phone string
		if err := memberOpen(ctx, member.TenantId, identity.Id, "login-phone", identity.PhoneCipher, &phone); err != nil {
			return nil, err
		}
		phones = append(phones, phone)
	}
	seen := map[string]bool{}
	var hashes []string
	for _, phone := range phones {
		if strings.TrimSpace(phone) == "" {
			continue
		}
		// 摘要先把号码归成一种写法（带不带 +86、0086 都一样），一个号码算一次就够。
		hash, err := smsservice.HashSMSPhone(ctx, phone)
		if err != nil {
			return nil, memberEnvelopeError(ctx, err)
		}
		if !seen[hash] {
			seen[hash] = true
			hashes = append(hashes, hash)
		}
	}
	return hashes, nil
}

// releaseMemberLoginMethodsTx 释放第三方账号和登录手机号：在用的第三方账号按解绑处理（保留 Apple 撤销授权），
// 之后会员名下全部身份记录改为已解绑并清除外部账号标识、昵称、号码等个人数据，同一手机号和第三方账号可以注册新会员。
func releaseMemberLoginMethodsTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	var identities []entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: memberID, Status: "active"}).Fields(memberIdentityFields).Order("id").LockUpdate().Scan(&identities); err != nil {
		return err
	}
	for _, identity := range identities {
		p, err := memberProviderTx(ctx, tx, tenant, identity.LastProviderId, false, true)
		if err != nil {
			return err
		}
		if err = memberRevokeIdentityTx(ctx, tx, tenant, identity, p, "unlinked"); err != nil {
			return err
		}
	}
	if _, err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: memberID}).Data(do.TenantMemberIdentity{
		Status: "unlinked", Subject: "", UnionSubject: "", DisplayName: "", CredentialCipher: "", SecurityVersion: gdb.Raw("security_version+1")}).Update(); err != nil {
		return err
	}
	_, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: memberID}).Data(do.TenantMemberPhoneIdentity{
		Status: "unlinked", PhoneCipher: "", PhoneHash: "", PhoneMasked: "", SecurityVersion: gdb.Raw("security_version+1")}).Update()
	return err
}

// anonymizeMemberActivityTx 不删除活动记录：登录记录清除账号名、IP、浏览器信息、登录归属地和设备指纹，收件记录软删除；
// 签到、认证审计、积分和资金流水不含个人数据，原样保留。
func anonymizeMemberActivityTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant, MemberId: memberID}).
		Data(do.TenantMemberLoginLog{Username: "", Ip: "", UserAgent: "", Location: "", DeviceHash: ""}).Update(); err != nil {
		return err
	}
	_, err := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: tenant, MemberId: memberID}).Delete()
	return err
}

// anonymizeMemberRowTx 清除已删除会员行里的个人数据并记下清除时间：账号名改为 deleted_<用户ID> 释放原名，
// 联系电话、邮箱、密码和历史密码、二次验证密钥和恢复码、昵称、姓名、性别、生日、头像、注册 IP、备注清空，积分清零。
// 删除人保持不变。会员表新增个人数据或凭据列时，这里要一起清。
func anonymizeMemberRowTx(ctx context.Context, tx gdb.TX, member entity.TenantMember) error {
	row := func() *gdb.Model {
		return dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{TenantId: member.TenantId, Id: member.Id}).WhereNotNull("deleted_at").WhereNull("anonymized_at")
	}
	// do 对象的时间字段不能写入 NULL，沿用匿名结构体写法；邮箱验证时间要先于或与邮箱同时清空。
	// 二次验证开启时间要先于或与密钥同时清空（约束 chk_tenant_member_mfa_enabled）。
	if err := pgmodel.RequireOne(row().Data(struct {
		EmailVerifiedAt any `orm:"email_verified_at"`
		Birthday        any `orm:"birthday"`
		MfaEnabledAt    any `orm:"mfa_enabled_at"`
	}{}).Update()); err != nil {
		return err
	}
	return pgmodel.RequireOne(row().Data(do.TenantMember{
		Username:           memberDeletedUsernamePrefix + strings.ToLower(member.UserId),
		Phone:              "",
		Email:              "",
		Password:           gdb.Raw("NULL"),
		PasswordHistory:    gjson.New([]string{}),
		MfaSecret:          gdb.Raw("NULL"),
		MfaRecoveryCodes:   gjson.New([]string{}),
		MfaLastUsedStep:    0,
		LocalLoginEnabled:  false,
		Nickname:           "",
		RealName:           "",
		Gender:             0,
		AvatarAttachmentId: gdb.Raw("NULL"),
		RegisterIp:         "",
		Remark:             "",
		Points:             0,
		AnonymizedAt:       gtime.Now(),
	}).Update())
}
