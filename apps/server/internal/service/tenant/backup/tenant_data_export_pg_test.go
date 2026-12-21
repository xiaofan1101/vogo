package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/resourceguard"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func dataExportList(t *testing.T, ctx context.Context) *model.TenantDataExportListOutput {
	t.Helper()
	output, err := NewTenantDataExportService().List(ctx, &model.TenantDataExportListInput{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func dataExportCreate(t *testing.T, ctx context.Context) string {
	t.Helper()
	output, err := NewTenantDataExportService().Create(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if output.Id == "" || output.Status != "queued" {
		t.Fatalf("a new data export must be queued, got %+v", output)
	}
	return output.Id
}

func requireErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error %v must mention %q", err, want)
	}
}

// 租户 A 的导出记录对租户 B 不可见，B 拿到 A 的记录 ID 也不能下载，且提示与记录不存在相同。
func TestDataExportIsIsolatedBetweenTenantsPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	f.runQueuedExport(t, id)
	if got := dataExportList(t, owner); got.Total != 1 || got.Items[0].Id != id || !got.Items[0].Downloadable {
		t.Fatalf("the owner must see its downloadable export, got %+v", got)
	}
	if file, err := NewTenantDataExportService().Download(owner, id); err != nil || file.Path == "" || !strings.HasSuffix(file.FileName, ".zip") {
		t.Fatalf("the owner must download its export, got %+v %v", file, err)
	}

	other := f.user(t, f.newTenant(t), dataExportAllCodes, `["*"]`)
	if got := dataExportList(t, other); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("another tenant must not list the export, got %+v", got)
	}
	_, err := NewTenantDataExportService().Download(other, id)
	requireErrorContains(t, err, "数据导出不存在")
}

// 用原租户号重新开通后（租户行重新创建），旧租户留下的导出包新租户看不到、下载不了，也不挡新租户发起导出。
func TestDataExportHidesExportsOfAnEarlierTenantWithTheSameIdPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	f.runQueuedExport(t, id)
	f.exec(t, "UPDATE public.tenant SET created_at = NOW() + INTERVAL '1 second' WHERE id = $1", f.tenant)

	if got := dataExportList(t, owner); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("a re-provisioned tenant must not list the earlier tenant's export, got %+v", got)
	}
	_, err := NewTenantDataExportService().Download(owner, id)
	requireErrorContains(t, err, "数据导出不存在")
}

// 三个接口在服务里各自复核按钮权限，不只依赖路由中间件。
func TestDataExportRequiresItsPermissionCodesPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	f.runQueuedExport(t, id)

	listOnly := f.user(t, f.tenant, []string{"system:data-export:list"}, `["*"]`)
	if _, err := NewTenantDataExportService().Create(listOnly); err == nil {
		t.Fatal("creating a data export requires system:data-export:create")
	}
	if _, err := NewTenantDataExportService().Download(listOnly, id); err == nil {
		t.Fatal("downloading a data export requires system:data-export:download")
	}
	nothing := f.user(t, f.tenant, nil, `["*"]`)
	if _, err := NewTenantDataExportService().List(nothing, &model.TenantDataExportListInput{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("listing data exports requires system:data-export:list")
	}
}

// 平台租户不能使用数据导出：平台数据用数据库级备份保护，导出会带走全部平台管理员的数据。
func TestDataExportRejectsThePlatformTenantPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	platform := bizctx.WithValues(f.ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1})
	_, err := NewTenantDataExportService().Create(platform)
	requireErrorContains(t, err, "平台租户")
	_, err = NewTenantDataExportService().List(platform, &model.TenantDataExportListInput{Page: 1, PageSize: 10})
	requireErrorContains(t, err, "平台租户")
	_, err = NewTenantDataExportService().Download(platform, "1")
	requireErrorContains(t, err, "平台租户")
}

// 每个租户同时最多一个排队或执行中的导出；完成后可以再导出。数据库唯一索引兜底并发创建。
func TestDataExportAllowsOneUnfinishedExportPerTenantPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	if got := dataExportList(t, owner); !got.HasUnfinished {
		t.Fatalf("the list must report the unfinished export, got %+v", got)
	}
	_, err := NewTenantDataExportService().Create(owner)
	requireErrorContains(t, err, "已有进行中的数据导出")
	_, err = insertSecondDataExportRecord(f, f.tenant)
	if err == nil {
		t.Fatal("the unique index must reject a second unfinished export of the same tenant")
	}
	f.runQueuedExport(t, id)
	if got := dataExportList(t, owner); got.HasUnfinished {
		t.Fatalf("no export is unfinished after it ran, got %+v", got)
	}
	dataExportCreate(t, owner)
}

func insertSecondDataExportRecord(f *dataExportFixture, tenant string) (string, error) {
	id := fmt.Sprint(snowflake.GenID())
	_, err := (&TenantBackupService{}).insertDataExportRecord(f.ctx, tenant, id, filepath.Join(f.backupRoot, tenant, id+".zip"), 0, 7)
	return id, err
}

// 全平台最多 2 个导出同时执行，其余排队；执行中的完成后下一个才被领取。
func TestDataExportRunsAtMostTwoAtOncePostgres(t *testing.T) {
	f := newDataExportFixture(t)
	ids := []string{}
	for _, tenant := range []string{f.tenant, f.newTenant(t), f.newTenant(t)} {
		ids = append(ids, dataExportCreate(t, f.user(t, tenant, dataExportAllCodes, `["*"]`)))
	}
	var running []tenantBackupExportJob
	for range 2 {
		job, err := (&TenantBackupService{}).claimDataExportJob(f.ctx)
		if err != nil || job.id == "" {
			t.Fatalf("a free slot must be claimed: %+v %v", job, err)
		}
		running = append(running, job)
	}
	if job, err := (&TenantBackupService{}).claimDataExportJob(f.ctx); err != nil || job.id != "" {
		t.Fatalf("a third export must wait while two are running: %+v %v", job, err)
	}
	if _, err := (&TenantBackupService{}).executeExportJob(f.ctx, running[0]); err != nil {
		t.Fatal(err)
	}
	third, err := (&TenantBackupService{}).claimDataExportJob(f.ctx)
	if err != nil || third.id == "" || third.id == running[0].id || third.id == running[1].id {
		t.Fatalf("the waiting export must start after a slot frees up: %+v %v (ids %v)", third, err, ids)
	}
	for _, job := range []tenantBackupExportJob{running[1], third} {
		if _, err := (&TenantBackupService{}).executeExportJob(f.ctx, job); err != nil {
			t.Fatal(err)
		}
	}
}

// 到期或宽限期只读的租户仍能创建导出，把自己的数据带走。
func TestDataExportAllowsExpiredTenantsPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	f.exec(t, `UPDATE public.tenant SET expire_at=NOW()-INTERVAL '30 days', grace_days=0 WHERE id=$1`, f.tenant)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	dataExportCreate(t, owner)
}

// 角色有隐藏字段时不能导出也不能下载：导出包含所有字段，会绕过字段权限。
func TestDataExportRejectsCallersWithHiddenFieldsPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	f.runQueuedExport(t, id)
	hidden := f.user(t, f.tenant, dataExportAllCodes, `[]`)
	_, err := NewTenantDataExportService().Create(hidden)
	requireErrorContains(t, err, "隐藏字段")
	_, err = NewTenantDataExportService().Download(hidden, id)
	requireErrorContains(t, err, "隐藏字段")
}

// 导出文件是一个 zip：说明文件、每张表一个 JSONL 文件和全部附件原文件；密码哈希、MFA 密钥和令牌哈希不出现在任何文件里，
// 丢失的附件不影响导出，在说明文件里列出。
func TestDataExportArchiveContainsTablesAttachmentsAndNoSecretsPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	secrets := []string{
		fmt.Sprintf("$2a$10$exportPasswordHash%d", snowflake.GenID()),
		fmt.Sprintf("EXPORTMFASECRET%d", snowflake.GenID()),
		fmt.Sprintf("exporttokenhash%d", snowflake.GenID()),
	}
	f.exec(t, `INSERT INTO shared.admin_user (id,tenant_id,username,password,real_name,status,mfa_secret,mfa_enabled_at)
		VALUES ($1,$2,$3,$4,'带密钥的账号',1,$5,NOW())`, snowflake.GenID(), f.tenant, fmt.Sprintf("secret_%d", snowflake.GenID()), secrets[0], secrets[1])
	exportApp := snowflake.GenID()
	f.exec(t, `INSERT INTO shared.open_api_app (id,tenant_id,name,owner_type,status) VALUES ($1,$2,'导出测试应用','tenant','active')`, exportApp, f.tenant)
	f.exec(t, `INSERT INTO shared.open_api_token (id,tenant_id,app_id,name,token_key,secret_hash) VALUES ($1,$2,$3,'导出测试令牌',$4,$5)`,
		snowflake.GenID(), f.tenant, exportApp, fmt.Sprintf("tk%d", snowflake.GenID()), secrets[2])
	f.exec(t, `INSERT INTO shared.sys_login_log (id,tenant_id,username,device_hash,alert_reason)
		VALUES ($1,$2,'ordinary-login','private-device','both')`, snowflake.GenID(), f.tenant)
	f.exec(t, `INSERT INTO shared.tenant_member_login_log (id,tenant_id,username,device_hash,alert_reason)
		VALUES ($1,$2,'ordinary-login','private-device','both')`, snowflake.GenID(), f.tenant)
	// 系统安全提醒与普通商家公告同表。整包导出只允许商家公告及其收件记录。
	const privateText = "private-member-login-details"
	secrets = append(secrets, privateText)
	for _, source := range []string{"announcement", "system"} {
		notice, text, member := snowflake.GenID(), "merchant-news", 101
		if source == "system" {
			text, member = privateText, 102
		}
		f.exec(t, `INSERT INTO shared.tenant_member_notice (id,tenant_id,title,source_kind,content,status) VALUES ($1,$2,'inbox.login_alert_title',$3,$4,1)`,
			notice, f.tenant, source, text)
		f.exec(t, `INSERT INTO shared.tenant_member_notice_recipient (id,tenant_id,notice_id,member_id) VALUES ($1,$2,$3,$4)`,
			snowflake.GenID(), f.tenant, notice, member)
	}
	// 后台账号的个人安全通知与业务事件共表。公告与安全提醒同名、来源键同前缀也不应被过滤。
	for _, notice := range []struct {
		kind, key, text string
		user            int
	}{
		{"announcement", "security:ordinary", "ordinary-announcement", 201},
		{"task", "job-alert:11", "job-update", 202},
		{"system", "flow:11", "flow-update", 203},
		{"system", "login-alert:11", "private-admin-login", 301},
		{"system", "security:11", "private-account-change", 302},
		{"system", "account-mfa-reset:11", "private-mfa-reset", 303},
		{"system", "password-reset:11", "private-password-reset", 304},
	} {
		noticeID := snowflake.GenID()
		f.exec(t, `INSERT INTO shared.admin_notice (id,tenant_id,title,source_kind,source_key,content)
			VALUES ($1,$2,'inbox.login_alert_title',$3,$4,$5)`, noticeID, f.tenant, notice.kind, notice.key, notice.text)
		f.exec(t, `INSERT INTO shared.admin_notice_recipient (id,tenant_id,notice_id,user_id) VALUES ($1,$2,$3,$4)`,
			snowflake.GenID(), f.tenant, noticeID, notice.user)
	}
	content := []byte("attachment bytes for the data export")
	present := f.attachment(t, "合同.txt", content, true)
	missing := f.attachment(t, "lost-file.txt", []byte("gone"), false)

	id := dataExportCreate(t, owner)
	job := f.runQueuedExport(t, id)
	record := backupTestRecord(t, f.ctx, job)
	if record.Status != "success" || record.Size <= 0 || record.ExpiresAt == nil {
		t.Fatalf("the export must succeed with a size and an expiry, got %+v", record)
	}
	entries := readDataExportZip(t, record.Path)

	readme := string(entries["README.md"])
	for _, want := range []string{f.tenant, "不能用于恢复", "lost-file.txt", "shared.admin_user", "password"} {
		if !strings.Contains(readme, want) {
			t.Fatalf("README must mention %q:\n%s", want, readme)
		}
	}
	for _, name := range []string{"tables/public.tenant.jsonl", "tables/public.tenant_order.jsonl", "tables/shared.admin_user.jsonl", "tables/shared.sys_attachment.jsonl"} {
		if _, ok := entries[name]; !ok {
			t.Fatalf("%s is missing (entries %v)", name, entryNames(entries))
		}
		jsonLines(t, name, entries[name])
	}
	if tenants := jsonLines(t, "tables/public.tenant.jsonl", entries["tables/public.tenant.jsonl"]); len(tenants) != 1 || tenants[0]["id"] != f.tenant {
		t.Fatalf("the tenant row must be exported once, got %v", tenants)
	}
	users := jsonLines(t, "tables/shared.admin_user.jsonl", entries["tables/shared.admin_user.jsonl"])
	if len(users) != 2 {
		t.Fatalf("both tenant users must be exported, got %d", len(users))
	}
	for _, user := range users {
		for _, column := range []string{"password", "mfa_secret", "mfa_recovery_codes"} {
			if _, ok := user[column]; ok {
				t.Fatalf("stripped column %s is still present", column)
			}
		}
	}
	for _, name := range []string{"tables/shared.sys_login_log.jsonl", "tables/shared.tenant_member_login_log.jsonl"} {
		rows := jsonLines(t, name, entries[name])
		if len(rows) != 1 || rows[0]["username"] != "ordinary-login" {
			t.Fatalf("%s must keep ordinary login events", name)
		}
		for _, column := range []string{"device_hash", "alert_reason"} {
			if _, present := rows[0][column]; present {
				t.Errorf("%s must not expose %s", name, column)
			}
		}
	}
	for _, table := range []struct {
		name, field string
		want        []any
	}{
		{"tables/shared.admin_notice.jsonl", "content", []any{"ordinary-announcement", "job-update", "flow-update"}},
		{"tables/shared.admin_notice_recipient.jsonl", "user_id", []any{float64(201), float64(202), float64(203)}},
	} {
		rows := jsonLines(t, table.name, entries[table.name])
		if len(rows) != len(table.want) {
			t.Fatalf("%s must keep only ordinary announcements and business event deliveries, got %d rows", table.name, len(rows))
		}
		for i, want := range table.want {
			if rows[i][table.field] != want {
				t.Errorf("%s is missing an expected business record at row %d", table.name, i)
			}
		}
	}
	notices := "tables/shared.tenant_member_notice.jsonl"
	recipients := "tables/shared.tenant_member_notice_recipient.jsonl"
	if rows := jsonLines(t, notices, entries[notices]); len(rows) != 1 || rows[0]["content"] != "merchant-news" {
		t.Errorf("expected only the merchant announcement, got %d rows", len(rows))
	}
	if rows := jsonLines(t, recipients, entries[recipients]); len(rows) != 1 || rows[0]["member_id"] != float64(101) {
		t.Errorf("expected only the announcement recipient, got %d rows", len(rows))
	}
	attachment := entries[fmt.Sprintf("attachments/%d_合同.txt", present)]
	if !bytes.Equal(attachment, content) {
		t.Fatalf("attachment bytes must be copied as-is, got %q (entries %v)", attachment, entryNames(entries))
	}
	for name := range entries {
		if strings.HasPrefix(name, fmt.Sprintf("attachments/%d_", missing)) {
			t.Fatalf("a missing attachment must not produce an entry: %s", name)
		}
	}
	for name, data := range entries {
		for _, secret := range secrets {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("secret value leaked into %s", name)
			}
		}
	}
}

// jsonLines 把一个 JSONL 文件解成行：每行一个 JSON 对象，最后一行也以换行结尾。
func jsonLines(t *testing.T, name string, data []byte) []map[string]any {
	t.Helper()
	if len(data) > 0 && data[len(data)-1] != '\n' {
		t.Fatalf("%s must end with a newline", name)
	}
	var rows []map[string]any
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatalf("each line of %s must be a JSON object: %v", name, err)
		}
		rows = append(rows, row)
	}
	return rows
}

// 发起导出的人用英文界面：记录记下 en-US，后台生成的说明文件是英文；失败原因按查看人的语言读出。
func TestDataExportReadmeUsesTheRequesterLanguagePostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := bizctx.WithValues(f.user(t, f.tenant, dataExportAllCodes, `["*"]`), bizctx.Values{Language: string(i18n.EnUS)})
	id := dataExportCreate(t, owner)
	job := f.runQueuedExport(t, id)
	record := backupTestRecord(t, f.ctx, job)
	if record.Status != "success" || record.Language != string(i18n.EnUS) {
		t.Fatalf("the export must remember the requester language, got status=%s language=%q", record.Status, record.Language)
	}
	readme := string(readDataExportZip(t, record.Path)["README.md"])
	if !strings.Contains(readme, "cannot be used for restoring") || strings.Contains(readme, "不能用于恢复") {
		t.Fatalf("README must follow the requester language:\n%s", readme)
	}
	f.exec(t, `UPDATE public.tenant_backup_record SET status='failed', error='backup.data_export_failed' WHERE id=$1`, id)
	if got := dataExportList(t, owner); got.Items[0].Error != "The data export failed. Export again later." {
		t.Fatalf("the failure reason must be rendered for the viewer, got %q", got.Items[0].Error)
	}
}

// 过了保留期的导出由清理任务删除文件，记录标记为已过期，不能再下载。
func TestDataExportCleanupRemovesExpiredFilesPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	job := f.runQueuedExport(t, id)
	path := backupTestRecord(t, f.ctx, job).Path
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if err := NewTenantDataExportService().CleanupExpired(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("an export inside its retention period must be kept")
	}
	f.exec(t, `UPDATE public.tenant_backup_record SET expires_at=NOW()-INTERVAL '1 minute' WHERE id=$1`, id)
	if _, err := NewTenantDataExportService().Download(owner, id); err == nil || !strings.Contains(err.Error(), "过期") {
		t.Fatalf("an export past its retention period must not be downloaded: %v", err)
	}
	if err := NewTenantDataExportService().CleanupExpired(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the expired file must be deleted: %v", err)
	}
	if record := backupTestRecord(t, f.ctx, job); record.Status != "expired" {
		t.Fatalf("the record must be marked expired, got %s", record.Status)
	}
	if got := dataExportList(t, owner); got.Total != 1 || got.Items[0].Status != "expired" || got.Items[0].Downloadable {
		t.Fatalf("the list must show the expired export, got %+v", got)
	}
}

func readDataExportZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	entries := map[string][]byte{}
	for _, file := range reader.File {
		stream, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		_ = stream.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[file.Name] = data
	}
	return entries
}

func entryNames(entries map[string][]byte) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	return names
}

// 2026-12-16 维护人定：维护期间不导出。排队的导出在本租户维护期间不领取，维护解除后照常做完；别的租户在维护不影响。
// 修复前领取条件里的租户号列没带表名，指向了维护表自己：任何一个租户在维护，所有租户的导出都不领取。
func TestDataExportWaitsOnlyWhileItsOwnTenantIsInMaintenancePostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	other := pgtest.NewTenant(t)
	for _, tenant := range []string{other, f.tenant} {
		t.Cleanup(func() {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("end maintenance: %v", err)
			}
		})
	}
	if err := Default().SetManualMaintenance(f.ctx, other, true); err != nil {
		t.Fatal(err)
	}
	id := dataExportCreate(t, owner)
	if err := Default().SetManualMaintenance(f.ctx, f.tenant, true); err != nil {
		t.Fatal(err)
	}
	if job, err := (&TenantBackupService{}).claimDataExportJob(f.ctx); err != nil || job.id != "" {
		t.Fatalf("an export must wait while its tenant is in maintenance, claimed %q err=%v", job.id, err)
	}
	if err := Default().SetManualMaintenance(f.ctx, f.tenant, false); err != nil {
		t.Fatal(err)
	}
	f.runQueuedExport(t, id)
}

// 磁盘剩余空间不够时数据导出停下，记 backup.disk_space_low 等下一次重试。
func TestDataExportStopsWhenTheDiskIsAlmostFullPostgres(t *testing.T) {
	f := newDataExportFixture(t)
	owner := f.user(t, f.tenant, dataExportAllCodes, `["*"]`)
	id := dataExportCreate(t, owner)
	previous := resourceguard.DiskMinFreeBytes
	resourceguard.DiskMinFreeBytes = math.MaxUint64
	t.Cleanup(func() { resourceguard.DiskMinFreeBytes = previous })
	worker := &TenantBackupService{}
	job, err := worker.claimDataExportJob(f.ctx)
	if err != nil || job.id != id {
		t.Fatalf("claimed %q err=%v, want %q", job.id, err, id)
	}
	_, _ = worker.executeExportJob(f.ctx, job)
	if status, _, reason, _ := backupRecordState(t, id); status != "queued" || reason != "backup.disk_space_low" {
		t.Fatalf("a data export must stop when the disk is almost full, got status=%s reason=%q", status, reason)
	}
}
