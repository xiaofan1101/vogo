package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sLoginLog struct{}

var loginLogService = &sLoginLog{}

func LoginLog() *sLoginLog {
	return loginLogService
}

// loginLogDataScopeColumns 登录日志没有部门列，「仅本人」按登录账号 ID 关联：用户名可以修改，改成别人用过的名字
// 不能因此看到或删除那个名字留下的日志。
var loginLogDataScopeColumns = DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}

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
		msg = "登录失败"
		if success {
			msg = "登录成功"
		}
	}

	ip := bizctx.ClientIP(ctx)
	userAgent := bizctx.UserAgent(ctx)
	browser, osName := parseLoginUserAgent(userAgent)

	_, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		UserId:    userId,
		Username:  username,
		Ip:        ip,
		Location:  "",
		Browser:   browser,
		Os:        osName,
		Status:    loginLogStatus(success),
		Msg:       msg,
		LoginTime: gtime.Now(),
	}).Insert()
	return err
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
	ctx, policyErr := PrepareExportReadContext(ctx, "monitor:login-log", req)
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
	dataScope, err := Role().CurrentDataScopeTx(ctx, tx)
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
		return ApplyDataScopeModelCondition(model, loginLogDataScopeColumns, dataScope)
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
	if result == nil {
		result = []model.LoginLogItem{}
	}

	return &model.LoginLogListOutput{Items: result, Total: total}, nil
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
		dataScope, err := Role().CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		visible := func() *gdb.Model {
			model := dao.SysLoginLog.Ctx(ctx).TX(tx).As("l").Fields("l.id").Where("l.tenant_id", tenantId)
			if ids != nil {
				model = model.WhereIn("l.id", ids)
			}
			return ApplyDataScopeModelCondition(model, loginLogDataScopeColumns, dataScope)
		}
		windowStart := loginFailureWindowStartTx(ctx, tx, tenantId)
		if output.Retained, err = whereLockCountingLoginFailures(visible(), "l.", windowStart).Count(); err != nil {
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
			lockCounting := whereLockCountingLoginFailures(dao.SysLoginLog.Ctx(ctx).TX(tx).As("c").Fields("c.id").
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
