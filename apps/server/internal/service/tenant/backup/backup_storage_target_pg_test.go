package backup

import (
	"context"
	"fmt"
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
	"github.com/gogf/gf/v2/os/gcfg"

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
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// fakeS3 记录收到的 PUT 请求路径，回复 200。
type fakeS3 struct {
	mu   sync.Mutex
	puts []string
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		f.mu.Lock()
		f.puts = append(f.puts, r.URL.Path)
		f.mu.Unlock()
	}
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.puts...)
}

// useBackupStorageTestConfig 让备份目录指向临时目录；出站地址策略永远不放行本机地址，上传改用普通客户端连本机的假对象存储。
func useBackupStorageTestConfig(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	adapter, err := gcfg.NewAdapterContent(fmt.Sprintf(`{"tenant":{"mode":"saas","backup":{"path":%q}}}`, root))
	if err != nil {
		t.Fatal(err)
	}
	previousAdapter, previousClient := g.Cfg().GetAdapter(), systemattachment.ObjectStorageHTTPClient
	g.Cfg().SetAdapter(adapter)
	systemattachment.ObjectStorageHTTPClient = func(context.Context) (*http.Client, error) { return &http.Client{}, nil }
	t.Cleanup(func() {
		g.Cfg().SetAdapter(previousAdapter)
		systemattachment.ObjectStorageHTTPClient = previousClient
	})
	return root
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
	root := useBackupStorageTestConfig(t)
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

	local := filepath.Join(root, tenantId+"-test.json")
	if err := os.WriteFile(local, []byte(`{}`), 0o600); err != nil {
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

	chooseBackupStorage(t, ctx, 0)
	localJob, err := TenantBackup().createExportJob(ctx, tenantBackupExportOptions{tenantId: tenantId, backupType: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if localRecord := loadBackupRecord(t, ctx, localJob.id); localRecord.StorageConfigId != 0 || localRecord.Driver != "local" {
		t.Fatalf("选本地目录时只存本地, got storage=%d driver=%s", localRecord.StorageConfigId, localRecord.Driver)
	}
}
