package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func (s *MemberAuthService) Health(ctx context.Context) (*model.MemberAuthHealth, error) {
	if err := memberAuthPermission(ctx, "member:oauth-provider:list", false); err != nil {
		return nil, err
	}
	out := &model.MemberAuthHealth{FailedRevocations: []model.MemberRevokeItem{}}
	err := withMemberAuthTenant(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var rows []entity.TenantMemberOauthRevokeTask
		if err := dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: bizctx.TenantID(ctx), Status: "failed"}).Fields("id,attempts,last_error_code").Order("next_attempt_at,id").Limit(20).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			out.FailedRevocations = append(out.FailedRevocations, model.MemberRevokeItem{ID: row.Id, Attempts: row.Attempts, ErrorCode: row.LastErrorCode, Error: memberRevokeErrorText(ctx, row.LastErrorCode)})
		}
		return nil
	})
	return out, err
}
func (s *MemberAuthService) RetryRevoke(ctx context.Context, id int64) error {
	if err := memberAuthPermission(ctx, "member:oauth-provider:manage", false); err != nil {
		return err
	}
	tenant := bizctx.TenantID(ctx)
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.RequireOne(dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: tenant, Id: id, Status: "failed"}).Data(do.TenantMemberOauthRevokeTask{Status: "pending", Attempts: 0, NextAttemptAt: gtime.Now()}).Update()); err != nil {
			return err
		}
		return memberAuthAuditTx(ctx, tx, tenant, 0, 0, "apple", "revoke_retry", "scheduled")
	})
}
