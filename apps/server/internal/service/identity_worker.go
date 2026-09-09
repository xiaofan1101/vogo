package service

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"sync"
	"time"
	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/safelog"
	"vogo/utility"
)

var identityStart sync.Once

func (s *sIdentitySource) Start(ctx context.Context) {
	identityStart.Do(func() {
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			cursor := ""
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
				var tenants []string
				err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
					rows, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").WhereGT("id", cursor).Where(do.Tenant{Status: 1}).Order("id").Limit(20).Array()
					for _, r := range rows {
						tenants = append(tenants, r.String())
					}
					return err
				})
				if err != nil {
					g.Log().Warningf(ctx, "身份源租户调度失败 error=%s", safelog.DiagnosticError(err))
					continue
				}
				if len(tenants) == 0 {
					cursor = ""
					continue
				}
				cursor = tenants[len(tenants)-1]
				for _, tenant := range tenants {
					child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), 2*time.Minute)
					err = s.processIdentitySync(child)
					cancel()
					if err != nil {
						g.Log().Warningf(ctx, "身份源同步失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
					}
				}
			}
		}()
	})
}
func (s *sIdentitySource) processIdentitySync(ctx context.Context) error {
	tenant := bizctx.TenantID(ctx)
	var run entity.AdminIdentitySyncRun
	var source entity.AdminIdentitySource
	var cfg directory.Config
	err := Tenant().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := cleanupIdentityHistoryTx(ctx, tx, tenant); err != nil {
			return err
		}
		// Expired leases become failed. An interrupted directory read is never a complete snapshot.
		if _, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "running"}).WhereLT("lease_until", gtime.Now()).Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "目录读取中断，请重新预览", FinishedAt: gtime.Now(), Snapshot: gjson.New(map[string]any{})}).Update(); err != nil {
			return err
		}
		var due entity.AdminIdentitySource
		if err := identityOptional(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Status: 1}).WhereNotIn("kind", []string{"oauth2", "oidc", "saml"}).Where("next_sync_at IS NULL OR next_sync_at<=NOW()").Fields("id,tenant_id,kind,version,sync_interval,stale_seconds").Order("next_sync_at,id").Limit(1).LockUpdateSkipLocked().Scan(&due)); err != nil {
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
			if err = identityOne(dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: due.Id}).Data(do.AdminIdentitySource{NextSyncAt: gtime.New(time.Now().Add(time.Duration(interval) * time.Second))}).Update()); err != nil {
				return err
			}
		}
		if err := identityOptional(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Status: "queued"}).Fields("id,tenant_id,source_id,source_version,mode").Order("id").Limit(1).LockUpdateSkipLocked().Scan(&run)); err != nil {
			return err
		}
		if run.Id == 0 {
			return nil
		}
		var err error
		source, err = sourceTx(ctx, tx, run.SourceId, false)
		if err != nil {
			return err
		}
		cfg, err = sourceConfig(ctx, source)
		if err != nil {
			return err
		}
		return identityOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "queued"}).Data(do.AdminIdentitySyncRun{Status: "running", LeaseUntil: gtime.New(time.Now().Add(3 * time.Minute))}).Update())
	})
	if err != nil || run.Id == 0 {
		return err
	}
	provider, readErr := directory.New(cfg)
	var snap directory.Snapshot
	if readErr == nil {
		snap, readErr = provider.Snapshot(ctx)
	}
	if readErr == nil {
		readErr = snap.Validate()
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	err = Tenant().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error {
		current, err := sourceTx(ctx, tx, source.Id, true)
		if err != nil {
			return err
		}
		if current.Version != run.SourceVersion {
			readErr = identityError("配置已变化，请重新预览")
		}
		if readErr != nil {
			if _, err = dao.AdminIdentitySource.Ctx(ctx).TX(tx).Where(do.AdminIdentitySource{TenantId: tenant, Id: source.Id}).Data(do.AdminIdentitySource{LastError: "目录读取失败，请检查连接、应用权限或配置版本"}).Update(); err != nil {
				return err
			}
			return identityOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Data(do.AdminIdentitySyncRun{Status: "failed", ErrorMessage: "目录读取失败，请检查连接、应用权限或配置版本", FinishedAt: gtime.Now()}).Update())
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
		encrypted, err := identityJSON(ctx, tenant, run.Id, identitySnapshotPurpose, snap)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err = identityOne(dao.AdminIdentitySyncItem.Ctx(ctx).TX(tx).Data(do.AdminIdentitySyncItem{Id: utility.GenID(), TenantId: tenant, RunId: run.Id, ObjectType: item.ObjectType, ExternalId: item.ExternalId, Name: item.Name, Action: item.Action, Reason: item.Reason}).Insert()); err != nil {
				return err
			}
		}
		return identityOne(dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "running"}).Data(do.AdminIdentitySyncRun{Status: "ready", Snapshot: encrypted, Summary: gjson.New(map[string]any{"users": len(snap.Users), "departments": len(snap.Departments), "revoked": revoked, "activeBefore": active}), FinishedAt: gtime.Now()}).Update())
	})
	if err != nil {
		return err
	}
	if readErr == nil && run.Mode == "scheduled" {
		applyErr := Tenant().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error { return applyIdentityRunTx(ctx, tx, run.Id, true) })
		if applyErr != nil {
			return Tenant().WithTenantContext(finish, tenant, func(ctx context.Context, tx gdb.TX) error {
				_, err := dao.AdminIdentitySyncRun.Ctx(ctx).TX(tx).Where(do.AdminIdentitySyncRun{TenantId: tenant, Id: run.Id, Status: "ready"}).Data(do.AdminIdentitySyncRun{ErrorMessage: "自动应用未完成，请检查变更预览后人工确认"}).Update()
				return err
			})
		}
	}
	return nil
}

// Bounded maintenance: short-lived login challenges and encrypted previews are not retained indefinitely.
func cleanupIdentityHistoryTx(ctx context.Context, tx gdb.TX, tenant string) error {
	tickets, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: tenant}).WhereLT("expires_at", gtime.Now()).Fields("id").Order("expires_at,id").Limit(200).Array()
	if err != nil {
		return err
	}
	if len(tickets) > 0 {
		if _, err = dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: tenant}).WhereIn("id", tickets).Delete(); err != nil {
			return err
		}
	}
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
