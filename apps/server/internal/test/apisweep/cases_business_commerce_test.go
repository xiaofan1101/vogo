package apisweep

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/service/system/exporttask"
	tenantservice "vogo/internal/service/tenant"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/utility/snowflake"
)

// ---- 平台商务、续费、平台租户 ----

// bizTestPackageID 是测试租户的套餐：建单、新建临时租户都用它。
func bizTestPackageID(c *caseCtx) string {
	res := c.call("GET /admin/subscription/overview", c.env().tenant, request{})
	return bizText(bizDataOf(res)["packageId"])
}

// bizNewPlatformOrder 用平台建单接口给测试租户建一笔待支付订单，返回订单编号。
func bizNewPlatformOrder(c *caseCtx) string {
	res := c.call("POST /admin/platform/commerce/order/create", c.env().platform, request{body: map[string]any{
		"tenantId": testTenant, "packageId": bizTestPackageID(c), "months": bizRenewalMonths,
		"unitAmountCents": bizOrderUnitCents, "currency": "CNY", "subject": "接口巡检订单",
	}})
	return bizText(bizDataOf(res)["id"])
}

// bizPayBody 是线下收款确认的请求体：同一渠道的凭证号只能登记一次，每次拼上序号。
func bizPayBody(orderID string) map[string]any {
	return map[string]any{"orderId": orderID, "provider": "offline", "voucherNo": fmt.Sprintf("APISWEEP-%d", bizSeq()),
		"remark": "接口巡检收款"}
}

// bizPaidPlatformOrder 建一笔订单并确认收款，返回订单编号：退款、开票只接受已支付的订单。
func bizPaidPlatformOrder(c *caseCtx) string {
	id := bizNewPlatformOrder(c)
	c.call("POST /admin/platform/commerce/order/pay", c.env().platform, request{body: bizPayBody(id)})
	return id
}

// bizPendingRenewalID 返回测试租户待支付的续费申请，没有时返回空字符串（同一租户同时只能有一笔）。
func bizPendingRenewalID(c *caseCtx) string {
	res := c.call("GET /admin/subscription/overview", c.env().tenant, request{})
	pending, _ := bizDataOf(res)["pendingRenewal"].(map[string]any)
	return bizText(pending["id"])
}

// bizNewTempTenant 新建一个临时租户（带管理员账号），返回租户编号：重置管理员密码、删除前归档都在它身上做，
// 不动巡检自己登录的两个租户。
func bizNewTempTenant(c *caseCtx) string {
	res := c.call("POST /admin/platform/tenant/create", c.env().platform, request{body: map[string]any{
		"name": fmt.Sprintf("接口巡检临时租户%d", bizSeq()), "contactName": "接口巡检", "packageId": bizTestPackageID(c),
		"expireAt": time.Now().AddDate(1, 0, 0).UTC().Format(time.RFC3339), "graceDays": bizTenantGraceDays,
		"status": bizStatusEnabled,
	}})
	return bizText(bizDataOf(res)["id"])
}

// bizTenantQuotaUsers 是巡检新增租户时一起设置的用户数配额。
const bizTenantQuotaUsers = 20

// bizFailedProvision 在测试库里放一个创建失败的租户，返回租户号：重试、取消要一个已经失败的租户，接口造不出确定的失败。
// 重试过的在后台阶段由后台任务建好。
func bizFailedProvision(c *caseCtx) string {
	return c.value(`INSERT INTO public.tenant_provision (tenant_id, name, package_id, contact_name, expire_at, admin_user_id,
		admin_password_hash, state, error) VALUES ($1, $1, $2, '接口巡检', NOW() + INTERVAL '1 year', $3, 'apisweep', 'failed',
		'tenant.domain_taken') RETURNING tenant_id`, fmt.Sprintf("apisweep_p%d", bizSeq()), bizTestPackageID(c), snowflake.GenID())
}

// bizUnusedPackage 在测试库里放一个没有租户、没有订单的套餐，返回编号：删除套餐要一个删得掉的套餐。自动填法挑的套餐
// 可能被别的连库测试留下的租户用着（全量跑时各包共用一个库），删不掉。
func bizUnusedPackage(c *caseCtx) string {
	id := fmt.Sprintf("apisweep_pkg%d", bizSeq())
	return c.value(`INSERT INTO public.tenant_package (id, name, code, menu_ids, status, sort, version, monthly_price_cents,
		allow_custom_brand) VALUES ($1, $1, $1, '[]', 1, 0, 1, 0, false) RETURNING id`, id)
}

// bizNewTenantAdmin 在测试租户里新建一个带管理员角色的员工，返回编号（从测试库读，理由见 bizNewUserWithoutEmail）。
func bizNewTenantAdmin(c *caseCtx) string {
	username := fmt.Sprintf("apisweep_a%d", bizSeq())
	c.call("POST /admin/user/create", c.env().tenant, request{body: map[string]any{
		"username": username, "password": sweepPassword, "realName": "接口巡检管理员", "status": bizStatusEnabled,
		"roleIds": []any{bizTenantAdminRoleID(c)},
	}})
	return c.value("SELECT id FROM shared.admin_user WHERE tenant_id = $1 AND username = $2", testTenant, username)
}

// bizMaintain 把租户设为维护：备份、归档、恢复、删除都要先设维护。
func bizMaintain(c *caseCtx, tenantID string) {
	c.call("POST /admin/platform/tenant/maintenance", c.env().platform, request{body: map[string]any{"id": tenantID, "maintenance": true}})
}

// bizMaintainedTempTenant 新建一个临时租户并设为维护，返回租户号。
func bizMaintainedTempTenant(c *caseCtx) string {
	tenantID := bizNewTempTenant(c)
	bizMaintain(c, tenantID)
	return tenantID
}

// bizArchiveTenant 给维护中的租户排删除前归档并马上做完（巡检不起后台任务）。不看这一轮的报错：别的用例可能排了注定失败的备份，
// 它们的失败不是这次归档的；归档没做完时，用到它的删除、下载用例会记为没调通。
func bizArchiveTenant(c *caseCtx, tenantID string) {
	c.call("POST /admin/platform/tenant/archive", c.env().platform, request{body: map[string]any{"id": tenantID}})
	_ = tenantbackup.Default().ProcessExports(context.Background())
}

// bizDeleteTargets 是删除用例准备删除的临时租户：归档做完后不解除维护（删除要在这次维护开始后归档做完，删除时维护随租户删掉）。
var bizDeleteTargets sync.Map

// bizEndSweepMaintenance 解除巡检设的维护（巡检只给临时租户设维护），有任务还没做完的租户和准备删除的租户留着。不留下维护中的
// 租户：重新加密扫到维护中的租户会停在它前面，删除历史主密钥就一直报还有密文在用；恢复做完也不再自动解除维护。
// 用例里调别的接口时也会触发那个接口调通后的钩子，所以归档、备份、恢复的钩子都会调到这里。
func bizEndSweepMaintenance() error {
	ctx := context.Background()
	tenants, err := g.DB().GetArray(ctx, "SELECT tenant_id FROM public.tenant_maintenance ORDER BY tenant_id")
	if err != nil {
		return err
	}
	for _, tenantID := range tenants {
		if _, deleting := bizDeleteTargets.Load(tenantID.String()); deleting {
			continue
		}
		if err := tenantbackup.Default().SetManualMaintenance(ctx, tenantID.String(), false); err != nil && !bizTaskInProgress(err) {
			return err
		}
	}
	return nil
}

// bizTaskInProgress 判断报错是不是「租户还有任务没做完，不能解除维护」。
func bizTaskInProgress(err error) bool {
	message, ok := inputerror.Message(err)
	return ok && message.Key == "backup.tenant_task_in_progress"
}

// bizArchivedBackupID 给一个维护中的临时租户做完删除前归档（归档出真实的备份文件），解除维护，返回归档记录的编号：
// 测试数据里的备份都没有真实文件，下载要用这条。
func bizArchivedBackupID(c *caseCtx) string {
	tenantID := bizMaintainedTempTenant(c)
	bizArchiveTenant(c, tenantID)
	res := c.call("GET /admin/platform/backup/list", c.env().platform, request{
		query: bizPageQuery(map[string]any{"tenantId": tenantID, "type": "archive"})})
	if err := bizEndSweepMaintenance(); err != nil {
		g.Log().Warningf(context.Background(), "接口巡检解除维护失败: %v", err)
	}
	return bizFirstField(res, "id")
}

func init() {
	registerAfterSuccess(map[string]func() error{
		"POST /admin/platform/tenant/create": func() error {
			return tenantservice.Default().ProcessProvisions(context.Background())
		},
		// 归档、人工备份只排后台任务：调通后做完，再解除巡检设的维护。不看这一轮的报错（理由见 bizArchiveTenant）。
		"POST /admin/platform/tenant/archive": func() error {
			_ = tenantbackup.Default().ProcessExports(context.Background())
			return bizEndSweepMaintenance()
		},
		"POST /admin/platform/backup/export": func() error {
			_ = tenantbackup.Default().ProcessExports(context.Background())
			return bizEndSweepMaintenance()
		},
	})
	registerCases(map[string]caseFunc{
		// 自动填法给新增租户的配额填了不存在的配额项：换成一项有效的配额覆盖值，后面的续费、改状态用的就是这个新租户。
		// 套餐用测试租户的：自动填法会填巡检刚新建的套餐，新租户用上它以后，后面的删除套餐就删不掉了。
		"POST /admin/platform/tenant/create": writeTenantTenantCase,
		"POST /admin/platform/tenant/update": writeTenantTenantCase,
		// 续费要晚于租户当前的到期时间（已过期的晚于现在）：自动填法填的是现在，读出到期时间再往后续一个月。
		"POST /admin/platform/tenant/renew": func(c *caseCtx, req *request) {
			res := c.call("GET /admin/platform/tenant/detail", c.env().platform, request{query: map[string]any{"id": bizText(req.body["id"])}})
			base := time.Now()
			if expireAt, err := time.Parse(time.RFC3339, bizText(bizDataOf(res)["expireAt"])); err == nil && expireAt.After(base) {
				base = expireAt
			}
			req.body["expireAt"] = base.AddDate(0, 1, 0).Format(time.RFC3339)
		},
		"POST /admin/platform/package/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizUnusedPackage(c)}}
		},
		"POST /admin/platform/tenant/provision/retry": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizFailedProvision(c)}
		},
		"POST /admin/platform/tenant/provision/cancel": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizFailedProvision(c)}
		},
		"POST /admin/platform/commerce/order/pay": func(c *caseCtx, req *request) {
			req.body = bizPayBody(bizNewPlatformOrder(c))
		},
		"POST /admin/platform/commerce/order/batch-close": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []string{bizNewPlatformOrder(c), bizNewPlatformOrder(c)}}
		},
		"POST /admin/platform/commerce/order/close": func(c *caseCtx, req *request) {
			req.body = map[string]any{"orderId": bizNewPlatformOrder(c)}
		},
		"POST /admin/platform/commerce/refund/create": func(c *caseCtx, req *request) {
			req.body = map[string]any{"requestId": bizRequestKey(), "orderId": bizPaidPlatformOrder(c), "amountCents": bizRefundCents,
				"reason": "接口巡检退款"}
		},
		// 发票只能从「已申请」流转到「已开具」（要填发票号）：先给已支付订单申请一张。
		"POST /admin/platform/commerce/invoice/status": func(c *caseCtx, req *request) {
			res := c.call("POST /admin/platform/commerce/invoice/apply", c.env().platform, request{body: map[string]any{
				"orderId": bizPaidPlatformOrder(c), "title": "接口巡检发票抬头", "taxNo": "91110000APISWEEP0X",
			}})
			req.body = map[string]any{"id": bizText(bizDataOf(res)["id"]), "status": "issued",
				"invoiceNo": fmt.Sprintf("INV%d", bizSeq()), "remark": "接口巡检开票"}
		},
		"POST /admin/platform/commerce/contract/create": func(c *caseCtx, req *request) {
			req.body = bizDraftContractBody(c)
		},
		// 合同从草稿提交审核时要有附件或附件地址：先存一份带附件地址的草稿。
		"POST /admin/platform/commerce/contract/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizDraftContract(c), "status": "reviewing", "remark": "接口巡检提交审核"}
		},
		"POST /admin/platform/commerce/contract/batch-review": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []string{bizDraftContract(c), bizDraftContract(c)}}
		},
		// 自动填法会把读到的某个渠道原样存回去，可能把线下收款停掉；这里明确保存成启用、允许手工确认，
		// 后面的收款、退款用例照常可用。
		"POST /admin/platform/commerce/payment/config/update": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"code": "offline", "name": "线下收款确认", "enabled": true, "manualConfirm": true}
		},
		// 同一租户只能有一笔待支付的续费申请：测试数据里已有一笔，先取消再申请。
		"POST /admin/subscription/renew": func(c *caseCtx, req *request) {
			if id := bizPendingRenewalID(c); id != "" {
				c.call("POST /admin/subscription/order/cancel", c.env().tenant, request{body: map[string]any{"orderId": id}})
			}
			req.body = map[string]any{"months": bizRenewalMonths}
		},
		"POST /admin/subscription/order/cancel": func(c *caseCtx, req *request) {
			id := bizPendingRenewalID(c)
			if id == "" {
				res := c.call("POST /admin/subscription/renew", c.env().tenant, request{body: map[string]any{"months": bizRenewalMonths}})
				id = bizText(bizDataOf(res)["orderId"])
			}
			req.body = map[string]any{"orderId": id}
		},
		// 重置测试租户里巡检新建的另一个管理员（不碰巡检自己登录的管理员）。不用临时租户：接口返回的 userId 会被收集进
		// 编号池，删阶段排在后面的角色成员接口会取到它，别的租户的员工在测试租户里查不到。
		"POST /admin/platform/tenant/admin-password/reset": func(c *caseCtx, req *request) {
			req.body = map[string]any{"tenantId": testTenant, "userId": bizNewTenantAdmin(c), "clearIpAllowlist": false}
			sysStepUp(c, req, c.env().platform)
		},
		// 每种填法都删一个刚建、设为维护、归档做完的临时租户（删除要先归档，删除立即执行）：「原样存回」填法也会调它，
		// 不能落到已删除的租户上。
		"POST /admin/platform/tenant/delete": func(c *caseCtx, req *request) {
			tenantID := bizMaintainedTempTenant(c)
			bizDeleteTargets.Store(tenantID, true)
			bizArchiveTenant(c, tenantID)
			req.body = map[string]any{"ids": []any{tenantID}}
		},
		"POST /admin/platform/tenant/archive": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizMaintainedTempTenant(c)}
		},
		// 人工备份要在维护期间做：用一个设为维护的临时租户，不让测试租户进入维护（之后的接口还要写它）。
		"POST /admin/platform/backup/export": func(c *caseCtx, req *request) {
			req.body = map[string]any{"tenantId": bizMaintainedTempTenant(c), "remark": "接口巡检人工备份"}
		},
		// 平台整体维护：先进入，这次调用再解除。不留在平台整体维护里：之后的接口还要写测试租户。
		"POST /admin/platform/tenant/platform-maintenance": func(c *caseCtx, req *request) {
			c.call("POST /admin/platform/tenant/platform-maintenance", c.env().platform, request{body: map[string]any{"maintenance": true}})
			req.body = map[string]any{"maintenance": false}
		},
		// 设为维护、解除维护：先把刚建的临时租户设为维护，这次调用再解除。不让测试租户进入维护（之后的接口还要写它），也不留下
		// 维护中的租户：重新加密扫到维护中的租户会停在它前面，删除历史主密钥就一直报还有密文在用。
		"POST /admin/platform/tenant/maintenance": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizMaintainedTempTenant(c), "maintenance": false}
		},
		"GET /admin/platform/backup/download": func(c *caseCtx, req *request) {
			req.query["id"] = bizArchivedBackupID(c)
		},
		// 恢复后台 worker 做完的人工备份，恢复回原租户（临时租户还在）：先把它设为维护，恢复做完后解除（见 cases_business_restore_test.go）。
		"POST /admin/platform/backup/restore": func(c *caseCtx, req *request) {
			jobs := bizPrepareBackupJobs(c)
			bizMaintain(c, jobs.backupTenantID)
			req.body = map[string]any{"id": jobs.backupID}
		},
		// 从备份恢复会员资料：读阶段的列表、详情用 bizMemberRestoreID 先做完的一个任务，写阶段再发起一个（上一个已经做完，
		// 同一租户同时只能有一个排队或进行中的任务）。
		"GET /admin/platform/backup/member-restore/list": func(c *caseCtx, req *request) {
			req.query["backupId"] = bizPrepareBackupJobs(c).backupID
		},
		"GET /admin/platform/backup/member-restore/detail": func(c *caseCtx, req *request) {
			req.query["id"] = bizMemberRestoreID(c)
		},
		"POST /admin/platform/backup/member-restore/create": func(c *caseCtx, req *request) {
			bizMemberRestoreID(c)
			jobs := bizPrepareBackupJobs(c)
			bizMaintain(c, jobs.backupTenantID)
			req.body = map[string]any{"backupId": jobs.backupID, "scope": "changed"}
		},
	})
}

// ---- 数据导出、人工备份、导出任务（巡检不启动后台任务，用例里自己跑一次） ----

// bizBackupJobResults 是一次跑完的备份类后台任务：本租户的全量数据导出、一个临时租户的人工备份。
type bizBackupJobResults struct {
	dataExportID   string
	backupID       string
	backupTenantID string
}

// bizBackupJobs 只做一次：备份和数据导出的后台 worker 在一个进程里只能启动一次（sync.Once），所以两件事一起排队、
// 一起跑完，结果给数据导出下载和备份恢复用。
var bizBackupJobs struct {
	once    sync.Once
	results bizBackupJobResults
}

// bizPrepareBackupJobs 排队一个数据导出和一个人工备份，临时启动后台 worker 把它们做完再停掉 worker。读阶段里没有别的排队
// 任务（测试数据不造 queued），worker 只会领到这两条。
func bizPrepareBackupJobs(c *caseCtx) bizBackupJobResults {
	bizBackupJobs.once.Do(func() {
		res := c.call("POST /admin/data-export/create", c.env().tenant, request{})
		bizBackupJobs.results.dataExportID = bizText(bizDataOf(res)["id"])
		// 人工备份要在维护期间做：备份做完后解除维护，恢复的用例各自再设。
		bizBackupJobs.results.backupTenantID = bizMaintainedTempTenant(c)
		res = c.call("POST /admin/platform/backup/export", c.env().platform, request{body: map[string]any{
			"tenantId": bizBackupJobs.results.backupTenantID, "remark": "接口巡检人工备份"}})
		bizBackupJobs.results.backupID = bizText(bizDataOf(res)["id"])
		bizRunBackupWorkers(c, bizBackupJobs.results.dataExportID, bizBackupJobs.results.backupID)
		if err := bizEndSweepMaintenance(); err != nil {
			g.Log().Warningf(context.Background(), "接口巡检解除维护失败: %v", err)
		}
	})
	return bizBackupJobs.results
}

// bizMemberRestore 只做一次：把备份的临时租户设为维护，发起一个「资料和现在不同的全部会员」的会员资料恢复，直接把它做完，再解除维护。
var bizMemberRestore struct {
	once sync.Once
	id   string
}

func bizMemberRestoreID(c *caseCtx) string {
	bizMemberRestore.once.Do(func() {
		jobs := bizPrepareBackupJobs(c)
		bizMaintain(c, jobs.backupTenantID)
		res := c.call("POST /admin/platform/backup/member-restore/create", c.env().platform, request{body: map[string]any{
			"backupId": jobs.backupID, "scope": "changed"}})
		bizMemberRestore.id = bizText(bizDataOf(res)["id"])
		for {
			processed, err := tenantbackup.Default().ProcessMemberRestore(context.Background())
			if err != nil || !processed {
				break
			}
		}
		if err := bizEndSweepMaintenance(); err != nil {
			g.Log().Warningf(context.Background(), "接口巡检解除维护失败: %v", err)
		}
	})
	return bizMemberRestore.id
}

func bizRunBackupWorkers(c *caseCtx, ids ...string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tenantbackup.Default().Start(ctx)
	bizWaitUntil(func() bool {
		for _, id := range ids {
			status := c.value("SELECT status FROM public.tenant_backup_record WHERE id = $1", id)
			if status == "queued" || status == "running" {
				return false
			}
		}
		return true
	})
}

func bizCreateExportTask(c *caseCtx, query map[string]any) string {
	res := c.call("POST /admin/export-task/create", c.env().tenant, request{body: map[string]any{"exportType": "user", "query": query}})
	return bizText(bizDataOf(res)["id"])
}

// bizRunExportTasks 跑一次导出定时任务（巡检不启动定时任务）：处理全部排队的导出任务。
func bizRunExportTasks() {
	ctx := context.Background()
	if err := exporttask.ProcessExportTasksCron(ctx); err != nil {
		g.Log().Warningf(ctx, "接口巡检处理导出任务失败：%v", err)
	}
}

func init() {
	registerCases(map[string]caseFunc{
		// 「新建数据导出」接口没有请求体，自动填法不调它；这里调一次并把导出做完，再下载。
		"GET /admin/data-export/download": func(c *caseCtx, req *request) {
			req.as = &c.env().tenant
			req.query["id"] = bizPrepareBackupJobs(c).dataExportID
		},
		// 读阶段一次建好两个导出任务：正常的给下载，将另一条标为生成失败给写阶段的「重试」。处理只在这里跑一次，
		// 写阶段「新建」接口建的任务保持排队，留给删阶段的「取消」。
		"GET /admin/export-task/download": func(c *caseCtx, req *request) {
			id := bizCreateExportTask(c, map[string]any{})
			// 预检会在入队前拦截错误条件。用一次性库里的任务模拟工作进程失败。
			failed := bizCreateExportTask(c, map[string]any{})
			c.value("UPDATE shared.sys_export_task SET status='failed' WHERE id=$1 AND tenant_id=$2 RETURNING id", failed, testTenant)
			bizRunExportTasks()
			req.query["id"] = id
		},
		"POST /admin/platform/tenant/batch-status": func(c *caseCtx, req *request) {
			req.as = &c.env().platform
			req.body = map[string]any{"ids": []string{bizNewTempTenant(c)}, "status": 2}
		},
		"POST /admin/export-task/preview": func(c *caseCtx, req *request) { req.body = map[string]any{"exportType": "user"} },
		"POST /admin/export-task/create":  func(c *caseCtx, req *request) { req.body = map[string]any{"exportType": "user"} },
		"POST /admin/export-task/retry": func(c *caseCtx, req *request) {
			res := c.call("GET /admin/export-task/list", c.env().tenant, request{query: bizPageQuery(map[string]any{"status": "failed"})})
			req.body = map[string]any{"ids": []any{bizFirstField(res, "id")}}
		},
		// 取消巡检刚建、还在排队的任务（只有排队或执行中的任务能取消）。
		"POST /admin/export-task/cancel": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizCreateExportTask(c, map[string]any{})}}
		},
	})
}

func bizDraftContractBody(c *caseCtx) map[string]any {
	return map[string]any{
		"orderId": bizNewPlatformOrder(c), "name": fmt.Sprintf("接口巡检合同%d", bizSeq()),
		"attachmentUrl": "https://example.com/apisweep-contract.pdf", "status": "draft",
	}
}

func bizDraftContract(c *caseCtx) string {
	res := c.call("POST /admin/platform/commerce/contract/create", c.env().platform, request{body: bizDraftContractBody(c)})
	return bizText(bizDataOf(res)["id"])
}

func writeTenantTenantCase(c *caseCtx, req *request) {
	if c.variant == variantCreate {
		req.body["quotas"] = []any{map[string]any{"key": "max_users", "value": bizTenantQuotaUsers}}
		req.body["packageId"] = bizTestPackageID(c)
	}
}
