package member

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/iplocation"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	"vogo/utility/snowflake"
)

// 会员登录日志里的说明：待二次验证和二次验证码错误不是完成的登录；二次验证码错误与密码错误一样计入失败锁定。
const (
	memberMfaPendingKey = "member.login_mfa_pending"
	memberMfaFailureKey = "member.login_mfa_code_wrong"
)

// memberLoginSuccessKey 按登录方式写登录成功的说明。
func memberLoginSuccessKey(method string) string {
	switch method {
	case "sms":
		return "member.login_succeeded_sms"
	case "social":
		return "member.login_succeeded_social"
	default:
		return "member.login_succeeded"
	}
}

// recordMemberLogin 写入会员登录日志（各种登录方式共用），并记下归属地。completed 表示这次真正完成了登录（签发了会话）：
// 此时记下设备标识，判断是否新设备、新地点，是的话给会员发一条站内消息（规则与后台账号相同，见 systemauditlog.UnfamiliarLogin）。
func recordMemberLogin(ctx context.Context, tenantId string, memberId int64, username string, success, completed bool, message string) error {
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		ip := bizctx.ClientIP(ctx)
		location := iplocation.Lookup(ip)
		now := time.Now()
		completed = completed && success && memberId > 0
		deviceHash := ""
		alertReason := ""
		var previous []systemauditlog.LoginSighting
		if completed {
			deviceHash = systemauditlog.LoginDeviceHash(bizctx.DeviceID(ctx))
			if err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Fields("device_hash, ip").
				Where(do.TenantMemberLoginLog{TenantId: tenantId, MemberId: memberId, Success: true}).
				WhereNot("message", memberMfaPendingKey).
				WhereGTE("created_at", gtime.New(now.Add(-systemauditlog.LoginAlertLookback))).
				OrderDesc("created_at").Limit(500).Scan(&previous); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			alertReason = systemauditlog.LoginAlertReason(previous, systemauditlog.LoginSighting{DeviceHash: deviceHash, IP: ip})
		}
		if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{
			Id:          snowflake.GenID(),
			TenantId:    tenantId,
			MemberId:    nilMemberId(memberId),
			Username:    username,
			Ip:          ip,
			UserAgent:   bizctx.UserAgent(ctx),
			Success:     success,
			Message:     message,
			Location:    location,
			AlertReason: alertReason,
			DeviceHash:  deviceHash,
		}).Insert(); err != nil {
			return err
		}
		logforward.MarkNew(ctx, tenantId, logforward.MemberLogin)
		if alertReason == "" {
			return nil
		}
		browser, osName := systemauditlog.ParseLoginUserAgent(bizctx.UserAgent(ctx))
		text := systemauditlog.LoginAlertMessage(alertReason, systemauditlog.LoginAlertDetail{
			Time: now.Format("2006-01-02 15:04"), IP: ip, Location: location, Browser: browser, OS: osName,
		})
		return recordMemberSecurityNoticeTx(ctx, tx, tenantId, memberId, text)
	})
}

// recordMemberSecurityNoticeTx 给一个会员发一条系统安全提醒（会员站内消息）：只发给这个会员，立即发布。
// 来源记为 system，标题和正文存编码和参数，读出时按查看人的语言渲染。
func recordMemberSecurityNoticeTx(ctx context.Context, tx gdb.TX, tenantId string, memberId int64, text inbox.SystemText) error {
	noticeId := snowflake.GenID()
	if _, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Data(do.TenantMemberNotice{
		Id: noticeId, TenantId: tenantId, Title: text.TitleKey, Content: text.ContentKey, TextParams: text.StoredParams(),
		SourceKind: memberNoticeSourceSystem, TargetType: "members", TargetIds: gjson.New([]int64{memberId}), Status: 1, PublishedAt: gtime.Now(),
	}).Insert(); err != nil {
		return err
	}
	return syncMemberNoticeRecipientsTx(ctx, tx, tenantId, noticeId, "members", []int64{memberId})
}

// memberNoticeSourceSystem 标明会员消息是系统发出的安全提醒，不是商家发布的通知（announcement）。
const memberNoticeSourceSystem = "system"

func (s *MemberService) LoginLogList(ctx context.Context, req *model.MemberLoginLogListInput) (*model.MemberLoginLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberLoginLog", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.TenantMemberLoginLog.Ctx(ctx).Where(do.TenantMemberLoginLog{TenantId: tenantId})
		model = applyMemberRowScope(ctx, model, tenantId, "member_id", dataScope)
		if req.Keyword != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "username ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Keyword)))
		}
		if req.Success != "" {
			model = model.Where("success", req.Success == "true" || req.Success == "1")
		}
		model = createdRange.Apply(model, "created_at")
		if req.Ip != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "ip ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Ip)))
		}
		return model
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.MemberLoginLogItem
	if err := buildModel().
		Fields("id, COALESCE(member_id, 0) AS member_id, username, ip, user_agent, success, message, created_at").
		Order(listfilter.Order(ctx, "memberLoginLog", "", "created_at DESC, id DESC")).
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	return &model.MemberLoginLogListOutput{Items: localizeMemberLoginLogItems(ctx, items), Total: total, TotalCapped: totalCapped}, nil
}

// localizeMemberLoginLogItems 按查看人的语言翻译会员登录日志里的说明；旧记录里的文字原样显示。
func localizeMemberLoginLogItems(ctx context.Context, items []model.MemberLoginLogItem) []model.MemberLoginLogItem {
	localized := make([]model.MemberLoginLogItem, 0, len(items))
	for _, item := range items {
		item.Message = i18n.T(ctx, item.Message, nil)
		localized = append(localized, item)
	}
	return localized
}

// LoginAlerts 与会员日志相同，按会员创建人限制可见范围。
func (s *MemberService) LoginAlerts(ctx context.Context, in model.LoginAlertInput) (*model.LoginAlertOutput, error) {
	tenant := bizctx.TenantID(ctx)
	var result *model.LoginAlertOutput
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		logs := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Where(do.TenantMemberLoginLog{TenantId: tenant})
		logs = applyMemberRowScope(ctx, logs, tenant, "member_id", scope)
		result, err = systemauditlog.QueryLoginAlerts(ctx, logs, in, true)
		return err
	})
	return result, err
}
