package member

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/iplocation"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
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
// 此时记下设备标识，判断是否新设备、新地点，是的话给会员发一条站内消息（规则与后台账号相同，见 systemservice.UnfamiliarLogin）。
func recordMemberLogin(ctx context.Context, tenantId string, memberId int64, username string, success, completed bool, message string) error {
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		ip := bizctx.ClientIP(ctx)
		location := iplocation.Lookup(ip)
		now := time.Now()
		completed = completed && success && memberId > 0
		deviceHash := ""
		var previous []systemauditlog.LoginSighting
		if completed {
			deviceHash = systemauditlog.LoginDeviceHash(bizctx.DeviceID(ctx))
			if err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Fields("device_hash, ip").
				Where(do.TenantMemberLoginLog{TenantId: tenantId, MemberId: memberId, Success: true}).
				WhereGTE("created_at", gtime.New(now.Add(-systemauditlog.LoginAlertLookback))).
				OrderDesc("created_at").Limit(500).Scan(&previous); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
		}
		if _, err := dao.TenantMemberLoginLog.Ctx(ctx).TX(tx).Data(do.TenantMemberLoginLog{
			Id:         snowflake.GenID(),
			TenantId:   tenantId,
			MemberId:   nilMemberId(memberId),
			Username:   username,
			Ip:         ip,
			UserAgent:  bizctx.UserAgent(ctx),
			Success:    success,
			Message:    message,
			Location:   location,
			DeviceHash: deviceHash,
		}).Insert(); err != nil {
			return err
		}
		logforward.MarkNew(ctx, tenantId, logforward.MemberLogin)
		if !completed {
			return nil
		}
		newDevice, newLocation := systemauditlog.UnfamiliarLogin(previous, systemauditlog.LoginSighting{DeviceHash: deviceHash, IP: ip})
		if !newDevice && !newLocation {
			return nil
		}
		browser, osName := systemauditlog.ParseLoginUserAgent(bizctx.UserAgent(ctx))
		text := systemauditlog.LoginAlertMessage(newDevice, newLocation, systemauditlog.LoginAlertDetail{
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
