package system

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/tenancy"
	"vogo/utility"
)

var identityStart sync.Once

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
		if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "running"}).WhereLT("lease_until", gtime.Now()).Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "目录读取中断，请重新预览", FinishedAt: gtime.Now(), Snapshot: gjson.New(map[string]any{})}).Update(); err != nil {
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
			if err = dbmodel.RequireOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: due.Id}).Data(do.AdminIdentitySource{NextSyncAt: gtime.New(time.Now().Add(time.Duration(interval) * time.Second))}).Update()); err != nil {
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
		return dbmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "queued"}).Data(do.AdminIdentitySyncRun{Status: "running", LeaseUntil: gtime.New(time.Now().Add(identityLeaseDuration)), Summary: gjson.New(map[string]any{"queueDelayMs": identityQueueDelay(run.CreatedAt)})}).Update())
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
			return identityError("identity.sync_lease_expired")
		}
		if current.Version != run.SourceVersion {
			readErr = identityError("identity.config_changed_preview")
		}
		if readErr != nil {
			if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{LastError: "目录读取失败，请检查连接、应用权限或配置版本"}).Update(); err != nil {
				return err
			}
			return dbmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Where("lease_until>clock_timestamp()").Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "目录读取失败，请检查连接、应用权限或配置版本", FinishedAt: gtime.Now()}).Update())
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
			if err = dbmodel.RequireOne(dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncItem{Id: utility.GenID(), TenantId: tenant, RunId: run.Id, ObjectType: item.ObjectType, ExternalId: item.ExternalId, Name: item.Name, Action: item.Action, Reason: item.Reason}).Insert()); err != nil {
				return err
			}
		}
		return dbmodel.RequireOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Where("lease_until>clock_timestamp()").Data(do.AdminIdentitySyncRun{Status: "ready", Snapshot: encrypted, Summary: gjson.New(map[string]any{"users": len(snap.Users), "departments": len(snap.Departments), "revoked": revoked, "activeBefore": active, "queueDelayMs": queueDelayMs}), FinishedAt: gtime.Now()}).Update())
	})
	if err != nil {
		return err
	}
	if readErr == nil && run.Mode == "scheduled" {
		applyErr := tenancy.Service().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error { return applyIdentityRunTx(ctx, tx, run.Id, true) })
		if applyErr != nil {
			return tenancy.Service().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error {
				_, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "ready"}).Data(do.AdminIdentitySyncRun{ErrorMessage: "自动应用未完成，请检查变更预览后人工确认"}).Update()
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
		if _, err = dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "ready"}).WhereIn("id", expired).Data(do.AdminIdentitySyncRun{Status: "failed", Snapshot: gjson.New(map[string]any{}), ErrorMessage: "同步预览已过期，请重新生成"}).Update(); err != nil {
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
