package service

import (
	"context"
	"encoding/json"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility"
)

var memberAuthSecurityTables = map[string]bool{
	"tenant_member_oauth_provider": true, "tenant_member_identity": true, "tenant_member_oauth_flow": true,
	"tenant_member_identity_event": true, "tenant_member_oauth_revoke_task": true, "tenant_member_qr_session": true,
	"tenant_member_phone_identity": true, "tenant_member_sms_config": true, "tenant_member_sms_challenge": true,
	"tenant_member_sms_budget": true, "tenant_member_operation_grant": true,
}

// Business backup restore never rolls credential state backward or copies it to another tenant.
// Existing credentials stay current; a fresh tenant must provision and verify its own credentials.
func prepareMemberAuthRestore(tables map[string]json.RawMessage) error {
	for table := range memberAuthSecurityTables {
		delete(tables, table)
	}
	if raw, ok := tables["auth_session_version"]; ok {
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if stringFromJSON(row["principal_type"]) == sessionPrincipalMember {
				row["version"] = utility.GenID()
			}
		}
		encoded, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables["auth_session_version"] = encoded
	}
	return nil
}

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
