package member

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membermenu "vogo/internal/service/member/menuaccess"
	membersessions "vogo/internal/service/member/sessioncache"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func validatePortalMemberTx(ctx context.Context, tx gdb.TX, auth model.MemberPortalAuthenticatedInput, lock bool) (entity.TenantMember, error) {
	if auth.TenantId == "" || auth.MemberId <= 0 || auth.Username == "" || auth.SessionId == "" || auth.SessionVersion <= 0 {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	usable, err := memberTenantUsableIn(pgmodel.PublicTX(ctx, tx, dao.Tenant), auth.TenantId)
	if err != nil {
		return entity.TenantMember{}, err
	}
	if !usable {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	query := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: auth.MemberId, TenantId: auth.TenantId})
	if lock {
		query = query.LockUpdate()
	}
	var member entity.TenantMember
	if err := query.Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
		return member, err
	}
	if !memberAvailable(member, time.Now()) || member.Username != auth.Username {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	version, err := systemsession.CurrentSessionVersionTx(ctx, tx, auth.TenantId, systemsession.SessionPrincipalMember, auth.MemberId)
	if err != nil && !pgmodel.IsNoRows(err) {
		return entity.TenantMember{}, err
	}
	if !systemsession.SessionVersionsMatch(version, auth.SessionVersion) {
		return entity.TenantMember{}, memberSessionExpiredError()
	}
	return member, nil
}

func memberSessionExpiredError() error {
	return inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
}

func (s *MemberService) PortalUpdateProfile(ctx context.Context, input *model.MemberPortalUpdateProfileInput) error {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return memberSessionExpiredError()
	}
	birthday, err := parseMemberBirthday(input.Birthday)
	if err != nil {
		return err
	}
	return tenancy.WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, input.MemberPortalAuthenticatedInput, true)
		if err != nil {
			return err
		}
		// 门户没有头像上传入口，只能保留或清除现有头像。
		if err := validateMemberAvatarAttachment(ctx, tx, input.TenantId, input.AvatarAttachmentId, 0, member.AvatarAttachmentId); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Data(do.TenantMember{Nickname: input.Nickname,
				RealName: strings.TrimSpace(input.RealName), AvatarAttachmentId: nilMemberAvatarAttachmentId(input.AvatarAttachmentId), Gender: input.Gender}).Update(); err != nil {
			return err
		}
		_, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Data(struct {
				Birthday any `orm:"birthday"`
			}{Birthday: birthday}).Update()
		return err
	})
}

// 门户改密核对原密码的次数上限：同一会员 portalChangePasswordWindowSeconds 秒内最多 portalChangePasswordLimit 次，
// 与二次验证核对密码（reauth-password）相同。按会员计数，换新会话不会重置。
const (
	portalChangePasswordLimit         = 5
	portalChangePasswordWindowSeconds = 300
)

func (s *MemberService) PortalChangePassword(ctx context.Context, input *model.MemberPortalChangePasswordInput) error {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return memberSessionExpiredError()
	}
	if err := systemcredential.ValidatePassword(ctx, input.NewPassword); err != nil {
		return err
	}
	// 计数在领取密码名额和 bcrypt 之前：被拒绝的尝试不再占用名额。
	if err := memberAuthRate(ctx, input.TenantId, "change-password", strconv.FormatInt(input.MemberId, 10), portalChangePasswordLimit, portalChangePasswordWindowSeconds); err != nil {
		return err
	}
	// 原密码核对通过后才哈希新密码；核对和哈希都在领取会员门户的密码名额之后进行，不占后台登录的名额。
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	err = tenancy.WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, input.MemberPortalAuthenticatedInput, true)
		if err != nil {
			return err
		}
		if bcrypt.CompareHashAndPassword([]byte(member.Password), []byte(input.OldPassword)) != nil {
			return inputerror.New(consts.CodePasswordWrong, "member.old_password_incorrect")
		}
		if input.NewPassword == input.OldPassword {
			return inputerror.Invalid("auth.new_password_same")
		}
		hash, err := systemcredential.HashPassword(input.NewPassword)
		if err != nil {
			return err
		}
		if err = setMemberPasswordTx(ctx, tx, input.TenantId, do.TenantMember{Id: member.Id, TenantId: input.TenantId}, input.NewPassword, hash, true, do.TenantMember{}); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, input.TenantId, member.Id)
	})
	if err == nil {
		membersessions.Cleanup(ctx, input.TenantId, input.MemberId)
	}
	return err
}

func memberTenantLocation(ctx context.Context, tenantId string) *time.Location {
	name := strings.TrimSpace(configSvc.RuntimeStringForTenant(ctx, tenantId, "system.timezone", ""))
	if name != "" {
		if location, err := time.LoadLocation(name); err == nil {
			return location
		}
	}
	return time.Local
}

func (s *MemberService) PortalCheckin(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberPortalCheckinOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	location := memberTenantLocation(ctx, auth.TenantId)
	now := time.Now().In(location)
	date := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	reward := int64(s.configSvc.RuntimeIntForTenant(ctx, auth.TenantId, "member.checkinPoints", 1))
	if reward < 0 {
		reward = 0
	}
	output := &model.MemberPortalCheckinOutput{CheckedIn: true, CheckinDate: date.Format("2006-01-02"), RewardPoints: reward}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, true)
		if err != nil {
			return err
		}
		if _, err = dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Data(do.TenantMemberCheckin{Id: snowflake.GenID(), TenantId: auth.TenantId,
			MemberId: member.Id, CheckinDate: gtime.NewFromTime(date), RewardPoints: reward}).Insert(); err != nil {
			if isUniqueConstraint(err, "uk_tenant_member_checkin_day") {
				return membermenu.MemberOperationInputError("member.already_checked_in")
			}
			return err
		}
		after, err := addNonnegativeMemberAmount(member.Points, reward, memberPointsKeys)
		if err != nil {
			return err
		}
		if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: member.Id, TenantId: auth.TenantId}).
			Data(do.TenantMember{Points: after}).Update(); err != nil {
			return err
		}
		if reward > 0 {
			if _, err = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Data(do.TenantMemberPointsLog{Id: snowflake.GenID(), TenantId: auth.TenantId,
				MemberId: member.Id, ChangeType: memberPointsChangeCheckin, Points: reward, Balance: after, Reason: memberPointsReasonCheckin}).Insert(); err != nil {
				return err
			}
		}
		output.Points = after
		return nil
	})
	return output, err
}

func (s *MemberService) PortalCheckinStatus(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.MemberPortalCheckinStatusOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	location := memberTenantLocation(ctx, auth.TenantId)
	now := time.Now().In(location)
	date := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	output := &model.MemberPortalCheckinStatusOutput{CheckinDate: date.Format("2006-01-02")}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		output.Points = member.Points
		var row entity.TenantMemberCheckin
		if err := dao.TenantMemberCheckin.Ctx(ctx).TX(tx).Where(do.TenantMemberCheckin{TenantId: auth.TenantId, MemberId: auth.MemberId,
			CheckinDate: gtime.NewFromTime(date)}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		output.CheckedIn = row.Id > 0
		output.RewardPoints = row.RewardPoints
		return nil
	})
	return output, err
}

func (s *MemberService) PortalPointsLogs(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalPointsLogOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalPointsLogOutput{Items: []model.MemberPointsLogItem{}}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		query := dao.TenantMemberPointsLog.Ctx(ctx).TX(tx).Where(do.TenantMemberPointsLog{TenantId: auth.TenantId, MemberId: auth.MemberId})
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var items []model.MemberPointsLogItem
		if err := query.Fields("id,member_id,change_type,points,balance,reason,created_at").Order("created_at DESC,id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
			return err
		}
		output.Items = localizeMemberPointsLogItems(ctx, items)
		return nil
	})
	return output, err
}

func (s *MemberService) PortalBalanceLogs(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalBalanceLogOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalBalanceLogOutput{Items: []model.MemberBalanceLogItem{}}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		output.Balance = member.Balance
		query := dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx).Where(do.TenantMemberBalanceLog{TenantId: auth.TenantId, MemberId: auth.MemberId})
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		return query.Fields("id,member_id,change_type,amount,before_balance,after_balance,biz_no,reason,created_at").Order("created_at DESC,id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&output.Items)
	})
	return output, err
}

func (s *MemberService) PortalNotices(ctx context.Context, auth model.MemberPortalAuthenticatedInput, page, pageSize int) (*model.MemberPortalNoticeOutput, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	output := &model.MemberPortalNoticeOutput{Items: []model.MemberPortalNoticeItem{}}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).As("r").InnerJoin("tenant_member_notice n", "n.id=r.notice_id AND n.tenant_id=r.tenant_id").
			Where("r.tenant_id", auth.TenantId).Where("r.member_id", auth.MemberId).Where("n.status", 1)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []struct {
			model.MemberPortalNoticeItem
			SourceKind string
			TextParams string
		}
		if err := query.Fields("n.id,n.title,n.content,n.source_kind,n.text_params,r.is_read,r.read_at,n.published_at").Order("n.published_at DESC,n.id DESC").
			Limit((page-1)*pageSize, pageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			item := row.MemberPortalNoticeItem
			item.Title = memberNoticeText(ctx, row.SourceKind, item.Title, row.TextParams)
			item.Content = memberNoticeText(ctx, row.SourceKind, item.Content, row.TextParams)
			output.Items = append(output.Items, item)
		}
		return nil
	})
	return output, err
}

func (s *MemberService) PortalNoticeRead(ctx context.Context, auth model.MemberPortalAuthenticatedInput, ids []int64) error {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return memberSessionExpiredError()
	}
	return tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := validatePortalMemberTx(ctx, tx, auth, false); err != nil {
			return err
		}
		// 只改还没读的：已读的保留第一次读到的时间，「全部已读」也不用每次把会员全部的收件记录重写一遍。
		query := dao.TenantMemberNoticeRecipient.Ctx(ctx).TX(tx).Where(do.TenantMemberNoticeRecipient{TenantId: auth.TenantId, MemberId: auth.MemberId, IsRead: false})
		if len(ids) > 0 {
			query = query.WhereIn("notice_id", batchids.UniqueInt64s(ids))
		}
		_, err := query.Data(do.TenantMemberNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).Update()
		return err
	})
}

func (s *MemberService) PortalMenus(ctx context.Context, auth model.MemberPortalAuthenticatedInput) ([]model.MemberMenuItem, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	items := []model.MemberMenuItem{}
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		var rows []entity.TenantMemberMenu
		query := dao.TenantMemberMenu.Ctx(ctx).TX(tx).As("menu").Where("menu.tenant_id", auth.TenantId).Where("menu.status", 1)
		if member.GroupId > 0 {
			query = query.Where(`NOT EXISTS (SELECT 1 FROM tenant_member_group_menu any_map WHERE any_map.tenant_id=menu.tenant_id AND any_map.menu_id=menu.id AND any_map.deleted_at IS NULL)
				OR EXISTS (SELECT 1 FROM tenant_member_group_menu own_map WHERE own_map.tenant_id=menu.tenant_id AND own_map.menu_id=menu.id AND own_map.deleted_at IS NULL AND own_map.group_id=?)`, member.GroupId)
		} else {
			query = query.Where("NOT EXISTS (SELECT 1 FROM tenant_member_group_menu map WHERE map.tenant_id=menu.tenant_id AND map.menu_id=menu.id AND map.deleted_at IS NULL)")
		}
		if err = query.Order("menu.sort ASC,menu.id ASC").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			items = append(items, model.MemberMenuItem{Id: row.Id, Pid: row.Pid, Name: row.Name, Path: row.Path, Icon: row.Icon,
				MenuType: row.MenuType, External: row.External, Status: row.Status, Sort: row.Sort})
		}
		return nil
	})
	return items, err
}

// PortalDeveloperCaller 复核会员会话，返回开发者中心要用的会员身份（邮箱和是否已验证）。
func (s *MemberService) PortalDeveloperCaller(ctx context.Context, auth model.MemberPortalAuthenticatedInput) (*model.OpenAPIDeveloperCaller, error) {
	if !s.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return nil, memberSessionExpiredError()
	}
	var out *model.OpenAPIDeveloperCaller
	err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		member, err := validatePortalMemberTx(ctx, tx, auth, false)
		if err != nil {
			return err
		}
		out = &model.OpenAPIDeveloperCaller{TenantId: auth.TenantId, MemberId: member.Id, Email: member.Email, EmailVerified: member.EmailVerifiedAt != nil && member.Email != ""}
		return nil
	})
	return out, err
}
