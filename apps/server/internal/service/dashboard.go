package service

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/dashboard"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
)

type sDashboard struct{}

var dashboardService = &sDashboard{}

func Dashboard() *sDashboard {
	return dashboardService
}

// GetStats 获取 Dashboard 统计数据
func (s *sDashboard) GetStats(ctx context.Context) (*v1.DashboardStatsRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	today := time.Now().Format("2006-01-02")

	tenantTotal := 0
	if tenantId == "default" {
		// 租户总数属于平台视角，普通租户不能看到该统计。
		count, err := dao.Tenant.Ctx(ctx).Where(do.Tenant{Status: 1}).Count()
		if err != nil {
			g.Log().Warningf(ctx, "查询租户总数失败: %v", err)
		} else {
			tenantTotal = count
		}
	}

	// 用户总数
	userTotal, err := dao.AdminUser.Ctx(ctx).Count()
	if err != nil {
		g.Log().Warningf(ctx, "查询用户总数失败: %v", err)
	}

	// 在线用户数
	onlineCount := Online().OnlineCount(ctx, tenantId)

	// 今日登录数
	todayLoginCount, err := dao.SysLoginLog.Ctx(ctx).Where("login_time >= ?", today).Count()
	if err != nil {
		g.Log().Warningf(ctx, "查询今日登录数失败: %v", err)
	}

	overview := buildDashboardOverview(tenantId, tenantTotal, userTotal, onlineCount, todayLoginCount)

	// 近 30 天注册趋势（按用户创建时间统计）
	registerTrend, _ := s.getRegisterTrend(ctx)
	// 近 30 天活跃趋势（按登录日志统计）
	activeTrend, _ := s.getTrend(ctx, "sys_login_log", 29)

	return &v1.DashboardStatsRes{
		Overview:      overview,
		RegisterTrend: registerTrend,
		ActiveTrend:   activeTrend,
	}, nil
}

func buildDashboardOverview(tenantId string, tenantTotal int, userTotal int, onlineCount int, todayLoginCount int) v1.DashboardOverview {
	overview := v1.DashboardOverview{
		Scope:           "tenant",
		UserTotal:       userTotal,
		OnlineCount:     onlineCount,
		TodayLoginCount: todayLoginCount,
	}
	if tenantId == "default" {
		overview.Scope = "platform"
		overview.TenantTotal = &tenantTotal
	}
	return overview
}

func (s *sDashboard) getTrend(ctx context.Context, table string, days int) ([]v1.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	if table != "sys_login_log" {
		return []v1.DashboardTrend{}, nil
	}

	var result []v1.DashboardTrend
	if err := dao.SysLoginLog.Ctx(ctx).
		Fields("DATE(login_time) AS date, COUNT(*) AS count").
		Where("login_time >= ?", startDate).
		Group("DATE(login_time)").
		Order("date ASC").
		Scan(&result); err != nil {
		return []v1.DashboardTrend{}, err
	}
	if result == nil {
		result = []v1.DashboardTrend{}
	}
	return result, nil
}

// getRegisterTrend 获取近 30 天注册趋势
func (s *sDashboard) getRegisterTrend(ctx context.Context) ([]v1.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -29).Format("2006-01-02")

	var result []v1.DashboardTrend
	if err := dao.AdminUser.Ctx(ctx).
		Fields("DATE(created_at) AS date, COUNT(*) AS count").
		Where("created_at >= ?", startDate).
		Group("DATE(created_at)").
		Order("date ASC").
		Scan(&result); err != nil {
		return []v1.DashboardTrend{}, err
	}
	if result == nil {
		result = []v1.DashboardTrend{}
	}
	return result, nil
}
