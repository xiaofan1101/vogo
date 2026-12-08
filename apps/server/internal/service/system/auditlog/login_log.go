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
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type sLoginLog struct{}

var loginLogService = &sLoginLog{}

func LoginLog() *sLoginLog {
	return loginLogService
}

// loginLogDataScopeColumns 登录日志没有部门列，「仅本人」按登录账号 ID 关联：用户名可以修改，改成别人用过的名字
// 不能因此看到或删除那个名字留下的日志。
var loginLogDataScopeColumns = systemaccess.DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}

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
func (s *sLoginLog) Record(ctx context.Context, tenantId string, userId int64, username string, success bool, msg string) error {
	if tenantId == "" {
		tenantId = "default"
	}
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return s.recordTx(ctx, tx, tenantId, userId, username, success, msg)
	})
}

func (s *sLoginLog) recordTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, username string, success bool, msg string) error {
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
	var previous []LoginSighting
	if completed {
		deviceHash = LoginDeviceHash(bizctx.DeviceID(ctx))
		if err := dao.SysLoginLog.Ctx(ctx).TX(tx).Fields("device_hash, ip").
			Where(do.SysLoginLog{TenantId: tenantId, UserId: userId, Status: loginLogStatus(true)}).
			WhereGTE("login_time", gtime.New(now.Add(-LoginAlertLookback))).
			OrderDesc("login_time").Limit(loginAlertHistoryLimit).Scan(&previous); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
	}
	logID := snowflake.GenID()
	if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{
		Id:         logID,
		TenantId:   tenantId,
		UserId:     userId,
		Username:   username,
		Ip:         ip,
		Location:   location,
		Browser:    browser,
		Os:         osName,
		Status:     loginLogStatus(success),
		Msg:        msg,
		LoginTime:  gtime.New(now),
		DeviceHash: deviceHash,
	}).Insert(); err != nil {
		return err
	}
	logforward.MarkNew(ctx, tenantId, logforward.AdminLogin)
	if !completed {
		return nil
	}
	newDevice, newLocation := UnfamiliarLogin(previous, LoginSighting{DeviceHash: deviceHash, IP: ip})
	if !newDevice && !newLocation {
		return nil
	}
	text := LoginAlertMessage(newDevice, newLocation, LoginAlertDetail{Time: now.Format("2006-01-02 15:04"), IP: ip, Location: location, Browser: browser, OS: osName})
	return inbox.RecordSystemTx(ctx, tx, tenantId, "system", "login-alert:"+strconv.FormatInt(logID, 10), userId, text)
}

// ParseLoginUserAgent 从 User-Agent 里粗略取出浏览器和系统名称，后台和会员的登录日志、登录提醒共用。
func ParseLoginUserAgent(userAgent string) (browser, osName string) {
	return parseLoginUserAgent(userAgent)
}

func parseLoginUserAgent(userAgent string) (browser, osName string) {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "safari/"):
		browser = "Safari"
	default:
		browser = "Unknown"
	}

	switch {
	case strings.Contains(ua, "windows"):
		osName = "Windows"
	case strings.Contains(ua, "mac os"):
		osName = "macOS"
	case strings.Contains(ua, "linux"):
		osName = "Linux"
	case strings.Contains(ua, "android"):
		osName = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		osName = "iOS"
	default:
		osName = "Unknown"
	}
	return
}

// List 获取登录日志分页列表
func (s *sLoginLog) List(ctx context.Context, req *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "monitor:login-log", req)
	if policyErr != nil {
		return nil, policyErr
	}

	tenantId := bizctx.TenantID(ctx)
	var output *model.LoginLogListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		output, err = s.ListTx(ctx, tx, tenantId, req)
		return err
	})
	return output, err
}

func (s *sLoginLog) ListTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.LoginLogListInput) (*model.LoginLogListOutput, error) {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLoginLog.Ctx(ctx).TX(tx).As("l").Where("l.tenant_id", tenantId)
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.username ILIKE ?"), "%"+req.Username+"%")
		}
		if req.Ip != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "l.ip ILIKE ?"), "%"+req.Ip+"%")
		}
		if req.Status > 0 {
			model = model.Where("l.status", req.Status)
		}
		if req.BeginTime != "" {
			model = model.Where("l.login_time >= ?", req.BeginTime)
		}
		if req.EndTime != "" {
			model = model.Where("l.login_time <= ?", req.EndTime)
		}
		return systemaccess.ApplyDataScopeModelCondition(model, loginLogDataScopeColumns, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []model.LoginLogItem
	if err := buildModel().
		Fields("l.id, l.username, l.ip, l.location, l.browser, l.os, l.status, l.msg, l.login_time").
		Order("l.login_time DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	return &model.LoginLogListOutput{Items: localizeLoginLogItems(ctx, result), Total: total}, nil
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

// Delete 删除登录日志；只删除操作人数据范围内的记录，与列表可见范围一致。
// 失败锁定统计窗口内计入锁定的失败记录跳过不删，条数记在 Retained 里。
func (s *sLoginLog) Delete(ctx context.Context, ids []int64) (*model.LoginLogDeleteOutput, error) {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return nil, err
	}
	return s.deleteInScope(ctx, ids)
}

// Clean 清空操作人数据范围内的登录日志；失败锁定统计窗口内计入锁定的失败记录保留到窗口结束。
func (s *sLoginLog) Clean(ctx context.Context) (*model.LoginLogDeleteOutput, error) {
	return s.deleteInScope(ctx, nil)
}

// deleteInScope 删除数据范围内（ids 为 nil 时为全部）的登录日志，但保留仍在计入失败锁定的记录：
// 删掉它们会把账号的失败计数清零、提前解除锁定。按主键分批删除，大租户清空时每条语句也在请求语句超时内完成。
func (s *sLoginLog) deleteInScope(ctx context.Context, ids []int64) (*model.LoginLogDeleteOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	output := &model.LoginLogDeleteOutput{}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		visible := func() *gdb.Model {
			model := dao.SysLoginLog.Ctx(ctx).TX(tx).As("l").Fields("l.id").Where("l.tenant_id", tenantId)
			if ids != nil {
				model = model.WhereIn("l.id", ids)
			}
			return systemaccess.ApplyDataScopeModelCondition(model, loginLogDataScopeColumns, dataScope)
		}
		windowStart := LoginFailureWindowStartTx(ctx, tx, tenantId)
		if output.Retained, err = WhereLockCountingLoginFailures(visible(), "l.", windowStart).Count(); err != nil {
			return err
		}
		candidates := func() *gdb.Model {
			model := dao.SysLoginLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId)
			if ids != nil {
				model = model.WhereIn("id", ids)
			}
			return model
		}
		deleted, err := deleteLogsInIDBatches(candidates, func(span logIDRange) (int64, error) {
			lockCounting := WhereLockCountingLoginFailures(dao.SysLoginLog.Ctx(ctx).TX(tx).As("c").Fields("c.id").
				Where("c.tenant_id", tenantId).Where("c.id > ? AND c.id <= ?", span.After, span.Through), "c.", windowStart)
			result, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where("tenant_id", tenantId).
				Where("id > ? AND id <= ?", span.After, span.Through).
				Where("id IN (?)", visible().Where("l.id > ? AND l.id <= ?", span.After, span.Through)).
				Where("id NOT IN (?)", lockCounting).
				Delete()
			if err != nil {
				return 0, err
			}
			return result.RowsAffected()
		})
		output.Deleted = int(deleted)
		return err
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}
