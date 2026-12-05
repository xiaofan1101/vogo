package agentmanager

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	recycleservice "vogo/internal/service/system/recycle"
)

func init() {
	recycleservice.RegisterDeletedRestoreHook("agent_configuration", restoreAgentConfigurationTx)
}

func restoreAgentConfigurationTx(ctx context.Context, tx gdb.TX, record gdb.Record) error {
	var row entity.AgentConfiguration
	if err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: tenantIDFromContext(ctx), Id: record["id"].Int64()}).Fields("id,runtime_environment_id,settings,agent_type").Scan(&row); err != nil {
		return err
	}
	settings, err := jsonObject(row.Settings)
	if err != nil {
		return adminInputError("agent.deleted_configuration_invalid")
	}
	_, authorityID, _, err := splitEnrollmentSettings(settings)
	if err != nil {
		return adminInputError("agent.deleted_certificate_invalid")
	}
	if authorityID > 0 {
		authority, err := dao.AgentCertificateAuthority.Ctx(ctx).TX(tx).Where(do.AgentCertificateAuthority{TenantId: tenantIDFromContext(ctx), Id: authorityID, RuntimeEnvironmentId: row.RuntimeEnvironmentId, Status: "enabled"}).Fields("id").LockUpdate().One()
		if err != nil {
			return err
		}
		if authority.IsEmpty() {
			return adminBusinessError("agent.deleted_ca_unavailable")
		}
	}
	if _, err := parseStoredSecretSettings(settings); err != nil {
		return adminInputError("agent.deleted_key_invalid")
	}
	// Revoke any outstanding tickets before restoring a configuration so
	// restoration cannot reactivate previously issued enrollment credentials.
	if _, err := dao.AgentEnrollmentTicket.Ctx(ctx).TX(tx).
		Where(do.AgentEnrollmentTicket{TenantId: tenantIDFromContext(ctx), ConfigurationId: row.Id, Status: "issued"}).
		Data(do.AgentEnrollmentTicket{Status: "revoked", UpdatedBy: userIDFromContext(ctx)}).Update(); err != nil {
		return err
	}
	_, err = dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: tenantIDFromContext(ctx), Id: row.Id}).WhereNotNull("deleted_at").Data(do.AgentConfiguration{Revision: gdb.Raw("revision + 1"), TrustedExecution: false}).Update()
	return err
}
