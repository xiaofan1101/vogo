package cleanupcheck

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/tenancy"
	systemattachment "vogo/internal/service/system/attachment"
	systemmaintenance "vogo/internal/service/system/maintenance"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"

	// 登记清理的包：引入后它们在 init 里登记进 cleanupcatalog。新增登记的包要加在这里（TestEveryRegisteringPackageIsImported）。
	_ "vogo/internal/library/diagnostics"
	_ "vogo/internal/service/agentmanager"
	_ "vogo/internal/service/flowcenter"
	_ "vogo/internal/service/jobcenter"
	_ "vogo/internal/service/member"
	_ "vogo/internal/service/monitor/cron"
	_ "vogo/internal/service/notification"
	_ "vogo/internal/service/system/identity"
)

// expiredAgo 比所有可配置的保留期（最长 3650 天）都久；freshAgo 在所有保留期之内。
const (
	expiredAgo = "4000 days"
	freshAgo   = "1 hour"
)

// cleanupScenario 是一项清理的测试数据：seed 造跨保留期的父子数据（父记录过期、子记录没过期；父子都过期；子记录过期、
// 父记录还在用），verify 在全部清理运行两轮后核对过期的删了、还被引用或没过期的留着（证明清理真的处理了这些数据）。
type cleanupScenario struct {
	seed   func(f *orphanFixture)
	verify func(f *orphanFixture)
}

// cleanupScenarios 按清理名称（cleanupcatalog）登记测试数据，每项登记的清理都要有（TestEveryCleanupHasOrphanScenario）。
var cleanupScenarios = map[string]cleanupScenario{
	"agent:diagnostics":            {seed: seedAgentDiagnostics, verify: verifyAgentDiagnostics},
	"cron:attachment_delete_queue": {seed: seedAttachmentDeleteQueue, verify: verifyAttachmentDeleteQueue},
	"diagnostics:captures":         {seed: seedDiagnosticCaptures, verify: verifyDiagnosticCaptures},
	"cron:cleanExpiredLogs":        {seed: seedExpiredLogs, verify: verifyExpiredLogs},
	"cron:ops_retention_cleanup":   {seed: seedOperationsRetention, verify: verifyOperationsRetention},
	"cron:tenant_archive_purge":    {seed: seedTenantPurge, verify: verifyTenantPurge},
	"flow:history":                 {seed: seedFlowHistory, verify: verifyFlowHistory},
	"identity:history":             {seed: seedIdentityHistory, verify: verifyIdentityHistory},
	"job-center:history":           {seed: seedJobHistory, verify: verifyJobHistory},
	"member:auth-history":          {seed: seedMemberAuthHistory, verify: verifyMemberAuthHistory},
	"notification:deliveries":      {seed: seedNotificationDeliveries, verify: verifyNotificationDeliveries},
}

// 清理执行后不能留下孤儿：在一次性库里给每项登记的清理造跨保留期的父子数据，按名称顺序把全部清理运行两轮（有的父记录要等
// 子记录在上一轮删掉后才删）。造好的数据里父子关系都完整；每运行一项，就用孤儿巡检（与每天的数据完整性巡检同一套查询）巡检
// 本测试的两个租户，都报不出孤儿。
func TestCleanupsLeaveNoOrphansPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	cleanups := cleanupcatalog.All()
	f := newOrphanFixture(t)
	f.assertScanSeesTenant()
	for _, cleanup := range cleanups {
		scenario, ok := cleanupScenarios[cleanup.Name]
		if !ok {
			t.Fatalf("cleanup %s has no orphan scenario", cleanup.Name)
		}
		scenario.seed(f)
	}
	if found := f.scan("after seeding"); len(found) != 0 {
		t.Fatalf("the seeded parents and children must be complete before any cleanup runs, the scan reports %v", found)
	}
	for round := 1; round <= 2; round++ {
		for _, cleanup := range cleanups {
			step := fmt.Sprintf("round %d after %s", round, cleanup.Name)
			if err := cleanup.Run(f.ctx); err != nil {
				t.Fatalf("%s: %v", step, err)
			}
			if found := f.scan(step); len(found) != 0 {
				t.Errorf("%s left orphans: %v", step, found)
			}
		}
	}
	for _, cleanup := range cleanups {
		cleanupScenarios[cleanup.Name].verify(f)
	}
}

type orphanFixture struct {
	t       *testing.T
	ctx     context.Context
	tenant  string // 未删除的租户，除租户清理外的数据都在这里
	purging string // 已归档、到了清理时间的租户
	root    string // 删除队列删除本地文件时的存储根目录
	ids     map[string]int64
	// 多项清理共用的父记录。
	environment, node, job, user int64
}

func newOrphanFixture(t *testing.T) *orphanFixture {
	t.Helper()
	root, err := systemattachment.CanonicalAttachmentPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &orphanFixture{t: t, ctx: context.Background(), root: root, ids: map[string]int64{},
		tenant: "orphan_" + strconv.FormatInt(snowflake.GenID(), 10), purging: "orphan_purge_" + strconv.FormatInt(snowflake.GenID(), 10)}
	t.Cleanup(f.cleanup)
	f.exec(`INSERT INTO public.tenant (id,name,status) VALUES($1,'cleanup orphan check',1)`, f.tenant)
	pgtest.UseTenantPartitions(t, f.tenant)
	f.environment, f.node, f.job, f.user = f.id("environment"), f.id("node"), f.id("job"), f.id("user")
	f.exec(`INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,$2,'orphan-'||$1::bigint::text,'orphan check','enabled')`,
		f.environment, f.tenant)
	f.exec(`INSERT INTO shared.agent_node (id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,token_id,secret_hash)
		VALUES($1,$2,$3,'m'||$1::bigint::text,'task','a'||$1::bigint::text,'t'||$1::bigint::text,repeat('0',64))`, f.node, f.tenant, f.environment)
	f.exec(`INSERT INTO shared.job_definition (id,tenant_id,runtime_environment_id,code,name,handler_type)
		VALUES($1,$2,$3,'orphan-'||$1::bigint::text,'orphan check','http')`, f.job, f.tenant, f.environment)
	f.exec(`INSERT INTO shared.admin_user (id,tenant_id,username,password,status) VALUES($1,$2,'orphan_'||$1::bigint::text,'unusable',1)`, f.user, f.tenant)
	return f
}

// cleanup 删掉两个测试租户在全部租户业务表和用到的平台表里的数据。
func (f *orphanFixture) cleanup() {
	ctx := context.Background()
	for _, table := range tenancy.TenantScopedTableNames() {
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			f.t.Errorf("cleanup %s: %v", table, err)
			continue
		}
		if _, err := g.DB().Exec(ctx, "DELETE FROM "+qualified+" WHERE tenant_id IN ($1,$2)", f.tenant, f.purging); err != nil {
			f.t.Errorf("cleanup %s: %v", table, err)
		}
	}
	for _, query := range []string{
		"DELETE FROM public.tenant_payment WHERE tenant_id IN ($1,$2)",
		"DELETE FROM public.tenant_order WHERE tenant_id IN ($1,$2)",
		"DELETE FROM public.tenant_backup_record WHERE tenant_id IN ($1,$2)",
		"DELETE FROM public.tenant WHERE id IN ($1,$2)",
	} {
		if _, err := g.DB().Exec(ctx, query, f.tenant, f.purging); err != nil {
			f.t.Errorf("cleanup: %v", err)
		}
	}
	if id, ok := f.ids["package"]; ok {
		if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_package WHERE id=$1", strconv.FormatInt(id, 10)); err != nil {
			f.t.Errorf("cleanup package: %v", err)
		}
	}
}

// id 生成并记下一个编号，verify 按名字取回。
func (f *orphanFixture) id(name string) int64 {
	if _, exists := f.ids[name]; exists {
		f.t.Fatalf("fixture id %s is generated twice", name)
	}
	f.ids[name] = snowflake.GenID()
	return f.ids[name]
}

func (f *orphanFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := g.DB().Exec(f.ctx, query, args...); err != nil {
		f.t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
}

func (f *orphanFixture) count(query string, args ...any) int {
	f.t.Helper()
	value, err := g.DB().GetValue(f.ctx, query, args...)
	if err != nil {
		f.t.Fatalf("%s: %v", strings.Join(strings.Fields(query), " "), err)
	}
	return value.Int()
}

// expectKept 核对表里每条记录还在不在：键是 f.ids 里的名字，值是应不应该还在。
func (f *orphanFixture) expectKept(scenario, table string, want map[string]bool) {
	f.t.Helper()
	for name, kept := range want {
		found := f.count("SELECT COUNT(*) FROM shared."+table+" WHERE id=$1", f.ids[name]) == 1
		if found != kept {
			f.t.Errorf("%s: %s %s kept=%v, want %v", scenario, table, name, found, kept)
		}
	}
}

// assertScanSeesTenant 确认巡检看得到测试租户的数据：临时造一条指向不存在的分片上传记录的分片登记，巡检要报出它，然后删掉。
// 否则「巡检报不出孤儿」也可能是巡检根本没查到这个租户。
func (f *orphanFixture) assertScanSeesTenant() {
	f.t.Helper()
	sentinel := snowflake.GenID()
	f.exec(`INSERT INTO shared.sys_attachment_chunk_part (id,tenant_id,upload_id,chunk_index,size) VALUES($1,$2,$3,0,1)`, sentinel, f.tenant, snowflake.GenID())
	found := f.scan("sentinel")
	f.exec(`DELETE FROM shared.sys_attachment_chunk_part WHERE id=$1`, sentinel)
	if want := map[string]int{f.tenant + ":sys_attachment_chunk_part.upload_id->sys_attachment_chunk_upload": 1}; !maps.Equal(found, want) {
		f.t.Fatalf("the scan must see the test tenant: want %v, got %v", want, found)
	}
}

// scan 巡检两个测试租户，返回报出的每项孤儿和条数。
func (f *orphanFixture) scan(step string) map[string]int {
	f.t.Helper()
	found, err := systemmaintenance.ScanTenantOrphans(f.ctx, f.tenant)
	if err != nil {
		f.t.Fatalf("%s: scan tenant: %v", step, err)
	}
	for _, tenant := range []string{f.tenant, f.purging} {
		public, err := systemmaintenance.ScanPublicOrphans(f.ctx, tenant)
		if err != nil {
			f.t.Fatalf("%s: scan platform tables: %v", step, err)
		}
		for _, item := range public {
			found = append(found, tenant+"/"+item)
		}
	}
	counts := make(map[string]int, len(found))
	for _, item := range found {
		name, count, _ := strings.Cut(item, "=")
		value, err := strconv.Atoi(strings.TrimSuffix(count, "+"))
		if err != nil {
			f.t.Fatalf("%s: unreadable orphan count %q", step, item)
		}
		counts[name] = value
	}
	return counts
}

// localFile 返回租户存储目录下一个文件的路径和删除队列用的定位快照。
func (f *orphanFixture) localFile(name string) (string, string) {
	f.t.Helper()
	path := filepath.Join(f.root, f.tenant, name)
	snapshot, err := systemattachment.EncodeAttachmentObjectLocator(systemattachment.AttachmentObjectLocator{
		Version: systemattachment.AttachmentLocatorVersion, Driver: "local", Path: path, LocalRoot: f.root})
	if err != nil {
		f.t.Fatal(err)
	}
	return path, snapshot
}

// 诊断数据只删样本（子表），节点和运行环境留着。
func seedAgentDiagnostics(f *orphanFixture) {
	f.exec(`INSERT INTO shared.agent_configuration (id,tenant_id,runtime_environment_id,agent_type,settings) VALUES($1,$2,$3,'task','{}')`,
		f.id("diagnostics.configuration"), f.tenant, f.environment)
	for name, ago := range map[string]string{"diagnostics.expired": expiredAgo, "diagnostics.fresh": freshAgo} {
		f.exec(`INSERT INTO shared.agent_diagnostic_sample (id,tenant_id,runtime_environment_id,node_id,agent_type,collected_at)
			VALUES($1,$2,$3,$4,'task',NOW()-$5::interval)`, f.id(name), f.tenant, f.environment, f.node, ago)
	}
}

func verifyAgentDiagnostics(f *orphanFixture) {
	f.expectKept("agent:diagnostics", "agent_diagnostic_sample", map[string]bool{"diagnostics.expired": false, "diagnostics.fresh": true})
}

// 性能诊断采集：过期的采集连同它的分片一起删除，保留期内的采集和分片都留着。
func seedDiagnosticCaptures(f *orphanFixture) {
	for name, ago := range map[string]string{"captures.expired": expiredAgo, "captures.fresh": freshAgo} {
		id := f.id(name)
		f.exec(`INSERT INTO shared.diagnostic_capture (id,tenant_id,target_type,target_id,status,deadline,created_at)
			VALUES($1,$2,'agent','77','done',NOW()-$3::interval,NOW()-$3::interval)`, id, f.tenant, ago)
		f.exec(`INSERT INTO shared.diagnostic_capture_chunk (tenant_id,capture_id,seq,data) VALUES($1,$2,0,'\x00'::bytea)`, f.tenant, id)
	}
}

func verifyDiagnosticCaptures(f *orphanFixture) {
	f.expectKept("diagnostics:captures", "diagnostic_capture", map[string]bool{"captures.expired": false, "captures.fresh": true})
	for name, kept := range map[string]bool{"captures.expired": false, "captures.fresh": true} {
		found := f.count("SELECT COUNT(*) FROM shared.diagnostic_capture_chunk WHERE tenant_id=$1 AND capture_id=$2", f.tenant, f.ids[name]) == 1
		if found != kept {
			f.t.Errorf("diagnostics:captures: chunk of %s kept=%v, want %v", name, found, kept)
		}
	}
}

// 删除队列：永久删除一个回收站里的附件，迁移存储留下的旧副本重新排队；上传登记失败的残留（不关联附件，与上传时登记的一样）
// 删除已写入的文件。处理后附件记录删除，重新排队的旧副本清掉附件编号。
func seedAttachmentDeleteQueue(f *orphanFixture) {
	purgedPath, purgedLocator := f.localFile("purged.bin")
	copyPath, copyLocator := f.localFile("migrated-copy.bin")
	failedPath, failedLocator := f.localFile("failed-upload.bin")
	attachment := f.id("queue.attachment")
	f.exec(`INSERT INTO shared.sys_attachment (id,tenant_id,name,url,size,driver,path,created_by,deleted_by,deleted_at)
		VALUES($1,$2,'purged.bin','/purged.bin',1,'local',$3,1,1,NOW())`, attachment, f.tenant, purgedPath)
	for _, row := range []struct {
		name, path, locator, status string
		attachment                  int64
		purge                       bool
	}{
		{"queue.purge", purgedPath, purgedLocator, "pending", attachment, true},
		{"queue.copy", copyPath, copyLocator, "done", attachment, false},
		{"queue.failed_upload", failedPath, failedLocator, "pending", 0, false},
	} {
		f.exec(`INSERT INTO shared.sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status,purge_requested,processed_at)
			VALUES($1,$2,$3,'local',$4,$5,$6,$7,NOW())`, f.id(row.name), f.tenant, row.attachment, row.path, row.locator, row.status, row.purge)
	}
}

func verifyAttachmentDeleteQueue(f *orphanFixture) {
	f.expectKept("cron:attachment_delete_queue", "sys_attachment", map[string]bool{"queue.attachment": false})
	f.expectKept("cron:attachment_delete_queue", "sys_attachment_delete_queue", map[string]bool{"queue.purge": false, "queue.copy": true, "queue.failed_upload": true})
	for _, name := range []string{"queue.copy", "queue.failed_upload"} {
		if f.count(`SELECT COUNT(*) FROM shared.sys_attachment_delete_queue WHERE id=$1 AND attachment_id=0 AND status='done'`, f.ids[name]) != 1 {
			f.t.Errorf("cron:attachment_delete_queue: %s must be done without an attachment", name)
		}
	}
}

// 日志按保留期只删日志本身（子表），登录账号、短信模板留着。
func seedExpiredLogs(f *orphanFixture) {
	template := f.id("logs.sms_template")
	f.exec(`INSERT INTO shared.sms_template (id,tenant_id,code,name,content) VALUES($1,$2,'orphan_'||$1::bigint::text,'orphan check','code ${code}')`, template, f.tenant)
	for _, age := range []struct{ suffix, ago string }{{"expired", expiredAgo}, {"fresh", freshAgo}} {
		f.exec(`INSERT INTO shared.sys_login_log (id,tenant_id,user_id,login_time) VALUES($1,$2,$3,NOW()-$4::interval)`,
			f.id("logs.login."+age.suffix), f.tenant, f.user, age.ago)
		f.exec(`INSERT INTO shared.sms_send_log (id,tenant_id,template_id,request_id,template_code,phone_masked,phone_hash,status,created_at)
			VALUES($1,$2,$3,'orphancheck-'||$1::bigint::text,'orphan','138****0000','hash','sent',NOW()-$4::interval)`,
			f.id("logs.sms."+age.suffix), f.tenant, template, age.ago)
		f.exec(`INSERT INTO shared.tenant_member_login_log (id,tenant_id,created_at) VALUES($1,$2,NOW()-$3::interval)`,
			f.id("logs.member_login."+age.suffix), f.tenant, age.ago)
		f.exec(`INSERT INTO shared.sys_log (id,tenant_id,status,created_at) VALUES($1,$2,1,NOW()-$3::interval)`,
			f.id("logs.oper."+age.suffix), f.tenant, age.ago)
	}
}

func verifyExpiredLogs(f *orphanFixture) {
	for table, prefix := range map[string]string{"sys_login_log": "logs.login.", "sms_send_log": "logs.sms.", "tenant_member_login_log": "logs.member_login.", "sys_log": "logs.oper."} {
		f.expectKept("cron:cleanExpiredLogs", table, map[string]bool{prefix + "expired": false, prefix + "fresh": true})
	}
	f.expectKept("cron:cleanExpiredLogs", "sms_template", map[string]bool{"logs.sms_template": true})
}

// configReleaseCount 比每个命名空间保留的已发布记录数（configcenter.ReleaseRetainedPerNamespace，100）多 5 条。
const configReleaseCount = 105

// 运维历史数据清理：过期导出的文件交给永久删除、任务去掉文件引用；配置发布记录超出保留数，最早保留的一条以被删记录为对比基线；
// 过期的分片上传记录连同分片删除。
func seedOperationsRetention(f *orphanFixture) {
	exportPath, exportLocator := f.localFile("export.csv")
	file := f.id("ops.export_file")
	f.exec(`INSERT INTO shared.sys_attachment (id,tenant_id,name,url,size,driver,path,created_by,deleted_by)
		VALUES($1,$2,'export.csv','/export.csv',1,'local',$3,1,0)`, file, f.tenant, exportPath)
	f.exec(`INSERT INTO shared.sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status,processed_at)
		VALUES($1,$2,$3,'local',$4,$5,'done',NOW())`, f.id("ops.export_locator"), f.tenant, file, exportPath, exportLocator)
	f.exec(`INSERT INTO shared.sys_export_task (id,tenant_id,export_type,status,attachment_id,expires_at,created_by)
		VALUES($1,$2,'user','succeeded',$3,NOW()-INTERVAL '1 hour',1)`, f.id("ops.export_task"), f.tenant, file)

	app, environment, cluster, namespace := f.id("ops.config_app"), f.id("ops.config_environment"), f.id("ops.config_cluster"), f.id("ops.config_namespace")
	f.exec(`INSERT INTO shared.config_app (id,tenant_id,app_id,name) VALUES($1,$2,'orphan-'||$1::bigint::text,'orphan check')`, app, f.tenant)
	f.exec(`INSERT INTO shared.config_environment (id,tenant_id,app_id,code,name) VALUES($1,$2,$3,'dev','dev')`, environment, f.tenant, app)
	f.exec(`INSERT INTO shared.config_cluster (id,tenant_id,environment_id,code,name) VALUES($1,$2,$3,'default','default')`, cluster, f.tenant, environment)
	var previous any = 0
	for version := 1; version <= configReleaseCount; version++ {
		release := f.id(fmt.Sprintf("ops.release.%d", version))
		f.exec(`INSERT INTO shared.config_release (id,tenant_id,namespace_id,release_key,version,title,checksum,status,base_release_id)
			VALUES($1,$2,$3,'orphan-'||$1::bigint::text,$4,'orphan check','checksum','published',$5)`, release, f.tenant, namespace, version, previous)
		previous = release
	}
	f.exec(`INSERT INTO shared.config_namespace (id,tenant_id,app_id,cluster_id,name,current_release_id) VALUES($1,$2,$3,$4,'application',$5)`,
		namespace, f.tenant, app, cluster, previous)

	for _, upload := range []struct {
		name, status, ago string
	}{{"ops.chunk_upload.expired", "done", "2 days"}, {"ops.chunk_upload.fresh", "uploading", freshAgo}} {
		id := f.id(upload.name)
		f.exec(`INSERT INTO shared.sys_attachment_chunk_upload
			(id,tenant_id,created_by,file_name,file_size,head_sha256,chunk_size,chunk_count,storage_config_id,attachment_id,locator,oper_log_id,status,active_at)
			VALUES($1,$2,1,'big.bin',2,repeat('0',64),1,2,0,0,'{}',0,$3,NOW()-$4::interval)`, id, f.tenant, upload.status, upload.ago)
		f.exec(`INSERT INTO shared.sys_attachment_chunk_part (id,tenant_id,upload_id,chunk_index,size) VALUES($1,$2,$3,0,1)`,
			f.id(upload.name+".part"), f.tenant, id)
	}
}

func verifyOperationsRetention(f *orphanFixture) {
	if f.count(`SELECT COUNT(*) FROM shared.sys_export_task WHERE id=$1 AND status='expired' AND attachment_id=0`, f.ids["ops.export_task"]) != 1 {
		f.t.Error("cron:ops_retention_cleanup: the expired export must drop its file reference")
	}
	f.expectKept("cron:ops_retention_cleanup", "sys_attachment", map[string]bool{"ops.export_file": false})
	releases := map[string]bool{}
	for version := 1; version <= configReleaseCount; version++ {
		// 保留最近 100 条（版本 6 到 105）和版本 6 的对比基线（版本 5）。
		releases[fmt.Sprintf("ops.release.%d", version)] = version >= configReleaseCount-99-1
	}
	f.expectKept("cron:ops_retention_cleanup", "config_release", releases)
	if f.count(`SELECT COUNT(*) FROM shared.config_release WHERE id=$1 AND base_release_id=0`, f.ids["ops.release.5"]) != 1 {
		f.t.Error("cron:ops_retention_cleanup: the kept baseline must drop its reference to the deleted release")
	}
	f.expectKept("cron:ops_retention_cleanup", "sys_attachment_chunk_upload", map[string]bool{"ops.chunk_upload.expired": false, "ops.chunk_upload.fresh": true})
	f.expectKept("cron:ops_retention_cleanup", "sys_attachment_chunk_part", map[string]bool{"ops.chunk_upload.expired.part": false, "ops.chunk_upload.fresh.part": true})
}

// purgePayments 比租户清理每批删除的行数（1000）多一条：第一批删不完订单的付款记录。
const purgePayments = 1001

// 租户清理：到了清理时间的归档租户，订单的付款记录多于一批。
func seedTenantPurge(f *orphanFixture) {
	packageID, order := strconv.FormatInt(f.id("package"), 10), strconv.FormatInt(f.id("purge.order"), 10)
	f.exec(`INSERT INTO public.tenant (id,name,status,deleted_at,archive_status,archived_at,purge_after)
		VALUES($1,'cleanup orphan purge',1,NOW(),'archived',NOW(),NOW()-INTERVAL '3650 days')`, f.purging)
	f.exec(`INSERT INTO public.tenant_backup_record (id,tenant_id,type,status) VALUES($1,$2,'archive','success')`, order, f.purging)
	f.exec(`INSERT INTO public.tenant_package (id,name,code) VALUES($1,'cleanup orphan purge',$1)`, packageID)
	f.exec(`INSERT INTO public.tenant_order (id,order_no,tenant_id,package_id,months,amount_cents,status,currency,order_type)
		VALUES($1,$1,$2,$3,1,100,2,'CNY','platform')`, order, f.purging, packageID)
	f.exec(`INSERT INTO public.tenant_payment (id,tenant_id,order_id,provider,provider_trade_no,callback_id,amount_cents,status,raw_payload)
		SELECT $1||'-'||n,$2,$1,'manual',$1||'-'||n,$1||'-'||n,1,'success','{}'::jsonb FROM generate_series(1,$3::int) n`, order, f.purging, purgePayments)
}

func verifyTenantPurge(f *orphanFixture) {
	for _, table := range []string{"tenant_payment", "tenant_order"} {
		if left := f.count("SELECT COUNT(*) FROM public."+table+" WHERE tenant_id=$1", f.purging); left != 0 {
			f.t.Errorf("cron:tenant_archive_purge: %d rows left in public.%s after two purge batches", left, table)
		}
	}
}

// 流程历史：按保留期删除已结束的实例，同一事务里先删它们的任务和事件；最近结束的实例留着。
func seedFlowHistory(f *orphanFixture) {
	for _, instance := range []struct{ name, ago string }{{"flow.expired", expiredAgo}, {"flow.fresh", freshAgo}} {
		id := f.id(instance.name)
		f.exec(`INSERT INTO shared.flow_instance (id,tenant_id,definition_id,version_id,version,flow_name,number,title,initiator_id,initiator_name,
			request_key,request_hash,form_data,config_snapshot,status,ended_at)
			VALUES($1,$2,1,1,1,'orphan check','N'||$1::bigint::text,'orphan check',$3,'orphan','r'||$1::bigint::text,'hash','{}','{}','approved',NOW()-$4::interval)`,
			id, f.tenant, f.user, instance.ago)
		for step := range 2 {
			f.exec(`INSERT INTO shared.flow_task (id,tenant_id,instance_id,step_index,step_name,round,assignee_id,assignee_name,original_user_id,kind,status)
				VALUES($1,$2,$3,$4,'step',1,$5,'orphan',$5,'approval','approved')`, f.id(fmt.Sprintf("%s.task.%d", instance.name, step)), f.tenant, id, step, f.user)
			f.exec(`INSERT INTO shared.flow_event (id,tenant_id,instance_id,action,request_key) VALUES($1,$2,$3,'approve','e'||$1::bigint::text)`,
				f.id(fmt.Sprintf("%s.event.%d", instance.name, step)), f.tenant, id)
		}
	}
}

func verifyFlowHistory(f *orphanFixture) {
	for _, instance := range []struct {
		name string
		kept bool
	}{{"flow.expired", false}, {"flow.fresh", true}} {
		f.expectKept("flow:history", "flow_instance", map[string]bool{instance.name: instance.kept})
		for step := range 2 {
			f.expectKept("flow:history", "flow_task", map[string]bool{fmt.Sprintf("%s.task.%d", instance.name, step): instance.kept})
			f.expectKept("flow:history", "flow_event", map[string]bool{fmt.Sprintf("%s.event.%d", instance.name, step): instance.kept})
		}
	}
}

// 身份同步：过了保留期的同步记录连同明细删除，过期的登录票据删除，放了超过 10 分钟的预览改成失败；身份源和最近的同步记录留着。
func seedIdentityHistory(f *orphanFixture) {
	source := f.id("identity.source")
	f.exec(`INSERT INTO shared.admin_identity_source (id,tenant_id,name,kind) VALUES($1,$2,'orphan check','ldap')`, source, f.tenant)
	for _, run := range []struct{ name, ago string }{{"identity.run.expired", "40 days"}, {"identity.run.fresh", freshAgo}} {
		id := f.id(run.name)
		f.exec(`INSERT INTO shared.admin_identity_sync_run (id,tenant_id,source_id,source_version,mode,status,created_at)
			VALUES($1,$2,$3,1,'scheduled','applied',NOW()-$4::interval)`, id, f.tenant, source, run.ago)
		for item := range 2 {
			f.exec(`INSERT INTO shared.admin_identity_sync_item (id,tenant_id,run_id,object_type,external_id,action) VALUES($1,$2,$3,'user','u'||$1::bigint::text,'create')`,
				f.id(fmt.Sprintf("%s.item.%d", run.name, item)), f.tenant, id)
		}
	}
	f.exec(`INSERT INTO shared.admin_identity_ticket (id,tenant_id,source_id,source_version,state_hash,browser_hash,expires_at)
		VALUES($1,$2,$3,1,'state','browser',NOW()-INTERVAL '2 days')`, f.id("identity.ticket"), f.tenant, source)
	// 读完目录、放了 11 分钟没人应用的预览：清理把它改成 failed 并清掉加密快照，记录本身留到保留期满。
	f.exec(`INSERT INTO shared.admin_identity_sync_run (id,tenant_id,source_id,source_version,mode,status,snapshot,created_at)
		VALUES($1,$2,$3,1,'preview','ready','{"users":[{"externalId":"u1"}]}',NOW()-INTERVAL '11 minutes')`, f.id("identity.run.stale_preview"), f.tenant, source)
}

func verifyIdentityHistory(f *orphanFixture) {
	for _, run := range []struct {
		name string
		kept bool
	}{{"identity.run.expired", false}, {"identity.run.fresh", true}} {
		f.expectKept("identity:history", "admin_identity_sync_run", map[string]bool{run.name: run.kept})
		for item := range 2 {
			f.expectKept("identity:history", "admin_identity_sync_item", map[string]bool{fmt.Sprintf("%s.item.%d", run.name, item): run.kept})
		}
	}
	f.expectKept("identity:history", "admin_identity_ticket", map[string]bool{"identity.ticket": false})
	f.expectKept("identity:history", "admin_identity_source", map[string]bool{"identity.source": true})
	if f.count(`SELECT COUNT(*) FROM shared.admin_identity_sync_run WHERE id=$1 AND status='failed' AND snapshot='{}'::jsonb
		AND error_message='identity.preview_expired'`, f.ids["identity.run.stale_preview"]) != 1 {
		f.t.Error("identity:history: a stale preview must be marked failed with its snapshot cleared")
	}
}

// 任务执行历史：父执行过期、依赖触发的子执行没过期（父执行留着）；父子都过期（子执行先删，父执行下一轮删）；
// 过期执行连同分片、重试链上的尝试和日志一起删；还有排队中告警事件的过期执行留着。
func seedJobHistory(f *orphanFixture) {
	execution := func(name string, parent int64, ago string) int64 {
		id := f.id(name)
		var parentID any
		if parent > 0 {
			parentID = parent
		}
		f.exec(`INSERT INTO shared.job_execution (id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,
			parent_execution_id,finished_at,created_at,updated_at)
			VALUES($1,$2,$3,$4,'orphan','orphan','parent','orphan:'||$1::bigint::text,'succeeded',$5,NOW()-$6::interval,NOW()-$6::interval,NOW()-$6::interval)`,
			id, f.tenant, f.job, f.environment, parentID, ago)
		return id
	}
	execution("job.fresh_child", execution("job.parent_of_fresh", 0, expiredAgo), freshAgo)
	execution("job.expired_child", execution("job.parent_of_expired", 0, expiredAgo), "3999 days")

	full := execution("job.with_attempts", 0, expiredAgo)
	shard, first, retry := f.id("job.shard"), f.id("job.attempt"), f.id("job.retry")
	f.exec(`INSERT INTO shared.job_execution_shard (id,tenant_id,execution_id,shard_index,shard_total,status) VALUES($1,$2,$3,0,1,'succeeded')`, shard, f.tenant, full)
	f.exec(`INSERT INTO shared.job_execution_attempt (id,tenant_id,execution_id,shard_id,attempt_no,status) VALUES($1,$2,$3,$4,1,'failed')`, first, f.tenant, full, shard)
	f.exec(`INSERT INTO shared.job_execution_attempt (id,tenant_id,execution_id,shard_id,attempt_no,retry_of,status) VALUES($1,$2,$3,$4,2,$5,'succeeded')`,
		retry, f.tenant, full, shard, first)
	f.exec(`INSERT INTO shared.job_log_chunk (id,tenant_id,execution_id,shard_id,attempt_id,seq,content) VALUES($1,$2,$3,$4,$5,1,'orphan check')`,
		f.id("job.log"), f.tenant, full, shard, retry)

	alerted, rule := execution("job.alerted", 0, expiredAgo), f.id("job.alert_rule")
	f.exec(`INSERT INTO shared.job_alert_rule (id,tenant_id,job_id,name,channel) VALUES($1,$2,$3,'orphan check','inbox')`, rule, f.tenant, f.job)
	f.exec(`INSERT INTO shared.job_alert_event (id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,scheduled_at)
		VALUES($1,$2,$3,$4,$5,'failed','inbox','receiver','orphan:'||$1::bigint::text,'queued',NOW())`, f.id("job.alert_event"), f.tenant, rule, f.job, alerted)
}

func verifyJobHistory(f *orphanFixture) {
	f.expectKept("job-center:history", "job_execution", map[string]bool{
		"job.parent_of_fresh": true, "job.fresh_child": true, "job.parent_of_expired": false, "job.expired_child": false,
		"job.with_attempts": false, "job.alerted": true,
	})
	f.expectKept("job-center:history", "job_execution_shard", map[string]bool{"job.shard": false})
	f.expectKept("job-center:history", "job_execution_attempt", map[string]bool{"job.attempt": false, "job.retry": false})
	f.expectKept("job-center:history", "job_log_chunk", map[string]bool{"job.log": false})
	f.expectKept("job-center:history", "job_alert_event", map[string]bool{"job.alert_event": true})
}

// 会员认证历史：认证审计满 180 天删除；过期还没结束的授权流程、短信验证码、扫码会话改成 expired（清掉密文和校验值），
// 过期满一天的这几类记录和操作许可删除；完成满 30 天的撤销任务删除，失败的留着等运维重试。这些表不在任何引用关系里，
// 删除不会让别的记录失去父记录；造的记录照样指向本租户已有的登录配置和会员。
func seedMemberAuthHistory(f *orphanFixture) {
	for _, event := range []struct{ name, ago string }{{"member.event.expired", "200 days"}, {"member.event.fresh", freshAgo}} {
		f.exec(`INSERT INTO shared.tenant_member_identity_event (id,tenant_id,action,created_at) VALUES($1,$2,'login',NOW()-$3::interval)`,
			f.id(event.name), f.tenant, event.ago)
	}
	provider, member := f.id("member.provider"), f.id("member.member")
	f.exec(`INSERT INTO shared.tenant_member_oauth_provider (id,tenant_id,provider,mode,client_id,identity_namespace,credentials_cipher,status)
		VALUES($1,$2,'github','custom','orphan-check','orphan-check','sealed-credentials',1)`, provider, f.tenant)
	f.exec(`INSERT INTO shared.tenant_member (id,tenant_id,user_id,username,local_login_enabled) VALUES($1,$2,'orphanm001','orphan_member_'||$1::bigint::text,false)`,
		member, f.tenant)
	// overdue 刚过期一分钟，stale 过期满两天；completed 是已经完成、刚过期的流程。
	for _, flow := range []struct{ name, status, ago string }{
		{"member.flow.overdue", "started", "1 minute"}, {"member.flow.completed", "completed", "1 minute"}, {"member.flow.stale", "started", "2 days"},
	} {
		f.exec(`INSERT INTO shared.tenant_member_oauth_flow (id,tenant_id,provider_id,config_version,state_hash,completion_challenge,entry_hash,result_hash,
			purpose,scene,origin,status,private_cipher,expires_at)
			VALUES($1,$2,$3,1,'s'||$1::bigint::text,'challenge','e'||$1::bigint::text,'result','login','web','https://member.example.invalid',$4,'sealed-private',NOW()-$5::interval)`,
			f.id(flow.name), f.tenant, provider, flow.status, flow.ago)
	}
	for _, age := range []struct{ name, ago string }{{"overdue", "1 minute"}, {"stale", "2 days"}} {
		f.exec(`INSERT INTO shared.tenant_member_qr_session (id,tenant_id,provider_id,config_version,scan_ticket_hash,poll_proof_hash,completion_challenge,origin,display_code,status,expires_at)
			VALUES($1,$2,$3,1,'q'||$1::bigint::text,'poll','challenge','https://member.example.invalid','123456','pending',NOW()-$4::interval)`,
			f.id("member.qr."+age.name), f.tenant, provider, age.ago)
		f.exec(`INSERT INTO shared.tenant_member_sms_challenge (id,tenant_id,phone_hash,key_version,phone_cipher,purpose,generation,code_mac,browser_challenge,
			member_id,session_version,session_hash,config_version,request_id,status,expires_at)
			VALUES($1,$2,'phone','key','sealed-phone','reauth',1,'code-mac','challenge',$3,1,'session',1,'r'||$1::bigint::text,'active',NOW()-$4::interval)`,
			f.id("member.sms."+age.name), f.tenant, member, age.ago)
	}
	// 负的时长表示还没过期。
	for _, grant := range []struct{ name, ago string }{{"member.grant.stale", "2 days"}, {"member.grant.unexpired", "-5 minutes"}} {
		f.exec(`INSERT INTO shared.tenant_member_operation_grant (id,tenant_id,member_id,session_version,session_hash,proof_hash,action,source_kind,expires_at)
			VALUES($1,$2,$3,1,'session','p'||$1::bigint::text,'change_email','password',NOW()-$4::interval)`, f.id(grant.name), f.tenant, member, grant.ago)
	}
	for _, task := range []struct{ name, status, cipher, ago string }{
		{"member.revoke.done_old", "done", "", "40 days"}, {"member.revoke.done_recent", "done", "", "1 day"}, {"member.revoke.failed_old", "failed", "sealed-token", "40 days"},
	} {
		f.exec(`INSERT INTO shared.tenant_member_oauth_revoke_task (id,tenant_id,provider_id,idempotency_key,status,credential_cipher,next_attempt_at)
			VALUES($1,$2,$3,'k'||$1::bigint::text,$4,$5,NOW()-$6::interval)`, f.id(task.name), f.tenant, provider, task.status, task.cipher, task.ago)
	}
}

func verifyMemberAuthHistory(f *orphanFixture) {
	const scenario = "member:auth-history"
	f.expectKept(scenario, "tenant_member_identity_event", map[string]bool{"member.event.expired": false, "member.event.fresh": true})
	f.expectKept(scenario, "tenant_member_oauth_flow", map[string]bool{"member.flow.overdue": true, "member.flow.completed": true, "member.flow.stale": false})
	f.expectKept(scenario, "tenant_member_qr_session", map[string]bool{"member.qr.overdue": true, "member.qr.stale": false})
	f.expectKept(scenario, "tenant_member_sms_challenge", map[string]bool{"member.sms.overdue": true, "member.sms.stale": false})
	f.expectKept(scenario, "tenant_member_operation_grant", map[string]bool{"member.grant.stale": false, "member.grant.unexpired": true})
	f.expectKept(scenario, "tenant_member_oauth_revoke_task", map[string]bool{"member.revoke.done_old": false, "member.revoke.done_recent": true, "member.revoke.failed_old": true})
	for name, query := range map[string]string{
		"member.flow.overdue":   `SELECT COUNT(*) FROM shared.tenant_member_oauth_flow WHERE id=$1 AND status='expired' AND private_cipher='' AND result_hash=''`,
		"member.flow.completed": `SELECT COUNT(*) FROM shared.tenant_member_oauth_flow WHERE id=$1 AND status='completed'`,
		"member.qr.overdue":     `SELECT COUNT(*) FROM shared.tenant_member_qr_session WHERE id=$1 AND status='expired'`,
		"member.sms.overdue":    `SELECT COUNT(*) FROM shared.tenant_member_sms_challenge WHERE id=$1 AND status='expired' AND code_mac='' AND phone_cipher=''`,
	} {
		if f.count(query, f.ids[name]) != 1 {
			f.t.Errorf("%s: %s is not in the state the expiry cleanup must leave", scenario, name)
		}
	}
}

// 通知投递记录：终态满 90 天删除。投递记录不在孤儿关系里（relations 整表排除），也没有表引用它。
func seedNotificationDeliveries(f *orphanFixture) {
	for _, delivery := range []struct{ name, ago string }{{"notification.expired", "100 days"}, {"notification.fresh", freshAgo}} {
		id := f.id(delivery.name)
		f.exec(`INSERT INTO shared.notification_delivery (id,tenant_id,notice_id,user_id,title,channel,payload,status,created_at)
			VALUES($1,$2,$1,$3,'orphan check','email','{}','sent',NOW()-$4::interval)`, id, f.tenant, f.user, delivery.ago)
	}
}

func verifyNotificationDeliveries(f *orphanFixture) {
	f.expectKept("notification:deliveries", "notification_delivery", map[string]bool{"notification.expired": false, "notification.fresh": true})
}
