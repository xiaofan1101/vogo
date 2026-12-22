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

type Service struct {
	onlineSvc *systemsession.Service
}

func New() *Service {
	return &Service{
		onlineSvc: systemsession.New(),
	}
}

// GetStats 获取 Dashboard 统计数据
func (s *Service) GetStats(ctx context.Context) (*model.DashboardStatsOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	today := time.Now().Format("2006-01-02")

	var (
		tenantTotal     int
		userTotal       int
		todayLoginCount int
		registerTrend   []model.DashboardTrend
		activeTrend     []model.DashboardTrend
	)
	if err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
	onlineCount := s.onlineSvc.OnlineCount(ctx, tenantId)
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

func (s *Service) getTrendTx(ctx context.Context, tx gdb.TX, tenantId, table string, days int) ([]model.DashboardTrend, error) {
	startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	if table != "sys_login_log" {
		return []model.DashboardTrend{}, nil
	}

	var result []model.DashboardTrend
	// 汇总过的日子读按天计数（sys_login_daily，见 RefreshLoginDailyTx），其余日子逐天按 login_time 的范围（数据库时区的
	// 当天零点到次日零点）数一次，没有登录的日子不返回。不对整段数据按 DATE(login_time) 分组：分组键是表达式，数据库估不出
	// 有几组（按行数估），会把一个月的登录日志全部排序后再分组，大租户排序写盘；天数固定，逐天按索引数不用排序。
	// 最后一天取到数据库的明天：应用和数据库时区不同、时钟有偏差时，刚写进去的登录也落在范围里。
	if err := tx.Ctx(ctx).Raw(`
		WITH days AS (
			SELECT day::date AS date, day::date::timestamptz AS lo, (day::date + 1)::timestamptz AS hi
			  FROM generate_series($2::date, GREATEST($2::date, CURRENT_DATE) + 1, INTERVAL '1 day') AS day
		)
		SELECT d.date, COALESCE(s.login_count, c.count) AS count
		  FROM days d
		  LEFT JOIN sys_login_daily s ON s.tenant_id = $1 AND s.stat_date = d.date
		 CROSS JOIN LATERAL (
			SELECT COUNT(*) AS count FROM sys_login_log
			 WHERE s.stat_date IS NULL AND tenant_id = $1 AND login_time >= d.lo AND login_time < d.hi
		 ) c
		 WHERE COALESCE(s.login_count, c.count) > 0
		 ORDER BY d.date`, tenantId, startDate).Scan(&result); err != nil {
		return []model.DashboardTrend{}, err
	}
	if result == nil {
		result = []model.DashboardTrend{}
	}
	return result, nil
}

// getRegisterTrend 获取近 30 天注册趋势
func (s *Service) getRegisterTrendTx(ctx context.Context, tx gdb.TX, tenantId string) ([]model.DashboardTrend, error) {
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
