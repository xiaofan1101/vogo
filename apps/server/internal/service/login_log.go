package service

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/monitor"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sLoginLog struct{}

var loginLogService = &sLoginLog{}

func LoginLog() *sLoginLog {
	return loginLogService
}

func loginLogStatus(success bool) int {
	if success {
		return 1
	}
	return 2
}

// Record 写入登录日志。
func (s *sLoginLog) Record(ctx context.Context, tenantId, username string, success bool, msg string) error {
	if tenantId == "" {
		tenantId = "default"
	}
	if msg == "" {
		msg = "登录失败"
		if success {
			msg = "登录成功"
		}
	}

	var (
		ip        string
		userAgent string
	)
	if r := g.RequestFromCtx(ctx); r != nil {
		ip = r.GetClientIp()
		userAgent = r.UserAgent()
	}
	browser, osName := parseLoginUserAgent(userAgent)

	err := Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		_, err := dao.SysLoginLog.Ctx(ctx).Data(do.SysLoginLog{
			Id:        utility.GenID(),
			TenantId:  tenantId,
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
	})
	if err == nil {
		Security().RecordLoginSignal(ctx, tenantId, username, success, msg)
	}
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
func (s *sLoginLog) List(ctx context.Context, req *v1.LoginLogListReq) (*v1.LoginLogListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysLoginLog.Ctx(ctx).As("l").Where("l.tenant_id", tenantId)
		if req.Username != "" {
			model = model.Where("l.username ILIKE ?", "%"+req.Username+"%")
		}
		if req.Ip != "" {
			model = model.Where("l.ip ILIKE ?", "%"+req.Ip+"%")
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
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:          "l",
			UsernameColumn: "username",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []v1.LoginLogItem
	if err := buildModel().
		Fields("l.id, l.username, l.ip, l.location, l.browser, l.os, l.status, l.msg, l.login_time").
		Order("l.login_time DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.LoginLogItem{}
	}

	return &v1.LoginLogListRes{Items: result, Total: total}, nil
}

// Delete 删除登录日志
func (s *sLoginLog) Delete(ctx context.Context, ids []int64) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	for _, id := range ids {
		_, err := dao.SysLoginLog.Ctx(ctx).Where(do.SysLoginLog{Id: id, TenantId: tenantId}).Delete()
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean 清空登录日志
func (s *sLoginLog) Clean(ctx context.Context) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	_, err := dao.SysLoginLog.Ctx(ctx).Where(do.SysLoginLog{TenantId: tenantId}).Delete()
	return err
}
