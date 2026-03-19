package service

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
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

	// 租户总数（查 public 表）
	tenantTotal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant WHERE status = 1",
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询租户总数失败: %v", err)
	}

	// 用户总数
	userTotal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM shared.admin_user WHERE deleted_at IS NULL",
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询用户总数失败: %v", err)
	}

	// 在线用户数
	onlineCount := Online().OnlineCount(ctx, tenantId)

	// 今日登录数
	todayLoginCount, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM shared.sys_login_log WHERE login_time >= $1", today,
	).Value()
	if err != nil {
		g.Log().Warningf(ctx, "查询今日登录数失败: %v", err)
	}

	overview := v1.DashboardOverview{
		TenantTotal:     tenantTotal.Int(),
		UserTotal:       userTotal.Int(),
		OnlineCount:     onlineCount,
		TodayLoginCount: todayLoginCount.Int(),
	}

	// 近 30 天注册趋势（按用户创建时间统计）
	registerTrend, _ := s.getRegisterTrend(ctx)
	// 近 30 天活跃趋势（按登录日志统计）
	activeTrend, _ := s.getTrend(ctx, "shared.sys_login_log", 29)

	return &v1.DashboardStatsRes{
		Overview:      overview,
		RegisterTrend: registerTrend,
		ActiveTrend:   activeTrend,
	}, nil
}

func (s *sDashboard) getTrend(ctx context.Context, table string, days int) ([]v1.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	// sys_login_log 使用 login_time 字段，其他表使用 created_at
	timeCol := "created_at"
	if table == "shared.sys_login_log" {
		timeCol = "login_time"
	}

	var result []v1.DashboardTrend
	err := g.DB().Ctx(ctx).Raw(
		"SELECT DATE("+timeCol+") as date, COUNT(*) as count FROM "+table+" WHERE "+timeCol+" >= $1 GROUP BY DATE("+timeCol+") ORDER BY date ASC",
		startDate,
	).Scan(&result)
	if err != nil {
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
	err := g.DB().Ctx(ctx).Raw(
		"SELECT DATE(created_at) as date, COUNT(*) as count FROM shared.admin_user WHERE created_at >= $1 AND deleted_at IS NULL GROUP BY DATE(created_at) ORDER BY date ASC",
		startDate,
	).Scan(&result)
	if err != nil {
		return []v1.DashboardTrend{}, err
	}
	if result == nil {
		result = []v1.DashboardTrend{}
	}
	return result, nil
}
