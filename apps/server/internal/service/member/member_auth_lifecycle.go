package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func memberDeleteCredentialsTx(ctx context.Context, tx gdb.TX, tenant string, memberID int64) error {
	var identities []entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: memberID, Status: "active"}).Fields(memberIdentityFields).Order("id").LockUpdate().Scan(&identities); err != nil {
		return err
	}
	for _, identity := range identities {
		p, err := memberProviderTx(ctx, tx, tenant, identity.LastProviderId, false, true)
		if err != nil {
			return err
		}
		if err = memberRevokeIdentityTx(ctx, tx, tenant, identity, p, "member_deleted"); err != nil {
			return err
		}
	}
	result, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: memberID, Status: "active"}).Data(do.TenantMemberPhoneIdentity{Status: "member_deleted", SecurityVersion: gdb.Raw("security_version+1"), PhoneCipher: ""}).Update()
	if err != nil {
		return err
	}
	if _, err = result.RowsAffected(); err != nil {
		return err
	}
	_, err = dao.TenantMemberOperationGrant.Ctx(ctx).TX(tx).Where(do.TenantMemberOperationGrant{TenantId: tenant, MemberId: memberID}).WhereNull("consumed_at").Data(do.TenantMemberOperationGrant{ConsumedAt: gtime.Now()}).Update()
	return err
}
