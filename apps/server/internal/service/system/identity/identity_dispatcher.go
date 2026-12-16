package identity

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

const (
	identityWorkerCount   = 4
	identityTenantWorkers = 2
	identityPendingLimit  = 512
	identityLeaseDuration = 3 * time.Minute
)

type identityCandidate struct {
	TenantID string
	SourceID int64
	Deadline time.Time
}
type identityCandidateKey struct {
	TenantID string
	SourceID int64
}

func (c identityCandidate) key() identityCandidateKey {
	return identityCandidateKey{c.TenantID, c.SourceID}
}

// Scanning and admission are independent of directory I/O. The queue is only a
// bounded hint cache; PostgreSQL remains the durable owner of jobs and leases.
func runIdentityDispatcher(ctx context.Context, interval time.Duration, scan func(context.Context) ([]identityCandidate, error), execute func(context.Context, identityCandidate) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	pending := map[identityCandidateKey]identityCandidate{}
	active := map[identityCandidateKey]bool{}
	tenants := map[string]int{}
	completed := make(chan identityCandidate, identityWorkerCount)
	var workers sync.WaitGroup
	defer workers.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case candidate := <-completed:
			delete(active, candidate.key())
			tenants[candidate.TenantID]--
		case <-ticker.C:
			candidates, err := scan(ctx)
			if err != nil {
				g.Log().Warningf(ctx, "身份源调度扫描失败 error=%s", safelog.DiagnosticError(err))
				continue
			}
			for _, candidate := range candidates {
				if !active[candidate.key()] {
					pending[candidate.key()] = candidate
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		ordered := make([]identityCandidate, 0, len(pending))
		for _, c := range pending {
			ordered = append(ordered, c)
		}
		sort.Slice(ordered, func(i, j int) bool {
			a, b := ordered[i], ordered[j]
			if !a.Deadline.Equal(b.Deadline) {
				return a.Deadline.Before(b.Deadline)
			}
			if a.TenantID != b.TenantID {
				return a.TenantID < b.TenantID
			}
			return a.SourceID < b.SourceID
		})
		// Keep the most urgent candidates. Others remain discoverable in PostgreSQL.
		for i, c := range ordered {
			if i >= identityPendingLimit {
				delete(pending, c.key())
				continue
			}
			if len(active) >= identityWorkerCount || tenants[c.TenantID] >= identityTenantWorkers {
				continue
			}
			delete(pending, c.key())
			active[c.key()] = true
			tenants[c.TenantID]++
			workers.Add(1)
			go func(c identityCandidate) {
				defer workers.Done()
				child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: c.TenantID}), 2*time.Minute)
				defer cancel()
				if err := execute(child, c); err != nil {
					g.Log().Warningf(child, "身份源同步失败 tenant=%s source=%d error=%s", c.TenantID, c.SourceID, safelog.DiagnosticError(err))
				}
				completed <- c
			}(c)
		}
	}
}

// Cursor pagination prevents the first tenant page from starving later tenants.
func scanIdentityCandidates(ctx context.Context, cursor *string) ([]identityCandidate, error) {
	var tenants []string
	scanCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := pgmodel.Public(scanCtx, dao.Tenant).Fields("id").WhereGT("id", *cursor).Where(do.Tenant{Status: 1}).Where(tenancy.NotInMaintenanceCondition("tenant.id")).Order("id").Limit(20).Array()
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		tenants = append(tenants, r.String())
	}
	if len(tenants) == 0 {
		*cursor = ""
		return nil, nil
	}
	*cursor = tenants[len(tenants)-1]
	var result []identityCandidate
	for _, tenant := range tenants {
		child, stop := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), time.Second)
		err := tenancy.Service().WithTenantContext(child, tenant, func(ctx context.Context, tx gdb.TX) error {
			var sources []struct {
				Id                               int64
				Kind                             string
				StaleSeconds                     int
				LastSyncAt, NextSyncAt, QueuedAt *gtime.Time
			}
			// One active collecting run per source is enforced by uk_identity_collecting.
			err := dao.AdminIdentitySource.Ctx(ctx).TX(tx).As("s").LeftJoin("admin_identity_sync_run r", "r.tenant_id=s.tenant_id AND r.source_id=s.id AND r.status='queued'").Where("s.tenant_id", tenant).
				Where("(r.id IS NOT NULL OR (s.status=1 AND (s.next_sync_at IS NULL OR s.next_sync_at<=NOW())))").
				WhereNotIn("s.kind", []string{"oauth2", "oidc", "saml"}).
				Fields("s.id,s.kind,s.stale_seconds,s.last_sync_at,s.next_sync_at,r.created_at AS queued_at").
				Order("COALESCE(s.last_sync_at + s.stale_seconds * INTERVAL '1 second', s.next_sync_at, to_timestamp(0)),s.id").Limit(32).Scan(&sources)
			if err != nil {
				return err
			}
			for _, s := range sources {
				deadline := time.Unix(0, 0)
				if (directory.Config{Kind: s.Kind}).DataOnly() {
					if s.NextSyncAt != nil {
						deadline = s.NextSyncAt.Time
					}
				} else if s.LastSyncAt != nil {
					deadline = s.LastSyncAt.Add(time.Duration(s.StaleSeconds) * time.Second).Time
				}
				if s.QueuedAt != nil && s.QueuedAt.Time.Before(deadline) {
					(deadline) = s.QueuedAt.Time
				}
				result = append(result, identityCandidate{TenantID: tenant, SourceID: s.Id, Deadline: deadline})
			}
			return nil
		})
		stop()
		if err != nil {
			g.Log().Warningf(ctx, "身份源调度候选读取失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
		}
		cleanupExpiredIdentityTickets(ctx, tenant)
	}
	return result, nil
}

// cleanupExpiredIdentityTickets 在单独的短事务里清理租户过期的登录票据：只接 SAML/OIDC 的租户不会成为同步候选，
// 清理不能依赖领取同步任务；失败只记日志，不影响候选扫描。
func cleanupExpiredIdentityTickets(ctx context.Context, tenant string) {
	child, stop := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), time.Second)
	defer stop()
	if err := tenancy.Service().WithTenantContext(child, tenant, func(ctx context.Context, tx gdb.TX) error {
		return cleanupExpiredIdentityTicketsTx(ctx, tx, tenant)
	}); err != nil {
		g.Log().Warningf(ctx, "身份源过期登录票据清理失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
	}
}
