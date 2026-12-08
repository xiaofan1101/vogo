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

func memberAuthOrphansTx(ctx context.Context, tx gdb.TX, tenant string) (int, error) {
	total := 0
	for _, q := range []*gdb.Model{dao.TenantMemberIdentity.Ctx(ctx).TX(tx), dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx)} {
		// 删除的会员保留登录方式（保留期内可以恢复），只有会员行已不存在的在用登录方式才是异常关联。
		count, err := q.Unscoped().As("i").LeftJoin(dao.TenantMember.Table()+" m", "m.tenant_id=i.tenant_id AND m.id=i.member_id").Where("i.tenant_id", tenant).Where("i.status", "active").WhereNull("m.id").Count()
		if err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}
func (s *sMemberAuth) Health(ctx context.Context) (*model.MemberAuthHealth, error) {
	if err := memberAuthPermission(ctx, "member:oauth-provider:list", false); err != nil {
		return nil, err
	}
	out := &model.MemberAuthHealth{FailedRevocations: []model.MemberRevokeItem{}}
	err := withMemberAuthTenant(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		out.OrphanCredentials, err = memberAuthOrphansTx(ctx, tx, bizctx.TenantID(ctx))
		if err != nil {
			return err
		}
		var rows []entity.TenantMemberOauthRevokeTask
		if err = dao.TenantMemberOauthRevokeTask.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthRevokeTask{TenantId: bizctx.TenantID(ctx), Status: "failed"}).Fields("id,attempts,last_error_code").Order("next_attempt_at,id").Limit(20).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			out.FailedRevocations = append(out.FailedRevocations, model.MemberRevokeItem{ID: row.Id, Attempts: row.Attempts, ErrorCode: row.LastErrorCode, Error: memberRevokeErrorText(ctx, row.LastErrorCode)})
		}
		return nil
	})
	return out, err
}
func (s *sMemberAuth) RetryRevoke(ctx context.Context, id int64) error {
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
