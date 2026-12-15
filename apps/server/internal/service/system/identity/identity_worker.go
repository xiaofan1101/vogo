package identity

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

var identityStart sync.Once

func init() {
	cleanupcatalog.Register("identity:history", cleanupIdentityRound)
}

// cleanupIdentityRound 对全部未删除租户清理一轮过期的登录票据和过了保留期的同步记录。平时票据随调度器的候选扫描清理
// （cleanupExpiredIdentityTickets），同步记录在领取同步任务时清理（processIdentitySyncWithReader），这里是同样的两步。
func cleanupIdentityRound(ctx context.Context) error {
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	var errs []error
	for _, scope := range scopes {
		tenantCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: scope.Id})
		errs = append(errs, tenancy.Service().WithTenantContext(tenantCtx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			if err := cleanupExpiredIdentityTicketsTx(ctx, tx, scope.Id); err != nil {
				return err
			}
			return cleanupIdentityHistoryTx(ctx, tx, scope.Id)
		}))
	}
	return errors.Join(errs...)
}

func (s *sIdentitySource) Start(ctx context.Context) {
	identityStart.Do(func() {
		go func() {
			cursor := ""
			runIdentityDispatcher(ctx, time.Second, func(ctx context.Context) ([]identityCandidate, error) { return scanIdentityCandidates(ctx, &cursor) }, func(ctx context.Context, c identityCandidate) error { return s.processIdentitySync(ctx, c.SourceID) })
		}()
	})
}
func (s *sIdentitySource) processIdentitySync(ctx context.Context, sourceID int64) error {
	return s.processIdentitySyncWithReader(ctx, sourceID, func(ctx context.Context, cfg directory.Config) (directory.Snapshot, error) {
		p, err := directory.New(cfg)
		if err != nil {
			return directory.Snapshot{}, err
		}
		return p.Snapshot(ctx)
	})
}

func (s *sIdentitySource) processIdentitySyncWithReader(ctx context.Context, sourceID int64, read func(context.Context, directory.Config) (directory.Snapshot, error)) error {
	tenant := bizctx.TenantID(ctx)
	var run entity.AdminIdentitySyncRun
	var source entity.AdminIdentitySource
	var cfg directory.Config
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// Serialize admission for a tenant across replicas, without holding a
		// connection or transaction while reading an external directory.
		locked, err := tx.GetValue("SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))", "identity-admission:"+tenant)
		if err != nil {
			return err
		}
		if !locked.Bool() {
			return nil
		}
		if err := cleanupIdentityHistoryTx(ctx, tx, tenant); err != nil {
			return err
		}
		// Expired leases become failed. An interrupted directory read is never a complete snapshot.
		if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "running"}).WhereLT("lease_until", gtime.Now()).Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "identity.run_read_interrupted", FinishedAt: gtime.Now(), Snapshot: gjson.New(map[string]any{})}).Update(); err != nil {
			return err
		}
		running, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "running"}).Count()
		if err != nil {
			return err
		}
		if running >= identityTenantWorkers {
			return nil
		}
		var due entity.AdminIdentitySource
		if err := identityOptional(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: sourceID, Status: 1}).WhereNotIn("kind", []string{"oauth2", "oidc", "saml"}).Where("next_sync_at IS NULL OR next_sync_at<=NOW()").Fields("id,tenant_id,kind,version,sync_interval,stale_seconds").Order("next_sync_at,id").Limit(1).LockUpdateSkipLocked().Scan(&due)); err != nil {
			return err
		}
		if due.Id > 0 {
			count, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: due.Id}).WhereIn("status", []string{"queued", "running"}).Count()
			if err != nil {
				return err
			}
			if count == 0 {
				if _, err = enqueueIdentitySyncTx(ctx, tx, due, "scheduled"); err != nil {
					return err
				}
			}
			interval := min(due.SyncInterval, max(30, due.StaleSeconds/2))
			if (directory.Config{Kind: due.Kind}).DataOnly() {
				interval = due.SyncInterval
			}
			if err = pgmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: due.Id}).Data(do.AdminIdentitySource{NextSyncAt: gtime.New(time.Now().Add(time.Duration(interval) * time.Second))}).Update()); err != nil {
				return err
			}
		}
		if err := identityOptional(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, SourceId: sourceID, Status: "queued"}).Fields("id,tenant_id,source_id,source_version,mode,created_at").Order("id").Limit(1).LockUpdateSkipLocked().Scan(&run)); err != nil {
			return err
		}
		if run.Id == 0 {
			return nil
		}
		source, err = sourceTx(ctx, tx, run.SourceId, false)
		if err != nil {
			return err
		}
		cfg, err = sourceConfig(ctx, source)
		if err != nil {
			return err
		}
		return pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "queued"}).Data(do.AdminIdentitySyncRun{Status: "running", LeaseUntil: gtime.New(time.Now().Add(identityLeaseDuration)), Summary: gjson.New(map[string]any{"queueDelayMs": identityQueueDelay(run.CreatedAt)})}).Update())
	})
	if err != nil || run.Id == 0 {
		return err
	}
	queueDelayMs := identityQueueDelay(run.CreatedAt)
	g.Log().Infof(ctx, "身份源同步领取 source=%d queue_delay_ms=%d", sourceID, queueDelayMs)
	snap, readErr := read(ctx, cfg)
	if readErr == nil {
		readErr = snap.Validate()
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	err = tenancy.Service().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error {
		current, err := sourceTx(ctx, tx, source.Id, true)
		if err != nil {
			return err
		}
		active, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Where("lease_until>clock_timestamp()").Count()
		if err != nil {
			return err
		}
		if active != 1 {
			return inputerror.Invalid("identity.sync_lease_expired")
		}
		if current.Version != run.SourceVersion {
			readErr = inputerror.Invalid("identity.config_changed_preview")
		}
		if readErr != nil {
			if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{LastError: "identity.run_read_failed"}).Update(); err != nil {
				return err
			}
			return pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Where("lease_until>clock_timestamp()").Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "identity.run_read_failed", FinishedAt: gtime.Now()}).Update())
		}
		users, orgs, err := identityRowsTx(ctx, tx, source)
		if err != nil {
			return err
		}
		items, revoked, active := buildIdentityPlan(snap, users, orgs, cfg)
		if !cfg.DataOnly() {
			mappings, err := sourceMappingsTx(ctx, tx, source.Id)
			if err != nil {
				return err
			}
			if err = annotateIdentityPlanTx(ctx, tx, snap, users, source.AutoCreate, mappings, items); err != nil {
				return err
			}
		}
		annotateOrganizationPlan(snap, cfg, items)
		encrypted, err := identityJSON(ctx, tenant, run.Id, IdentitySnapshotPurpose, snap)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err = pgmodel.RequireOne(dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Data(identitySyncItemData(tenant, run.Id, item)).Insert()); err != nil {
				return err
			}
		}
		return pgmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Where("lease_until>clock_timestamp()").Data(do.AdminIdentitySyncRun{Status: "ready", Snapshot: encrypted, Summary: gjson.New(map[string]any{"users": len(snap.Users), "departments": len(snap.Departments), "revoked": revoked, "activeBefore": active, "queueDelayMs": queueDelayMs}), FinishedAt: gtime.Now()}).Update())
	})
	if err != nil {
		return err
	}
	if readErr == nil && run.Mode == "scheduled" {
		applyErr := tenancy.Service().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error { return applyIdentityRunTx(ctx, tx, run.Id, true) })
		if applyErr != nil {
			return tenancy.Service().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error {
				_, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "ready"}).Data(do.AdminIdentitySyncRun{ErrorMessage: "identity.run_auto_apply_incomplete"}).Update()
				return err
			})
		}
	}
	return nil
}

// cleanupExpiredIdentityTicketsTx 删除租户已过期的登录票据（每次最多 200 条）。票据由 OAuth/OIDC/SAML 登录产生，
// 与目录同步无关，由调度扫描对每个启用的租户执行。
func cleanupExpiredIdentityTicketsTx(ctx context.Context, tx gdb.TX, tenant string) error {
	tickets, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: tenant}).WhereLT("expires_at", gtime.Now()).Fields("id").Order("expires_at,id").Limit(200).Array()
	if err != nil || len(tickets) == 0 {
		return err
	}
	_, err = dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: tenant}).WhereIn("id", tickets).Delete()
	return err
}

// Bounded maintenance: encrypted previews and finished runs are not retained indefinitely.
func cleanupIdentityHistoryTx(ctx context.Context, tx gdb.TX, tenant string) error {
	expired, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "ready"}).WhereLT("created_at", gtime.New(time.Now().Add(-10*time.Minute))).Fields("id").Order("created_at,id").Limit(100).Array()
	if err != nil {
		return err
	}
	if len(expired) > 0 {
		if _, err = dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "ready"}).WhereIn("id", expired).Data(do.AdminIdentitySyncRun{Status: "failed", Snapshot: gjson.New(map[string]any{}), ErrorMessage: "identity.preview_expired"}).Update(); err != nil {
			return err
		}
	}
	old, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant}).WhereIn("status", []string{"applied", "failed"}).WhereLT("created_at", gtime.New(time.Now().Add(-30*24*time.Hour))).Fields("id").Order("created_at,id").Limit(100).Array()
	if err != nil {
		return err
	}
	if len(old) > 0 {
		if _, err = dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncItem{TenantId: tenant}).WhereIn("run_id", old).Delete(); err != nil {
			return err
		}
		if _, err = dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant}).WhereIn("id", old).Delete(); err != nil {
			return err
		}
	}
	return nil
}

func identityQueueDelay(created *gtime.Time) int64 {
	if created == nil {
		return 0
	}
	return max(0, time.Since(created.Time).Milliseconds())
}
