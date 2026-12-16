package backup

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	systemstorage "vogo/internal/service/system/storage"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// fakeS3 记录收到的整个上传（PUT）的路径和分片上传的每一片，回复 200；分片上传按 S3 的格式回复编号、ETag 和合并结果。
type fakeS3 struct {
	mu        sync.Mutex
	puts      []string
	parts     []int64
	completed int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	query := r.URL.Query()
	switch {
	case r.Method == http.MethodPost && query.Has("uploads"):
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><InitiateMultipartUploadResult><Bucket>backups</Bucket><Key>k</Key><UploadId>upload-1</UploadId></InitiateMultipartUploadResult>`)
		return
	case r.Method == http.MethodPut && query.Has("partNumber"):
		size, _ := io.Copy(io.Discard, r.Body)
		f.parts = append(f.parts, size)
		w.Header().Set("ETag", `"etag-`+query.Get("partNumber")+`"`)
	case r.Method == http.MethodPost && query.Has("uploadId"):
		f.completed++
		_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><CompleteMultipartUploadResult><Location>l</Location><Bucket>backups</Bucket><Key>k</Key><ETag>"done"</ETag></CompleteMultipartUploadResult>`)
		return
	case r.Method == http.MethodPut:
		f.puts = append(f.puts, r.URL.Path)
	}
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.puts...)
}

// useLoopbackObjectStorageClient 让上传改用普通客户端连本机的假对象存储：出站地址策略永远不放行本机地址。
// 备份目录不用配置：它固定在数据目录的 backups/ 下，测试二进制里数据目录是临时目录（见 datadir.Root）。
func useLoopbackObjectStorageClient(t *testing.T) {
	t.Helper()
	previous := systemattachment.ObjectStorageHTTPClient
	systemattachment.ObjectStorageHTTPClient = func(context.Context) (*http.Client, error) { return &http.Client{}, nil }
	t.Cleanup(func() { systemattachment.ObjectStorageHTTPClient = previous })
}

func createBackupS3Config(t *testing.T, ctx context.Context, name, endpoint string) int64 {
	t.Helper()
	id, err := systemstorage.StorageConfig().Edit(ctx, model.StorageConfigEditInput{
		Name: name, Driver: "s3", Endpoint: endpoint, Bucket: "backups", Region: "us-east-1", AccessKey: "AK", SecretKey: "SK", Status: consts.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.sys_storage_config WHERE id=$1", id); err != nil {
			t.Errorf("cleanup storage config: %v", err)
		}
	})
	return id
}

// chooseBackupStorage 直接写入备份存放位置：页面保存时的连通性测试连不上本机的假对象存储（出站策略不放行本机地址），
// 那部分由 system 包的测试覆盖。0 表示恢复为本地目录。
func chooseBackupStorage(t *testing.T, ctx context.Context, id int64) {
	t.Helper()
	if id == 0 {
		if err := systemconfig.Config().SaveSettings(ctx, model.ConfigSaveInput{Reset: []string{systemconfig.TenantBackupStorageKey}}); err != nil {
			t.Fatal(err)
		}
		return
	}
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		def, _ := systemconfig.DefinitionFor(systemconfig.TenantBackupStorageKey)
		return systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{
			TenantId: consts.DefaultTenantId, Key: def.Key, Value: strconv.FormatInt(id, 10), Name: i18n.Text(i18n.Default, systemconfig.NameKey(def.Key), nil), Group: def.Group, Type: string(def.Kind),
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func loadBackupRecord(t *testing.T, ctx context.Context, id string) entity.TenantBackupRecord {
	t.Helper()
	var record entity.TenantBackupRecord
	if err := pgmodel.Public(ctx, dao.TenantBackupRecord).Where(do.TenantBackupRecord{Id: id}).Scan(&record); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE id=$1", id); err != nil {
			t.Errorf("cleanup backup record: %v", err)
		}
	})
	return record
}

// 新备份按创建时系统配置选中的存放位置记录存储配置，上传到那里；之后改选别的存储，
// 这条备份的下载仍然指向当初的存储。选中的存储配置一被备份引用就标记为已使用，不能再删除。
func TestBackupsUseTheStorageChosenWhenCreatedPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLoopbackObjectStorageClient(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() { chooseBackupStorage(t, ctx, 0) })
	first, second := &fakeS3{}, &fakeS3{}
	firstServer, secondServer := httptest.NewServer(first), httptest.NewServer(second)
	t.Cleanup(firstServer.Close)
	t.Cleanup(secondServer.Close)
	firstId := createBackupS3Config(t, ctx, "备份一", firstServer.URL)
	secondId := createBackupS3Config(t, ctx, "备份二", secondServer.URL)
	tenantId := fmt.Sprintf("bkst_%d", snowflake.GenID()%1_000_000_000)

	chooseBackupStorage(t, ctx, firstId)
	job, err := TenantBackup().createExportJob(ctx, tenantBackupExportOptions{tenantId: tenantId, backupType: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	record := loadBackupRecord(t, ctx, job.id)
	if record.StorageConfigId != firstId || record.Driver != "s3" {
		t.Fatalf("备份要记下创建时的存放位置, got storage=%d driver=%s", record.StorageConfigId, record.Driver)
	}
	if err := systemstorage.StorageConfig().Delete(ctx, firstId); err == nil {
		t.Fatal("已被备份引用的存储配置不能删除")
	}

	// 待上传的备份文件放在测试临时目录：上传只读这个文件，不检查它在不在备份目录里。
	local := filepath.Join(t.TempDir(), tenantId+"-test.zip")
	if err := os.WriteFile(local, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	stored, err := syncTenantBackupObject(ctx, tenantId, local, job.storageConfigId)
	if err != nil {
		t.Fatal(err)
	}
	if puts := first.received(); len(puts) != 1 || !strings.HasSuffix(puts[0], "/backups/"+stored.ObjectKey) || len(second.received()) != 0 {
		t.Fatalf("备份要上传到创建时选中的存储, first=%v second=%v", puts, second.received())
	}

	chooseBackupStorage(t, ctx, secondId)
	transfer, err := resolveTenantBackupTransfer(ctx, tenantBackupTransferRecord{
		TenantId: tenantId, Status: "success", Driver: "s3", Path: local, ObjectKey: stored.ObjectKey, StorageConfigId: firstId,
	}, filepath.Base(local))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(transfer.Url, firstServer.URL+"/") {
		t.Fatalf("改选存储后，旧备份仍从当初的存储下载, got %s", transfer.Url)
	}

	// 同一租户同时只能有一个排队的备份：先把上一份标成做完。
	if _, err := g.DB().Exec(ctx, "UPDATE public.tenant_backup_record SET status='success', finished_at=NOW() WHERE id=$1", job.id); err != nil {
		t.Fatal(err)
	}
	chooseBackupStorage(t, ctx, 0)
	localJob, err := TenantBackup().createExportJob(ctx, tenantBackupExportOptions{tenantId: tenantId, backupType: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if localRecord := loadBackupRecord(t, ctx, localJob.id); localRecord.StorageConfigId != 0 || localRecord.Driver != "local" {
		t.Fatalf("选本地目录时只存本地, got storage=%d driver=%s", localRecord.StorageConfigId, localRecord.Driver)
	}
}

// 超过存储一次 PUT 上限的备份文件分片上传：按分片大小切片依次上传，再合并；超过最多片数时上传前报文件太大。
func TestLargeBackupsUseMultipartUploadPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	useLoopbackObjectStorageClient(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	store := &fakeS3{}
	server := httptest.NewServer(store)
	t.Cleanup(server.Close)
	configId := createBackupS3Config(t, ctx, "分片上传", server.URL)
	previousLimit, previousPart := tenantBackupSinglePutLimit, tenantBackupPartSize
	tenantBackupSinglePutLimit = func(string) int64 { return 1000 }
	tenantBackupPartSize = 1024
	t.Cleanup(func() { tenantBackupSinglePutLimit, tenantBackupPartSize = previousLimit, previousPart })
	tenantId := fmt.Sprintf("bkmp_%d", snowflake.GenID()%1_000_000_000)

	local := filepath.Join(t.TempDir(), tenantId+"-test.zip")
	if err := os.WriteFile(local, bytes.Repeat([]byte("z"), 2600), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := syncTenantBackupObject(ctx, tenantId, local, configId); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(store.parts) != "[1024 1024 552]" || store.completed != 1 || len(store.puts) != 0 {
		t.Fatalf("a file over the single PUT limit must be uploaded in parts, got parts=%v completed=%d puts=%v", store.parts, store.completed, store.puts)
	}

	tenantBackupPartSize = 1 << 20
	tooLarge := filepath.Join(t.TempDir(), tenantId+"-large.zip")
	file, err := os.Create(tooLarge)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(tenantBackupPartSize*tenantBackupMaxParts + 1); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	_, err = syncTenantBackupObject(ctx, tenantId, tooLarge, configId)
	if e := bizfixture.ExpectClientError(err, "storage.object_too_large"); e != nil {
		t.Fatal(e)
	}
}
