package attachment

import (
	"context"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemcsvio "vogo/internal/service/system/csvio"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/internal/test/uploadtest"
	"vogo/utility/snowflake"
)

// useTempDefaultStorage 把默认存储（本地）的目录临时换成 t.TempDir()，测试结束时恢复原目录和「已使用」标记，
// 上传不会写进数据目录。返回解析过符号链接的目录，与附件记录里的路径写法一致。
func useTempDefaultStorage(t *testing.T) string {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := context.Background()
	original, err := DefaultStorageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if original.Driver != "local" {
		t.Fatalf("the default storage must be local, got %q", original.Driver)
	}
	root := t.TempDir()
	if _, err := g.DB().Exec(ctx, "UPDATE public.sys_storage_config SET local_path=$1 WHERE id=$2", root, original.Id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "UPDATE public.sys_storage_config SET local_path=$1, in_use=$2 WHERE id=$3",
			original.LocalPath, original.InUse, original.Id); err != nil {
			t.Errorf("restore the default storage: %v", err)
		}
	})
	return canonicalDir(t, root)
}

// canonicalTempDir 返回一个解析过符号链接的临时目录（macOS 的临时目录在 /private 下）。
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	return canonicalDir(t, t.TempDir())
}

func canonicalDir(t *testing.T, dir string) string {
	t.Helper()
	canonical, err := CanonicalAttachmentPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}

// newQuotaTenant 建一个新租户，存储配额覆盖为 quotaMb（0 表示不限），不依赖套餐。
func newQuotaTenant(t *testing.T, quotaMb int64) string {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	if _, err := g.DB().Exec(context.Background(), "UPDATE public.tenant SET quota_max_storage=$2 WHERE id=$1", tenantID, quotaMb); err != nil {
		t.Fatal(err)
	}
	return tenantID
}

func uploadContext(tenantID string, userID int64) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: userID, Language: "zh-CN"})
}

func uploadFile(t *testing.T, name, content string) *multipart.FileHeader {
	t.Helper()
	var file *multipart.FileHeader
	gtest.C(t, func(gt *gtest.T) { file = uploadtest.File(gt, name, []byte(content)) })
	return file
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// filesUnder 列出目录下的全部文件。
func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// insertLocalAttachment 提交一个已上传完成的本地附件：文件写到 path，附件记录和上传完成时写下的定位快照（根目录 root）都已提交。
// path 原样记录，可以带 ..；附件随 pgtest.NewTenant 建的租户在测试结束时清理。
func insertLocalAttachment(t *testing.T, tenantID string, createdBy int64, root, path, content string) int64 {
	t.Helper()
	writeTestFile(t, filepath.Clean(path), content)
	mimeType, err := detectAttachmentContent(path, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	id := snowflake.GenID()
	object := &StoredAttachmentObject{Name: filepath.Base(path), Size: int64(len(content)), Ext: strings.TrimPrefix(filepath.Ext(path), "."),
		MimeType: mimeType, Driver: "local", Path: path}
	err = WithAttachmentTenantTransaction(context.Background(), tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(newStoredAttachmentRow(tenantID, id, createdBy, 0, object, false)).Insert(); err != nil {
			return err
		}
		return insertDeleteQueueItemTx(ctx, tx, tenantID, id, root, path, AttachmentQueueStatusDone, false)
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// insertDeleteQueueItemTx 写一条带本地定位快照的删除队列记录。
func insertDeleteQueueItemTx(ctx context.Context, tx gdb.TX, tenantID string, attachmentID int64, root, path, status string, purge bool) error {
	locator, err := EncodeAttachmentObjectLocator(AttachmentObjectLocator{Version: AttachmentLocatorVersion, Driver: "local", Path: path, LocalRoot: root})
	if err != nil {
		return err
	}
	_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{
		Id: snowflake.GenID(), TenantId: tenantID, AttachmentId: attachmentID, Driver: "local", Path: path, Url: locator, Status: status, PurgeRequested: purge,
	}).Insert()
	return err
}

func execTestSQL(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

// loadAttachmentRow 读出附件记录（含已删除的）；不存在时返回空记录。
func loadAttachmentRow(t *testing.T, tenantID string, id int64) gdb.Record {
	t.Helper()
	var row gdb.Record
	err := WithAttachmentTenantTransaction(context.Background(), tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		row, err = dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).One()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// deleteQueueRows 按附件编号返回租户的删除队列记录。
func deleteQueueRows(t *testing.T, tenantID string) map[int64]gdb.Record {
	t.Helper()
	var rows gdb.Result
	err := WithAttachmentTenantTransaction(context.Background(), tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		rows, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID}).
			Fields("attachment_id,driver,path,url,status,error,retry_count").All()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	byAttachment := make(map[int64]gdb.Record, len(rows))
	for _, row := range rows {
		byAttachment[row["attachment_id"].Int64()] = row
	}
	return byAttachment
}

// downloadToken 取出本地下载链接里的令牌。
func downloadToken(t *testing.T, signedURL string) string {
	t.Helper()
	parsed, err := url.Parse(signedURL)
	if err != nil || parsed.Path != localAttachmentDownloadRoute || parsed.Query().Get("token") == "" {
		t.Fatalf("want a local download link, got %q (%v)", signedURL, err)
	}
	return parsed.Query().Get("token")
}

func assertErrorKey(t *testing.T, err error, key string) {
	t.Helper()
	if message, ok := inputerror.Message(err); !ok || message.Key != key {
		t.Fatalf("want error %s, got %v", key, err)
	}
}

// assertStoredUpload 核对上传登记的文件：落在「存储根目录/租户/日期/附件编号.后缀」、内容不变；上传中的补偿记录已改为完成，
// 定位快照指向这个文件和存储根目录（否则清理任务会把它当中断的上传删掉文件）。返回文件路径。
func assertStoredUpload(t *testing.T, root, tenantID string, row gdb.Record, content string) string {
	t.Helper()
	id, path := row["id"].Int64(), row["path"].String()
	if filepath.Dir(filepath.Dir(path)) != filepath.Join(root, tenantID) || filepath.Base(path) != fmt.Sprintf("%d.%s", id, row["ext"].String()) {
		t.Fatalf("the file must be stored as <root>/<tenant>/<date>/<id>.<ext> under %s, got %s", root, path)
	}
	if stored, err := os.ReadFile(path); err != nil || string(stored) != content {
		t.Fatalf("the stored file must keep the content, got %q (%v)", stored, err)
	}
	queue := deleteQueueRows(t, tenantID)[id]
	if queue == nil || queue["status"].String() != AttachmentQueueStatusDone || queue["error"].String() != "" {
		t.Fatalf("the upload record must be marked done, got %v", queue)
	}
	locator, err := AttachmentLocatorFromSnapshot(queue["url"].String(), "local", path)
	if err != nil || locator.LocalRoot != root {
		t.Fatalf("the locator snapshot must point at the stored file under %s, got %+v (%v)", root, locator, err)
	}
	return path
}

// 文件管理的临时链接只签本租户、操作人数据范围内的文件：签出的本地下载链接能被下载接口解析到这个文件并按要求预览；
// 同租户别人上传的文件（操作人没有角色，只能看本人的）、别的租户的文件、系统生成的导出文件都拒绝签名；
// 改了令牌里的附件编号就换不到别的文件；请求没有租户时直接拒绝。
func TestSignUrlSignsOnlyTheActorsTenantAttachmentsPostgres(t *testing.T) {
	root := canonicalTempDir(t)
	tenantID, otherTenant := pgtest.NewTenant(t), pgtest.NewTenant(t)
	actor := bizfixture.InsertGalleryActor(t, tenantID)
	ownPath := filepath.Join(root, tenantID, "own.pdf")
	own := insertLocalAttachment(t, tenantID, actor, root, ownPath, "%PDF-1.4 own report")
	colleague := insertLocalAttachment(t, tenantID, snowflake.GenID(), root, filepath.Join(root, tenantID, "colleague.txt"), "colleague notes")
	foreign := insertLocalAttachment(t, otherTenant, actor, root, filepath.Join(root, otherTenant, "foreign.txt"), "foreign notes")
	generated := insertLocalAttachment(t, tenantID, actor, root, filepath.Join(root, tenantID, "export.txt"), "generated export")
	execTestSQL(t, "UPDATE shared.sys_attachment SET deleted_by=$2 WHERE id=$1", generated, SystemAttachmentDeleterID)
	ctx := uploadContext(tenantID, actor)

	before := time.Now().Unix()
	signed, err := Attachment().SignUrl(ctx, own, attachmentDispositionInline)
	if err != nil {
		t.Fatal(err)
	}
	if signed.ExpiresAt <= before || signed.ExpiresAt > time.Now().Unix()+300 {
		t.Fatalf("the link must expire within the default 300 seconds, expires at %d (now %d)", signed.ExpiresAt, before)
	}
	download, err := Attachment().ResolveLocalDownload(ctx, downloadToken(t, signed.URL))
	if err != nil || download.Path != ownPath || !strings.HasPrefix(download.Disposition, attachmentDispositionInline) {
		t.Fatalf("the signed link must open the own file inline, got %+v (%v)", download, err)
	}

	_, err = Attachment().SignUrl(ctx, colleague, "")
	assertErrorKey(t, err, "data_scope.denied")
	for name, id := range map[string]int64{"another tenant's file": foreign, "a generated export file": generated} {
		if denied, err := Attachment().SignUrl(ctx, id, ""); err == nil {
			t.Fatalf("%s must not be signed, got %+v", name, denied)
		}
	}
	_, err = Attachment().ResolveLocalDownload(ctx, retargetDownloadToken(t, downloadToken(t, signed.URL), colleague))
	assertErrorKey(t, err, "attachment.download_token_expired")
	_, err = Attachment().SignUrl(bizctx.WithValues(context.Background(), bizctx.Values{UserID: actor}), own, "")
	assertErrorKey(t, err, "attachment.tenant_context_required")
}

// 内部批量签名只签指定租户的附件：别的租户的编号、不存在的编号、非正数和重复的编号都不出现在结果里，也不报错；
// 每个链接都能被下载接口解析到对应的文件。租户为空直接拒绝。
func TestSignURLsForTenantSignsOnlyThatTenantsAttachmentsPostgres(t *testing.T) {
	root := canonicalTempDir(t)
	tenantID, otherTenant := pgtest.NewTenant(t), pgtest.NewTenant(t)
	paths := map[int64]string{}
	for _, name := range []string{"first.txt", "second.txt"} {
		path := filepath.Join(root, tenantID, name)
		paths[insertLocalAttachment(t, tenantID, snowflake.GenID(), root, path, "content of "+name)] = path
	}
	foreign := insertLocalAttachment(t, otherTenant, snowflake.GenID(), root, filepath.Join(root, otherTenant, "foreign.txt"), "foreign")
	ids := []int64{foreign, 0, -1, snowflake.GenID()}
	for id := range paths {
		ids = append(ids, id, id)
	}
	ctx := context.Background()

	signed, err := Attachment().SignURLsForTenant(ctx, tenantID, ids)
	if err != nil || len(signed) != len(paths) {
		t.Fatalf("only the tenant's own attachments must be signed, got %d links (%v)", len(signed), err)
	}
	for id, path := range paths {
		output := signed[id]
		if output == nil {
			t.Fatalf("attachment %d must be signed", id)
		}
		download, err := Attachment().ResolveLocalDownload(ctx, downloadToken(t, output.URL))
		if err != nil || download.Path != path {
			t.Fatalf("the link for %d must open %s, got %+v (%v)", id, path, download, err)
		}
	}
	if only, err := Attachment().SignURLsForTenant(ctx, tenantID, []int64{foreign}); err != nil || len(only) != 0 {
		t.Fatalf("another tenant's attachment must not be signed, got %v (%v)", only, err)
	}
	_, err = Attachment().SignURLsForTenant(ctx, " ", ids)
	assertErrorKey(t, err, "attachment.tenant_context_required")
}

// 删除队列逐条处理：上传失败留下的补偿记录删掉文件后标为完成；申请了永久删除的记录删掉文件后连同附件元数据一起清除；
// 定位到本租户目录以外的文件不删，记录留在处理中，累计重试次数并写下失败原因。
func TestProcessDeleteQueueRemovesFilesAndSettlesRecordsPostgres(t *testing.T) {
	root := canonicalTempDir(t)
	tenantID := pgtest.NewTenant(t)
	compensationPath := filepath.Join(root, tenantID, "interrupted.txt")
	purgePath := filepath.Join(root, tenantID, "purged.txt")
	outsidePath := filepath.Join(root, "another_tenant", "kept.txt")
	for _, path := range []string{compensationPath, purgePath, outsidePath} {
		writeTestFile(t, path, "queued file")
	}
	compensation, purged, outside := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
	err := WithAttachmentTenantTransaction(context.Background(), tenantID, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		if err := insertDeleteQueueItemTx(ctx, tx, tenantID, compensation, root, compensationPath, attachmentQueueStatusPending, false); err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: purged, TenantId: tenantID, Name: "purged.txt", Url: "", Size: 11,
			Driver: "local", Path: purgePath, CreatedBy: 1, DeletedBy: 1, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		if err := insertDeleteQueueItemTx(ctx, tx, tenantID, purged, root, purgePath, attachmentQueueStatusPending, true); err != nil {
			return err
		}
		return insertDeleteQueueItemTx(ctx, tx, tenantID, outside, root, outsidePath, attachmentQueueStatusPending, false)
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := Attachment().ProcessDeleteQueue(context.Background()); err != nil {
		t.Fatal(err)
	}

	if fileExists(compensationPath) || fileExists(purgePath) || !fileExists(outsidePath) {
		t.Fatalf("queued files must be deleted and the file outside the tenant kept: interrupted=%v purged=%v outside=%v",
			fileExists(compensationPath), fileExists(purgePath), fileExists(outsidePath))
	}
	queue := deleteQueueRows(t, tenantID)
	if row := queue[compensation]; row == nil || row["status"].String() != AttachmentQueueStatusDone || row["error"].String() != "" || row["retry_count"].Int() != 0 {
		t.Fatalf("the compensation record must be done, got %v", row)
	}
	if row := queue[purged]; row != nil || !loadAttachmentRow(t, tenantID, purged).IsEmpty() {
		t.Fatalf("a purged attachment must lose its queue record and metadata, queue=%v", row)
	}
	if row := queue[outside]; row == nil || row["status"].String() != attachmentQueueStatusProcessing || row["retry_count"].Int() != 1 ||
		row["error"].String() != "attachment.delete_queue_failed" {
		t.Fatalf("a refused deletion must stay processing with one retry and a reason, got %v", row)
	}
}

// 导出生成的 CSV 存进默认存储：文件落在租户目录下、内容不变；附件记录的租户、名称、大小、后缀、类型、上传人和存储配置正确，
// 从登记起就带系统生成标识（deleted_by 为 0）；不受上传后缀白名单限制（默认白名单没有 .csv）。
// 缺文件、负大小、空文件名直接拒绝，不写文件。
func TestStoreGeneratedCSVStoresTheExportFilePostgres(t *testing.T) {
	root := useTempDefaultStorage(t)
	tenantID := newQuotaTenant(t, 0)
	user := snowflake.GenID()
	ctx := uploadContext(tenantID, user)
	content := "id,name\n1,张三\n"
	source := filepath.Join(t.TempDir(), "export.csv")
	writeTestFile(t, source, content)
	download := &systemcsvio.CSVDownload{Path: source}

	id, err := Attachment().StoreGeneratedCSV(ctx, download, int64(len(content)), "用户导出.csv")
	if err != nil {
		t.Fatal(err)
	}
	row := loadAttachmentRow(t, tenantID, id)
	storage, err := DefaultStorageConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if row["tenant_id"].String() != tenantID || row["name"].String() != "用户导出.csv" || row["size"].Int() != len(content) ||
		row["ext"].String() != "csv" || row["mime_type"].String() != "text/csv; charset=utf-8" || row["driver"].String() != "local" ||
		row["created_by"].Int64() != user || row["storage_config_id"].Int64() != storage.Id {
		t.Fatalf("the export file must be recorded for the tenant with its size and type, got %v", row)
	}
	if row["deleted_by"].IsNil() || row["deleted_by"].Int64() != SystemAttachmentDeleterID || !row["deleted_at"].IsNil() {
		t.Fatalf("the export file must carry the system-generated marker from the start, got deleted_by=%v deleted_at=%v", row["deleted_by"], row["deleted_at"])
	}
	assertStoredUpload(t, root, tenantID, row, content)

	for _, bad := range []struct {
		download *systemcsvio.CSVDownload
		size     int64
		name     string
	}{{nil, 1, "a.csv"}, {download, -1, "a.csv"}, {download, 1, "  "}} {
		_, err := Attachment().StoreGeneratedCSV(ctx, bad.download, bad.size, bad.name)
		assertErrorKey(t, err, "export.file_invalid")
	}
	if files := filesUnder(t, root); len(files) != 1 {
		t.Fatalf("rejected exports must not be written, got %v", files)
	}
}

// 上传走完整流程：文件按「存储根目录/租户/日期/附件编号.后缀」落盘、内容不变；附件记录写上原文件名、大小、后缀、
// 按内容识别的类型、上传人和存储配置，不带系统生成标识；补偿记录改为完成；存储配置标为已使用（之后不能删除或改位置）。
func TestUploadStoresTheFileAndRecordsItPostgres(t *testing.T) {
	root := useTempDefaultStorage(t)
	tenantID := newQuotaTenant(t, 0)
	user := snowflake.GenID()
	content := "upload success content"

	id, err := Attachment().Upload(uploadContext(tenantID, user), &model.AttachmentUploadInput{File: uploadFile(t, "会议纪要.txt", content)})
	if err != nil {
		t.Fatal(err)
	}
	row := loadAttachmentRow(t, tenantID, id)
	storage, err := DefaultStorageConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if row["name"].String() != "会议纪要.txt" || row["size"].Int() != len(content) || row["ext"].String() != "txt" ||
		row["mime_type"].String() != "text/plain; charset=utf-8" || row["driver"].String() != "local" || row["created_by"].Int64() != user ||
		row["storage_config_id"].Int64() != storage.Id || !row["deleted_by"].IsNil() || !row["deleted_at"].IsNil() {
		t.Fatalf("the upload must be recorded with its name, size and detected type, got %v", row)
	}
	assertStoredUpload(t, root, tenantID, row, content)
	if !storage.InUse {
		t.Fatal("the storage used by an upload must be marked in use")
	}
}

// 存储配额按 MB 计：已用空间加上新文件（不足 1 MB 按 1 MB）超过配额时拒绝上传，不写文件、不留附件记录或补偿记录；
// 加上新文件正好等于配额时允许上传。
func TestUploadRejectsFilesBeyondTheStorageQuotaPostgres(t *testing.T) {
	root := useTempDefaultStorage(t)
	tenantID := newQuotaTenant(t, 1)
	used := snowflake.GenID()
	execTestSQL(t, "INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size) VALUES ($1, $2, 'used.bin', 'used', $3)", used, tenantID, 1<<20)
	ctx := uploadContext(tenantID, snowflake.GenID())
	content := "quota content"

	_, err := Attachment().Upload(ctx, &model.AttachmentUploadInput{File: uploadFile(t, "over-quota.txt", content)})
	assertErrorKey(t, err, "tenant.quota_exceeded")
	if files := filesUnder(t, root); len(files) != 0 {
		t.Fatalf("an upload beyond the quota must not be written, found %v", files)
	}
	if queue := deleteQueueRows(t, tenantID); len(queue) != 0 {
		t.Fatalf("an upload beyond the quota must leave no upload records, got %v", queue)
	}
	count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.sys_attachment WHERE tenant_id=$1", tenantID)
	if err != nil || count.Int() != 1 {
		t.Fatalf("an upload beyond the quota must not be recorded, attachments=%v (%v)", count, err)
	}

	execTestSQL(t, "DELETE FROM shared.sys_attachment WHERE id=$1", used)
	id, err := Attachment().Upload(ctx, &model.AttachmentUploadInput{File: uploadFile(t, "within-quota.txt", content)})
	if err != nil {
		t.Fatalf("an upload that fills the quota exactly must be accepted: %v", err)
	}
	assertStoredUpload(t, root, tenantID, loadAttachmentRow(t, tenantID, id), content)
}
