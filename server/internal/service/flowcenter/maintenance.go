package flowcenter

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

var workerOnce sync.Once

func (s *Service) Start(ctx context.Context) {
	workerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			cursor := ""
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					cursor = maintainNextTenants(ctx, cursor)
				}
			}
		}()
	})
}

// maintainNextTenants 巡检游标之后的一批启用租户（按租户号排序，每批 20 个），返回下一次的游标：这批最后一个租户；
// 游标之后已经没有租户时返回空串，下一次从头开始；读租户失败时游标不变，下一次重试这一批。
func maintainNextTenants(ctx context.Context, cursor string) string {
	var tenants []string
	e := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		v, e := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Status: 1}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).WhereGT("id", cursor).Fields("id").Order("id").Limit(20).Array()
		for _, x := range v {
			tenants = append(tenants, x.String())
		}
		return e
	})
	if e != nil {
		g.Log().Warningf(ctx, "流程巡检读取租户失败 error=%s", safelog.DiagnosticError(e))
		return cursor
	}
	if len(tenants) == 0 {
		return ""
	}
	for _, tenant := range tenants {
		if e = maintainTenant(ctx, tenant); e != nil {
			g.Log().Warningf(ctx, "流程巡检失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(e))
		}
	}
	return tenants[len(tenants)-1]
}

func init() {
	cleanupcatalog.Register("flow:history", func(ctx context.Context) error {
		// 和每分钟的巡检一样跳过维护中的租户：恢复数据期间不能删它的流程记录、发超时提醒。
		tenants, err := pgmodel.Public(ctx, dao.Tenant).Where(do.Tenant{Status: 1}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).Fields("id").Order("id").Array()
		if err != nil {
			return err
		}
		var errs []error
		for _, tenant := range tenants {
			errs = append(errs, maintainTenant(ctx, tenant.String()))
		}
		return errors.Join(errs...)
	})
}

// maintainTenant 在一个租户事务里做一次流程巡检：超时提醒，提醒和终止退回后没有重新提交的流程，按保留期清理已结束的流程实例。
func maintainTenant(ctx context.Context, tenant string) error {
	child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), 30*time.Second)
	defer cancel()
	return transaction(child, maintenanceTx)
}

func maintenanceTx(ctx context.Context, tx gdb.TX) error {
	runtime, e := configTx(ctx, tx)
	if e != nil {
		return e
	}
	tenant := bizctx.TenantID(ctx)
	if runtime.TimeoutEnabled {
		ids, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant, Status: "pending", Kind: "approval"}).WhereLT("due_at", gtime.Now()).Where("(reminded_at IS NULL OR reminded_at < ?)", gtime.New(time.Now().Add(-time.Duration(runtime.ReminderMinutes)*time.Minute))).Fields("instance_id").Order("due_at,id").Limit(100).Array()
		if e != nil {
			return e
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id.Int64()] {
				continue
			}
			seen[id.Int64()] = true
			var i entity.FlowInstance
			if e := optional(dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant, Id: id.Int64(), Status: "running"}).Fields("id,tenant_id,title,status,round,initiator_id,dept_id").LockUpdateSkipLocked().Scan(&i)); e != nil {
				return e
			}
			if i.Id == 0 {
				continue
			}
			if e := remindInstanceTx(ctx, tx, i, runtime, true); e != nil {
				return e
			}
		}
	}
	if e = maintainReturnedTx(ctx, tx, runtime); e != nil {
		return e
	}
	cutoff := gtime.New(time.Now().AddDate(0, 0, -runtime.HistoryDays))
	ids, e := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant}).WhereLT("ended_at", cutoff).Fields("id").Order("ended_at,id").Limit(100).LockUpdateSkipLocked().Array()
	if e != nil || len(ids) == 0 {
		return e
	}
	if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: tenant}).WhereIn("instance_id", ids).Delete(); e != nil {
		return e
	}
	if _, e = dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: tenant}).WhereIn("instance_id", ids).Delete(); e != nil {
		return e
	}
	r, e := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: tenant}).WhereIn("id", ids).WhereLT("ended_at", cutoff).Delete()
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if int(n) != len(ids) {
		return conflict()
	}
	return nil
}
