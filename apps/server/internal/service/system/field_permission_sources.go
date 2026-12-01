// Field source registry uses generated DAO models for bounded permission reads and
// registers the services' data-scope checks that run before those reads.
// No writes or business side effects are performed by this registry.
package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	contentschema "vogo/internal/service/content/schema"
)

// 字段守卫在比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess）；会员、CMS、任务中心、Agent 管理
// 由各自的包注册。没有行级数据范围的资源（角色、通知、配置中心等）不注册，按租户内全部记录比对。
func init() {
	fieldpolicy.RegisterRecordAccess("system:user", fieldpolicy.Int64RecordAccess(checkUserDataScopeAccessTx))
	fieldpolicy.RegisterRecordAccess("system:dept", fieldpolicy.Int64RecordAccess(func(ctx context.Context, _ gdb.TX, id int64) error {
		return checkDeptDataScopeAccess(ctx, id)
	}))
	fieldpolicy.RegisterRecordAccess("system:attachment", fieldpolicy.Int64RecordAccess(func(ctx context.Context, tx gdb.TX, id int64) error {
		return Attachment().authorizeAttachmentTx(ctx, tx, bizctx.TenantID(ctx), id)
	}))
}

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
		query = dao.AdminNotice.Ctx(ctx).TX(tx)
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
		query = dao.TenantMemberNotice.Ctx(ctx).TX(tx)
	case "member:login-log":
		query = dao.TenantMemberLoginLog.Ctx(ctx).TX(tx)
	case "member:points-log":
		query = dao.TenantMemberPointsLog.Ctx(ctx).TX(tx)
	case "member:balance-log":
		query = dao.TenantMemberBalanceLog.Ctx(ctx).TX(tx)
	case "member:checkin":
		query = dao.TenantMemberCheckin.Ctx(ctx).TX(tx)
	case "cms:article":
		query = dao.CmsArticle.Ctx(ctx).TX(tx).Where("type", contentschema.ArticleType)
	case "cms:doc":
		query = dao.CmsArticle.Ctx(ctx).TX(tx).Where("type", contentschema.DocumentType)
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
	case "monitor:oper-log":
		query = dao.SysLog.Ctx(ctx).TX(tx)
	case "monitor:login-log":
		query = dao.SysLoginLog.Ctx(ctx).TX(tx)
	case "monitor:server":
		query = dbmodel.PublicTX(ctx, tx, dao.MonitorHostSample)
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
	case "sms:variable":
		query = dao.SmsVariable.Ctx(ctx).TX(tx)
	case "sms:log":
		query = dao.SmsSendLog.Ctx(ctx).TX(tx)
	case "platform:audit":
		query = dbmodel.PublicTX(ctx, tx, dao.PlatformAuditLog)
	case "dev:gen":
		query = dao.GenCodes.Ctx(ctx).TX(tx)
	case "tenant":
		query = dbmodel.PublicTX(ctx, tx, dao.Tenant)
	case "tenant:backup":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantBackupRecord)
	case "tenant:contract":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantContract)
	case "tenant:invoice":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantInvoice)
	case "tenant:order":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantOrder)
	case "tenant:package":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantPackage)
	case "tenant:payment":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantPayment)
	case "tenant:reconcile":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantPaymentReconcile)
	case "tenant:refund":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantRefund)
	case "tenant:renew-record":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantRenewalRecord)
	case "tenant:quota":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantQuota)
	case "tenant:subscription":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantSubscription)
	case "tenant:package-sync":
		query = dbmodel.PublicTX(ctx, tx, dao.TenantPackageSyncRecord)
	default:
		return nil
	}
	info, _ := fieldpolicy.ResourceFor(resource)
	if info.HasTenant && info.Schema != "public" {
		query = query.Where("tenant_id", bizctx.TenantID(ctx))
	}
	return query
}
