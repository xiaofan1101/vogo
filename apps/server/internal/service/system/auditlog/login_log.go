package auditlog

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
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
	"vogo/utility/snowflake"
)

type LoginLogService struct{}

func NewLoginLogService() *LoginLogService { return &LoginLogService{} }

// applyLogAccountScope 用同租户账号 ID 关联当前所属部门，不能根据可复用的历史用户名认领日志。
// 只有全部范围包含账号已删除或未识别到账号的记录。
func applyLogAccountScope(ctx context.Context, tx gdb.TX, logs *gdb.Model, tenantID string, scope systemaccess.DataScopeContext) *gdb.Model {
	if scope.Scope == systemaccess.DataScopeAll {
		return logs
	}
	accounts := dao.AdminUser.Ctx(ctx).TX(tx).As("scope_account").Fields("scope_account.id").Where("scope_account.tenant_id", tenantID)
	accounts = systemaccess.ApplyDataScopeModelCondition(accounts, systemaccess.LogAccountScopeColumns, scope)
	return logs.WhereIn("l.user_id", accounts)
}

func loginLogStatus(success bool) int {
	if success {
		return 1
	}
	return 2
}

// UnresolvedLoginUserId 登录时没能对应到本地账号（用户名不存在、企业目录校验失败等），登录日志不归属任何账号。
const UnresolvedLoginUserId int64 = 0

// Record 写入登录日志。userId 是登录时对应到的本地账号，没有时传 UnresolvedLoginUserId；
// 「仅本人」的数据范围按它关联，不按会被修改的用户名。
func (s *LoginLogService) Record(ctx context.Context, tenantId string, userId int64, username string, success bool, msg string) error {
	if tenantId == "" {
		tenantId = "default"
	}
	return tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return s.recordTx(ctx, tx, tenantId, userId, username, success, msg)
	})
}

func (s *LoginLogService) recordTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, username string, success bool, msg string) error {
	if msg == "" {
		msg = "auth.login_failed"
		if success {
			msg = "auth.login_succeeded"
		}
	}

	ip := bizctx.ClientIP(ctx)
	userAgent := bizctx.UserAgent(ctx)
	browser, osName := parseLoginUserAgent(userAgent)
	location := iplocation.Lookup(ip)
	now := time.Now()
	// 只有真正完成的登录（不含密码正确、还差二次验证的那一步）记设备并判断是否异常，否则同一次登录会提醒两次。
	completed := success && userId != UnresolvedLoginUserId && msg != LoginMfaPendingKey
	deviceHash := ""
	alertReason := ""
	var previous []LoginSighting
	if completed {
		deviceHash = LoginDeviceHash(bizctx.DeviceID(ctx))
		if err := dao.SysLoginLog.Ctx(ctx).TX(tx).Fields("device_hash, ip").
			Where(do.SysLoginLog{TenantId: tenantId, UserId: userId, Status: loginLogStatus(true)}).
			WhereNot("msg", LoginMfaPendingKey).
			WhereGTE("login_time", gtime.New(now.Add(-LoginAlertLookback))).
			OrderDesc("login_time").Limit(loginAlertHistoryLimit).Scan(&previous); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		alertReason = LoginAlertReason(previous, LoginSighting{DeviceHash: deviceHash, IP: ip})
	}
	logID := snowflake.GenID()
	if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{
		Id:          logID,
		TenantId:    tenantId,
		UserId:      userId,
		Username:    username,
		Ip:          ip,
		Location:    location,
		Browser:     browser,
		Os:          osName,
		Status:      loginLogStatus(success),
		Msg:         msg,
		LoginTime:   gtime.New(now),
		AlertReason: alertReason,
		DeviceHash:  deviceHash,
	}).Insert(); err != nil {
		return err
	}
	logforward.MarkNew(ctx, tenantId, logforward.AdminLogin)
	if alertReason == "" {
		return nil
	}
	text := LoginAlertMessage(alertReason, LoginAlertDetail{Time: now.Format("2006-01-02 15:04"), IP: ip, Location: location, Browser: browser, OS: osName})
	return inbox.RecordSystemTx(ctx, tx, tenantId, "system", inbox.LoginAlertPrefix+strconv.FormatInt(logID, 10), userId, text)
}

// ParseLoginUserAgent 从 User-Agent 里粗略取出浏览器和系统名称，后台和会员的登录日志、登录提醒共用。
func ParseLoginUserAgent(userAgent string) (browser, osName string) {
	return parseLoginUserAgent(userAgent)
}

func parseLoginUserAgent(userAgent string) (browser, osName string) {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "edg/"), strings.Contains(ua, "edga/"), strings.Contains(ua, "edgios/"):
		browser = "Edge"
	case strings.Contains(ua, "chrome/"), strings.Contains(ua, "crios/"):
		browser = "Chrome"
	case strings.Contains(ua, "firefox/"), strings.Contains(ua, "fxios/"):
		browser = "Firefox"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	default:
		browser = "Unknown"
	}

	switch {
	case strings.Contains(ua, "windows"):
		osName = "Windows"
	// 移动端也会携带 Linux 或 like Mac OS X，先判断移动系统。
	case strings.Contains(ua, "android"):
		osName = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		osName = "iOS"
	case strings.Contains(ua, "mac os"):
		osName = "macOS"
	case strings.Contains(ua, "linux"):
		osName = "Linux"
	default:
		osName = "Unknown"
	}
	return
}

// List 获取登录日志分页列表
func (s *LoginLogService) List(ctx context.Context, req *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "security:login-log", req)
	if policyErr != nil {
		return nil, policyErr
	}
	// 页面列表：总数只数到上限，只能翻看前面这些（导出复用 ListTx，不带这个标记）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}

	tenantId := bizctx.TenantID(ctx)
	var output *model.LoginLogListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.ListTx(ctx, tx, tenantId, req)
		return err
	})
	return output, err
}

func (s *LoginLogService) ListTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	// 页面和导出均按本次读取的有效权限选列，不把无权查看的原因带入结果。
	policy, resource, ok := fieldpolicy.Current(ctx)
	if !ok || resource != "security:login-log" {
		var err error
		ctx, err = systemaccess.PrepareExportReadContext(ctx, "security:login-log", req)
		if err != nil {
			return nil, err
		}
		policy, _, _ = fieldpolicy.Current(ctx)
	}
	fields := "l.id, l.username, l.ip, l.location, l.browser, l.os, l.status, l.msg, l.login_time"
	if policy.CanView("security:login-log", "alertReason") {
		fields += ", l.alert_reason"
	} else if req.AlertReason != "" {
		return nil, fieldpolicy.Denied()
	}
	loginTime, err := listfilter.ParseInclusiveTimeRange(req.BeginTime, req.EndTime)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLoginLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId)
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.username ILIKE ?"), pgmodel.LikeContains(req.Username))
		}
		if req.Ip != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.ip ILIKE ?"), pgmodel.LikeContains(req.Ip))
		}
		if req.AlertReason != "" {
			model = model.Where("l.alert_reason", req.AlertReason)
		}
		if req.Status > 0 {
			model = model.Where("l.status", req.Status)
		}
		model = loginTime.Apply(model, "l.login_time")
		return applyLogAccountScope(ctx, tx, model, tenantId, dataScope)
	}

	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []model.LoginLogItem
	if err := buildModel().
		Fields(fields).
		Order(listfilter.Order(ctx, "loginLog", "l.", "l.login_time DESC, l.id DESC")).
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	return &model.LoginLogListOutput{Items: localizeLoginLogItems(ctx, result), Total: total, TotalCapped: totalCapped}, nil
}

// localizeLoginLogItems 按查看人的语言翻译登录日志里的说明和「内网」标记；地名和旧记录里的文字原样显示。
func localizeLoginLogItems(ctx context.Context, items []model.LoginLogItem) []model.LoginLogItem {
	localized := make([]model.LoginLogItem, 0, len(items))
	for _, item := range items {
		item.Msg = i18n.T(ctx, item.Msg, nil)
		item.Location = i18n.T(ctx, item.Location, nil)
		localized = append(localized, item)
	}
	return localized
}
