package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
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
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO sys_login_log (id, tenant_id, username, ip, location, browser, os, status, msg, login_time)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			utility.GenID(), tenantId, username, ip, "", browser, osName, loginLogStatus(success), msg, time.Now(),
		)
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

	where := "l.tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Username != "" {
		where += fmt.Sprintf(" AND l.username ILIKE $%d", argIdx)
		args = append(args, "%"+req.Username+"%")
		argIdx++
	}
	if req.Ip != "" {
		where += fmt.Sprintf(" AND l.ip ILIKE $%d", argIdx)
		args = append(args, "%"+req.Ip+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND l.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.BeginTime != "" {
		where += fmt.Sprintf(" AND l.login_time >= $%d", argIdx)
		args = append(args, req.BeginTime)
		argIdx++
	}
	if req.EndTime != "" {
		where += fmt.Sprintf(" AND l.login_time <= $%d", argIdx)
		args = append(args, req.EndTime)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	dataScopeWhere, dataScopeArgs, nextArgIdx := buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:          "l",
		UsernameColumn: "username",
	}, dataScope, argIdx)
	where += dataScopeWhere
	args = append(args, dataScopeArgs...)
	argIdx = nextArgIdx

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_login_log l WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT l.id, l.username, l.ip, l.location, l.browser, l.os, l.status, l.msg, l.login_time FROM sys_login_log l WHERE %s ORDER BY l.login_time DESC, l.id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.LoginLogItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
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
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM sys_login_log WHERE id=$1 AND tenant_id=$2`,
			id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// Clean 清空登录日志
func (s *sLoginLog) Clean(ctx context.Context) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`DELETE FROM sys_login_log WHERE tenant_id=$1`,
		tenantId,
	)
	return err
}
