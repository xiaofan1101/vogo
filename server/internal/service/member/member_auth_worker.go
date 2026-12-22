package member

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
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

var memberWorkerOnce sync.Once

func init() {
	memberAuthService := NewMemberAuthService()
	cleanupcatalog.Register("member:auth-history", func(ctx context.Context) error {
		var tenants []entity.Tenant
		if err := pgmodel.Public(ctx, dao.Tenant).Fields("id").Order("id").Scan(&tenants); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		var errs []error
		for _, tenant := range tenants {
			errs = append(errs, memberAuthService.cleanupTenantAuth(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant.Id}), tenant.Id))
		}
		return errors.Join(errs...)
	})
}

// cleanupTenantAuth 清理一个租户过期的认证过程记录和审计，再清除删除满保留年数的会员的个人数据。
func (s *MemberAuthService) cleanupTenantAuth(ctx context.Context, tenant string) error {
	if err := s.cleanupAuth(ctx, tenant); err != nil {
		return err
	}
	return s.cleanupExpiredDeletedMembers(ctx, tenant)
}

// StartWorker 每 10 秒取 20 个租户轮流处理（cleanupTenantAuth 加一个到期的 Apple 撤销任务）。删过期历史和清除删除会员的
// 个人数据也在这一轮：没有另外的每天清理（清理目录 cleanupcatalog 只登记、不调度），而删历史每批是按过期时间索引的范围查询加
// LIMIT，没有可删的时候只读索引开头几行。
func (s *MemberAuthService) StartWorker(ctx context.Context) {
	memberWorkerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			cursor := ""
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					// Disabled tenants still need expiry cleanup and already-committed revocations.
					var tenants []entity.Tenant
					err := pgmodel.Public(ctx, dao.Tenant).Fields("id").Where(tenancy.NotInMaintenanceCondition("tenant.id")).WhereGT("id", cursor).Order("id").Limit(20).Scan(&tenants)
					if err != nil {
						g.Log().Warningf(ctx, "会员认证任务租户读取失败 error=%s", safelog.DiagnosticError(err))
						continue
					}
					if len(tenants) == 0 {
						cursor = ""
						continue
					}
					cursor = tenants[len(tenants)-1].Id
					for _, tenant := range tenants {
						child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant.Id}), 25*time.Second)
						// 清除出错也照常做 Apple 撤销：撤销是独立的任务，不能被某个会员持续清除失败挡住。
						cleanupErr := s.cleanupTenantAuth(child, tenant.Id)
						_, revokeErr := s.processRevoke(child, tenant.Id, memberoauth.NewClient().RevokeApple)
						err = errors.Join(cleanupErr, revokeErr)
						cancel()
						if err != nil {
							g.Log().Warningf(ctx, "会员认证后台任务失败 tenant=%s error=%s", tenant.Id, safelog.DiagnosticError(err))
						}
					}
				}
			}
		}()
	})
}

type memberRevokeSender func(context.Context, memberoauth.Config, string) error

func (s *MemberAuthService) processRevoke(ctx context.Context, tenant string, send memberRevokeSender) (bool, error) {
	var row entity.TenantMemberOauthRevokeTask
	var payload memberRevokePayload
	var invalidCredentials bool
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// A crashed revocation is safe to retry: Apple's endpoint explicitly defines repeat revocations as success.
		if _, err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Status: "running"}).WhereLT("lease_until", gtime.Now()).Data(do.TenantMemberOauthRevokeTask{Status: "pending"}).Update(); err != nil {
			return err
		}
		err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Status: "pending"}).WhereLTE("next_attempt_at", gtime.Now()).Order("next_attempt_at,id").Limit(1).LockUpdate().Scan(&row)
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 {
			return nil
		}
		if row.GrantId > 0 {
			var grant entity.PlatformMemberOauthGrant
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: row.GrantId}).Fields("id,status,generation,active_reference_count").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if grant.Id == 0 || grant.Generation != row.Generation || grant.Status != "revoking" || grant.ActiveReferenceCount != 0 {
				err := pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Id: row.Id, Status: "pending"}).Data(do.TenantMemberOauthRevokeTask{Status: "done", CredentialCipher: "", LastErrorCode: "obsolete_generation"}).Update())
				row.Id = 0
				return err
			}
		}
		if err := memberOpen(ctx, tenant, row.Id, "revoke", row.CredentialCipher, &payload); err != nil || payload.Config.Provider != "apple" || payload.Token == "" {
			// A damaged task must remain reviewable without starving later revocations.
			invalidCredentials = true
			return pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Id: row.Id, Status: "pending"}).Data(do.TenantMemberOauthRevokeTask{Status: "failed", LastErrorCode: "credential_unavailable"}).Update())
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Id: row.Id, Status: "pending"}).Data(do.TenantMemberOauthRevokeTask{Status: "running", Attempts: row.Attempts + 1, LeaseUntil: memberSafeExpiry(time.Now(), 60)}).Update())
	})
	if err != nil || row.Id == 0 {
		return row.Id > 0, err
	}
	if invalidCredentials {
		return true, nil
	}
	sendErr := send(ctx, payload.Config, payload.Token)
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		data := do.TenantMemberOauthRevokeTask{Status: "done", CredentialCipher: "", LastErrorCode: ""}
		if sendErr != nil {
			data.Status = "pending"
			data.CredentialCipher = row.CredentialCipher
			data.LastErrorCode = "upstream_revoke_failed"
			data.NextAttemptAt = memberSafeExpiry(time.Now(), min(3600, 30*(1<<min(row.Attempts, 7))))
			if row.Attempts+1 >= 8 {
				data.Status = "failed"
			}
		}
		if err := pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Id: row.Id, Status: "running", Attempts: row.Attempts + 1}).Data(data).Update()); err != nil {
			return err
		}
		if sendErr == nil && row.GrantId > 0 {
			return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: row.GrantId, Status: "revoking", Generation: row.Generation, ActiveReferenceCount: 0}).Data(memberRevokedGrantData(row.GrantId)).Update())
		}
		return nil
	})
	return true, err
}

func (s *MemberAuthService) cleanupAuth(ctx context.Context, tenant string) error {
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		now := gtime.Now()
		flows, err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant}).WhereLT("expires_at", now).WhereNotIn("status", []string{"completed", "expired", "failed"}).Fields("id").Order("expires_at,id").Limit(100).Array()
		if err != nil {
			return err
		}
		if len(flows) > 0 {
			if _, err := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant}).WhereIn("id", flows).Data(do.TenantMemberOauthFlow{Status: "expired", PrivateCipher: "", ResultHash: ""}).Update(); err != nil {
				return err
			}
		}
		codes, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant}).WhereLT("expires_at", now).WhereIn("status", []string{"active", "verified", "failed"}).Fields("id").Order("expires_at,id").Limit(100).Array()
		if err != nil {
			return err
		}
		if len(codes) > 0 {
			if _, err := dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsChallenge{TenantId: tenant}).WhereIn("id", codes).Data(do.TenantMemberSmsChallenge{Status: "expired", CodeMac: "", PhoneCipher: "", OperationHash: ""}).Update(); err != nil {
				return err
			}
		}
		qrs, err := dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: tenant}).WhereLT("expires_at", now).WhereIn("status", []string{"pending", "approved", "registering"}).Fields("id").Order("expires_at,id").Limit(100).Array()
		if err != nil {
			return err
		}
		if len(qrs) > 0 {
			if _, err := dao.TenantMemberQrSession.Ctx(ctx).TX(tx).Where(do.TenantMemberQrSession{TenantId: tenant}).WhereIn("id", qrs).Data(do.TenantMemberQrSession{Status: "expired"}).Update(); err != nil {
				return err
			}
		}
		// Retain consumed challenge metadata for one day, audit events for 180
		// days. Failure revocations keep encrypted material for operator retry.
		dayAgo := gtime.New(time.Now().Add(-24 * time.Hour))
		for _, q := range []*gdb.Model{
			dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx), dao.TenantMemberQrSession.Ctx(ctx).TX(tx),
			dao.TenantMemberSmsChallenge.Ctx(ctx).TX(tx),
			dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx),
		} {
			q = q.Where("tenant_id", tenant).WhereLT("expires_at", dayAgo)
			ids, err := q.Clone().Fields("id").Order("expires_at,id").Limit(100).Array()
			if err != nil {
				return err
			}
			if len(ids) > 0 {
				if _, err = q.WhereIn("id", ids).Delete(); err != nil {
					return err
				}
			}
		}
		// 同一身份再次撤销时原记录只推进 event_at。创建时间和最新撤销时间都满 180 天才能清理。
		cutoff := now.Add(-180 * 24 * time.Hour)
		audit := dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentityEvent{TenantId: tenant}).
			WhereNot("action", "deleted_watermark").WhereLT("created_at", cutoff).
			Where("(action <> ? OR event_at < ?)", "consent_watermark", cutoff)
		ids, err := audit.Clone().Fields("id").Order("created_at,id").Limit(100).Array()
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err = audit.WhereIn("id", ids).Delete(); err != nil {
				return err
			}
		}
		done := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Status: "done"}).WhereLT("next_attempt_at", gtime.New(time.Now().Add(-30*24*time.Hour)))
		ids, err = done.Clone().Fields("id").Order("next_attempt_at,id").Limit(100).Array()
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err = done.WhereIn("id", ids).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}
