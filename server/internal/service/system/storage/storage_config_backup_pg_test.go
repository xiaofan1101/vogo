package storage

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// backupStorageTestContext 返回平台管理员上下文，测试结束时把备份存放位置恢复为本地目录。
func backupStorageTestContext(t *testing.T) context.Context {
	t.Helper()
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		if err := systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{systemconfig.TenantBackupStorageKey}}); err != nil {
			t.Errorf("reset backup storage: %v", err)
		}
	})
	return ctx
}

// fakeBackupProbe 把选存放位置时的连通性测试换成 probe，测试结束时恢复。
func fakeBackupProbe(t *testing.T, probe func(ctx context.Context, config systemattachment.StorageConfig) error) {
	t.Helper()
	previous := probeBackupStorage
	probeBackupStorage = probe
	t.Cleanup(func() { probeBackupStorage = previous })
}

func createTestStorage(t *testing.T, ctx context.Context, name, driver string, status int) int64 {
	t.Helper()
	input := model.StorageConfigCreateInput{Name: name, Driver: driver, Status: status}
	if driver == "local" {
		input.LocalPath = uploadTestDir(t)
	} else {
		input.Endpoint, input.Bucket, input.Region, input.AccessKey, input.SecretKey = "https://s3.example.com", "backups", "us-east-1", "AK", "SK"
	}
	id, err := New().Create(ctx, input)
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

func chooseBackupStorage(ctx context.Context, id int64) error {
	return systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{systemconfig.TenantBackupStorageKey: strconv.FormatInt(id, 10)}})
}

// 备份存放位置只能选存在、启用、通过连通性测试的对象存储；本地目录用「本地目录」选项，不选本地类型的存储配置。
func TestChoosingBackupStorageRequiresAnEnabledObjectStorageThatPassesTheProbePostgres(t *testing.T) {
	ctx := backupStorageTestContext(t)
	good := createTestStorage(t, ctx, "备份可用", "s3", consts.StatusEnabled)
	unreachable := createTestStorage(t, ctx, "备份不通", "oss", consts.StatusEnabled)
	disabled := createTestStorage(t, ctx, "备份停用", "s3", 2)
	local := createTestStorage(t, ctx, "本地附件", "local", consts.StatusEnabled)
	probed := 0
	fakeBackupProbe(t, func(_ context.Context, config systemattachment.StorageConfig) error {
		probed++
		if config.Id == unreachable {
			return errors.New("dial tcp: no such host")
		}
		return nil
	})

	for name, tc := range map[string]struct {
		id   int64
		want string
	}{
		"不存在":   {snowflake.GenID(), "不存在"},
		"已停用":   {disabled, "停用"},
		"本地类型":  {local, "对象存储"},
		"连通性失败": {unreachable, "连通性"},
	} {
		if err := chooseBackupStorage(ctx, tc.id); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: SaveSettings() = %v, want an error mentioning %q", name, err, tc.want)
		}
	}
	if err := systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{systemconfig.TenantBackupStorageKey: "abc"}}); err == nil || !strings.Contains(err.Error(), "存储配置") {
		t.Fatalf("不是数字 SaveSettings() = %v", err)
	}

	before := probed
	if err := chooseBackupStorage(ctx, good); err != nil {
		t.Fatalf("选启用且连得通的对象存储应当成功: %v", err)
	}
	if probed != before+1 {
		t.Fatal("保存前必须测试连通性")
	}
	if id, err := systemconfig.New().TenantBackupStorageConfigId(ctx); err != nil || id != good {
		t.Fatalf("TenantBackupStorageConfigId() = %d, %v; want %d", id, err, good)
	}
}

// 连通性测试期间存储配置被改了（换了 Bucket），测试结果不再代表保存的配置：拒绝保存。
func TestBackupStorageChangedDuringTheProbeIsRejectedPostgres(t *testing.T) {
	ctx := backupStorageTestContext(t)
	id := createTestStorage(t, ctx, "备份可用", "s3", consts.StatusEnabled)
	fakeBackupProbe(t, func(ctx context.Context, config systemattachment.StorageConfig) error {
		_, err := New().Update(ctx, model.StorageConfigUpdateInput{Id: config.Id, StorageConfigCreateInput: model.StorageConfigCreateInput{Name: config.Name, Driver: config.Driver, Endpoint: config.Endpoint, Bucket: "other-bucket", Region: config.Region, AccessKey: config.AccessKey, Status: consts.StatusEnabled}})
		return err
	})

	err := chooseBackupStorage(ctx, id)

	if err == nil || !strings.Contains(err.Error(), "测试期间") {
		t.Fatalf("SaveSettings() = %v, want a changed-during-probe error", err)
	}
	if selected, err := systemconfig.New().TenantBackupStorageConfigId(ctx); err != nil || selected != 0 {
		t.Fatalf("没有保存时仍是本地目录, got %d, %v", selected, err)
	}
}

// 停用存储配置和把它选为备份存放位置同时发生时，后提交的一方看到先提交的结果：
// 停用先拿到行锁并提交，选它的保存要等锁，然后看到已停用而失败，不会出现「选中了已停用的存储」。
func TestChoosingBackupStorageWaitsForAConcurrentDisablePostgres(t *testing.T) {
	ctx := backupStorageTestContext(t)
	id := createTestStorage(t, ctx, "备份可用", "s3", consts.StatusEnabled)
	fakeBackupProbe(t, func(context.Context, systemattachment.StorageConfig) error { return nil })

	tx, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("SELECT id FROM public.sys_storage_config WHERE id=$1 FOR UPDATE", id); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE public.sys_storage_config SET status=2 WHERE id=$1", id); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- chooseBackupStorage(ctx, id) }()
	select {
	case err := <-result:
		_ = tx.Rollback()
		t.Fatalf("选存放位置必须等停用的事务结束，却先返回了 %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "停用") {
			t.Fatalf("停用提交后选它必须失败, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("选存放位置一直没有返回")
	}
	if selected, err := systemconfig.New().TenantBackupStorageConfigId(ctx); err != nil || selected != 0 {
		t.Fatalf("不能选中已停用的存储, got %d, %v", selected, err)
	}
}

// 被选为租户备份存放位置的存储配置不能停用、不能删除，要先在系统配置里改选；改选后就能停用。
func TestStorageChosenForBackupsCannotBeDisabledOrDeletedPostgres(t *testing.T) {
	ctx := backupStorageTestContext(t)
	id := createTestStorage(t, ctx, "备份 S3", "s3", consts.StatusEnabled)
	fakeBackupProbe(t, func(context.Context, systemattachment.StorageConfig) error { return nil })
	if err := chooseBackupStorage(ctx, id); err != nil {
		t.Fatal(err)
	}

	input := model.StorageConfigUpdateInput{Id: id, StorageConfigCreateInput: model.StorageConfigCreateInput{Name: "备份 S3", Driver: "s3", Endpoint: "https://s3.example.com", Bucket: "backups", Region: "us-east-1", AccessKey: "AK", Status: 2}}
	if _, err := New().Update(ctx, input); err == nil || !strings.Contains(err.Error(), "备份") {
		t.Fatalf("停用备份存放位置 Edit() = %v, want a backup error", err)
	}
	if err := New().Delete(ctx, id); err == nil || !strings.Contains(err.Error(), "备份") {
		t.Fatalf("删除备份存放位置 Delete() = %v, want a backup error", err)
	}

	if err := systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Reset: []string{systemconfig.TenantBackupStorageKey}}); err != nil {
		t.Fatal(err)
	}
	if _, err := New().Update(ctx, input); err != nil {
		t.Fatalf("改选本地目录后应当能停用: %v", err)
	}
}
