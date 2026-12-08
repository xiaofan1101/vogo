package dashboard

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
)

type sDashboard struct{}

var dashboardService = &sDashboard{}

func Dashboard() *sDashboard {
	return dashboardService
}

// GetStats 获取 Dashboard 统计数据
func (s *sDashboard) GetStats(ctx context.Context) (*model.DashboardStatsOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	today := time.Now().Format("2006-01-02")

	var (
		tenantTotal     int
		userTotal       int
		todayLoginCount int
		registerTrend   []model.DashboardTrend
		activeTrend     []model.DashboardTrend
	)
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		if tenantId == "default" {
			// 租户总数属于平台视角，普通租户不能看到该统计。
			tenantTotal, err = pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Status: 1}).Count()
			if err != nil {
				g.Log().Warningf(ctx, "查询租户总数失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
		}

		userTotal, err = dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{TenantId: tenantId}).
			Count()
		if err != nil {
			g.Log().Warningf(ctx, "查询用户总数失败 error=%s", safelog.DiagnosticError(err))
			return err
		}

		todayLoginCount, err = dao.SysLoginLog.Ctx(ctx).TX(tx).
			Where(do.SysLoginLog{TenantId: tenantId}).
			Where("login_time >= ?", today).
			Count()
		if err != nil {
			g.Log().Warningf(ctx, "查询今日登录数失败 error=%s", safelog.DiagnosticError(err))
			return err
		}

		registerTrend, err = s.getRegisterTrendTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		activeTrend, err = s.getTrendTx(ctx, tx, tenantId, "sys_login_log", 29)
		return err
	}); err != nil {
		return nil, err
	}

	// Redis 在线会话扫描必须在短数据库事务提交后执行。
	onlineCount := systemsession.Online().OnlineCount(ctx, tenantId)
	overview := buildDashboardOverview(tenantId, tenantTotal, userTotal, onlineCount, todayLoginCount)

	return &model.DashboardStatsOutput{
		Overview:      overview,
		RegisterTrend: registerTrend,
		ActiveTrend:   activeTrend,
	}, nil
}

func buildDashboardOverview(tenantId string, tenantTotal int, userTotal int, onlineCount int, todayLoginCount int) model.DashboardOverview {
	overview := model.DashboardOverview{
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

func (s *sDashboard) getTrendTx(ctx context.Context, tx gdb.TX, tenantId, table string, days int) ([]model.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	if table != "sys_login_log" {
		return []model.DashboardTrend{}, nil
	}

	var result []model.DashboardTrend
	if err := dao.SysLoginLog.Ctx(ctx).TX(tx).
		Fields("DATE(login_time) AS date, COUNT(*) AS count").
		Where(do.SysLoginLog{TenantId: tenantId}).
		Where("login_time >= ?", startDate).
		Group("DATE(login_time)").
		Order("date ASC").
		Scan(&result); err != nil {
		return []model.DashboardTrend{}, err
	}
	if result == nil {
		result = []model.DashboardTrend{}
	}
	return result, nil
}

// getRegisterTrend 获取近 30 天注册趋势
func (s *sDashboard) getRegisterTrendTx(ctx context.Context, tx gdb.TX, tenantId string) ([]model.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -29).Format("2006-01-02")

	var result []model.DashboardTrend
	if err := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("DATE(created_at) AS date, COUNT(*) AS count").
		Where(do.AdminUser{TenantId: tenantId}).
		Where("created_at >= ?", startDate).
		Group("DATE(created_at)").
		Order("date ASC").
		Scan(&result); err != nil {
		return []model.DashboardTrend{}, err
	}
	if result == nil {
		result = []model.DashboardTrend{}
	}
	return result, nil
}
