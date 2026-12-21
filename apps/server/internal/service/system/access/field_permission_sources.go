// Field source registry uses generated DAO models for bounded permission reads and
// registers the services' data-scope checks that run before those reads.
// No writes or business side effects are performed by this registry.
package access

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/pgmodel"
)

func fieldRecordModel(ctx context.Context, tx gdb.TX, resource string) *gdb.Model {
	var query *gdb.Model
	switch resource {
	case "system:user":
		query = dao.AdminUser.Ctx(ctx).TX(tx)
	case "system:role":
		query = dao.AdminRole.Ctx(ctx).TX(tx)
	case "system:menu":
		query = dao.AdminMenu.Ctx(ctx).TX(tx)
	case "system:dept":
		query = dao.AdminDept.Ctx(ctx).TX(tx)
	case "system:post":
		query = dao.AdminPost.Ctx(ctx).TX(tx)
	case "system:notice":
		query = dao.AdminNotice.Ctx(ctx).TX(tx).Where("source_kind", "announcement")
	case "system:dict-type":
		query = dao.SysDictType.Ctx(ctx).TX(tx)
	case "system:dict-data":
		query = dao.SysDictData.Ctx(ctx).TX(tx)
	case "system:attachment":
		query = dao.SysAttachment.Ctx(ctx).TX(tx)
	case "system:export-task":
		query = dao.SysExportTask.Ctx(ctx).TX(tx)
	case "system:cron":
		query = dao.SysCron.Ctx(ctx).TX(tx)
	case "system:cron-log":
		query = dao.SysCronLog.Ctx(ctx).TX(tx)
	case "member:tenant-member":
		query = dao.TenantMember.Ctx(ctx).TX(tx)
	case "member:group":
		query = dao.TenantMemberGroup.Ctx(ctx).TX(tx)
	case "member:menu":
		query = dao.TenantMemberMenu.Ctx(ctx).TX(tx)
	case "member:level":
		query = dao.TenantMemberLevel.Ctx(ctx).TX(tx)
	case "member:notice":
		query = dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where("source_kind", "announcement")
	case "member:login-log":
		query = dao.TenantMemberLoginLog.Ctx(ctx).TX(tx)
	case "member:points-log":
		query = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx)
	case "member:balance-log":
		query = dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx)
	case "member:checkin":
		query = dao.TenantMemberCheckin.Ctx(ctx).TX(tx)
	case "cms:article":
		query = dao.CmsArticle.Ctx(ctx).TX(tx).Where("type", consts.CmsArticleType)
	case "cms:doc":
		query = dao.CmsArticle.Ctx(ctx).TX(tx).Where("type", consts.CmsDocumentType)
	case "cms:doc-category":
		query = dao.CmsCategory.Ctx(ctx).TX(tx)
	case "config-center:app":
		query = dao.ConfigApp.Ctx(ctx).TX(tx)
	case "config-center:environment":
		query = dao.ConfigEnvironment.Ctx(ctx).TX(tx)
	case "config-center:cluster":
		query = dao.ConfigCluster.Ctx(ctx).TX(tx)
	case "config-center:namespace":
		query = dao.ConfigNamespace.Ctx(ctx).TX(tx)
	case "config-center:link":
		query = dao.ConfigNamespaceLink.Ctx(ctx).TX(tx)
	case "config-center:item":
		query = dao.ConfigItem.Ctx(ctx).TX(tx)
	case "config-center:release":
		query = dao.ConfigRelease.Ctx(ctx).TX(tx)
	case "config-center:instance":
		query = dao.ConfigInstance.Ctx(ctx).TX(tx)
	case "agent-manager:environment":
		query = dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx)
	case "agent-manager:configuration":
		query = dao.AgentConfiguration.Ctx(ctx).TX(tx)
	case "agent-manager:enrollment":
		query = dao.AgentEnrollmentTicket.Ctx(ctx).TX(tx)
	case "agent-manager:node":
		query = dao.AgentNode.Ctx(ctx).TX(tx)
	case "agent-manager:ca":
		query = dao.AgentCertificateAuthority.Ctx(ctx).TX(tx)
	case "agent-manager:certificate":
		query = dao.AgentNodeCertificate.Ctx(ctx).TX(tx)
	case "agent-manager:diagnostic":
		query = dao.AgentDiagnosticSample.Ctx(ctx).TX(tx)
	case "job-center:job":
		query = dao.JobDefinition.Ctx(ctx).TX(tx)
	case "job-center:execution":
		query = dao.JobExecution.Ctx(ctx).TX(tx)
	case "job-center:shard":
		query = dao.JobExecutionShard.Ctx(ctx).TX(tx)
	case "job-center:attempt":
		query = dao.JobExecutionAttempt.Ctx(ctx).TX(tx)
	case "job-center:log":
		query = dao.JobLogChunk.Ctx(ctx).TX(tx)
	case "job-center:alert":
		query = dao.JobAlertRule.Ctx(ctx).TX(tx)
	case "job-center:alert-event":
		query = dao.JobAlertEvent.Ctx(ctx).TX(tx)
	case "security:oper-log":
		query = dao.SysLog.Ctx(ctx).TX(tx)
	case "security:login-log":
		query = dao.SysLoginLog.Ctx(ctx).TX(tx)
	case "monitor:server":
		query = pgmodel.PublicTX(ctx, tx, dao.MonitorHostSample)
	case "monitor:request":
		query = dao.MonitorRequestBucket.Ctx(ctx).TX(tx)
	case "monitor:alert-rule":
		query = dao.MonitorAlertRule.Ctx(ctx).TX(tx)
	case "monitor:alert-incident":
		query = dao.MonitorAlertIncident.Ctx(ctx).TX(tx)
	case "monitor:alert-delivery":
		query = dao.MonitorAlertDelivery.Ctx(ctx).TX(tx)
	case "sms:template":
		query = dao.SmsTemplate.Ctx(ctx).TX(tx)
	case "sms:log":
		query = dao.SmsSendLog.Ctx(ctx).TX(tx)
	case "dev:gen":
		query = dao.GenCodes.Ctx(ctx).TX(tx)
	case "tenant":
		query = pgmodel.PublicTX(ctx, tx, dao.Tenant)
	case "tenant:backup":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantBackupRecord)
	case "tenant:contract":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantContract)
	case "tenant:invoice":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantInvoice)
	case "tenant:order":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantOrder)
	case "tenant:package":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantPackage)
	case "tenant:payment":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantPayment)
	case "tenant:refund":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantRefund)
	case "tenant:renew-record":
		query = pgmodel.PublicTX(ctx, tx, dao.TenantRenewalRecord)
	default:
		return nil
	}
	info, _ := fieldpolicy.ResourceFor(resource)
	if info.HasTenant && info.Schema != "public" {
		query = query.Where("tenant_id", bizctx.TenantID(ctx))
	}
	return query
}
