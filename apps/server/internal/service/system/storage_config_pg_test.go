package system

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
)

const testStorageSecretKey = "0123456789abcdef0123456789abcdef"

func storageItem(items []model.StorageConfigItem, id int64) (model.StorageConfigItem, bool) {
	for _, item := range items {
		if item.Id == id {
			return item, true
		}
	}
	return model.StorageConfigItem{}, false
}

func TestStorageConfigKeepsSecretsAndGuardsUsedConfigsPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", testStorageSecretKey)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		input := model.StorageConfigEditInput{Name: "测试 S3", Driver: "s3", Endpoint: "https://s3.example.com", Bucket: "files", Region: "us-east-1", AccessKey: "AK", SecretKey: "SK", Status: 1}
		id, err := StorageConfig().Edit(ctx, input)
		if err != nil {
			return err
		}
		stored, err := dbmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where("id", id).Value("secret_cipher")
		if err != nil {
			return err
		}
		if stored.String() == "" || strings.Contains(stored.String(), "SK") {
			t.Fatalf("secret must be stored encrypted, got %q", stored.String())
		}
		items, err := StorageConfig().List(ctx)
		if err != nil {
			return err
		}
		if item, ok := storageItem(items, id); !ok || !item.HasSecret {
			t.Fatalf("list must show that a secret is saved without returning it, got %+v", item)
		}

		// 不填密钥保存时保留原密钥。
		input.Id, input.SecretKey, input.Name = id, "", "测试 S3（改名）"
		if _, err := StorageConfig().Edit(ctx, input); err != nil {
			return err
		}
		config, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if config.SecretKey != "SK" || config.Name != "测试 S3（改名）" {
			t.Fatalf("saving without a secret must keep the stored one, got %+v", config)
		}

		if err := StorageConfig().SetDefault(ctx, id); err != nil {
			return err
		}
		current, err := defaultStorageConfig(ctx)
		if err != nil || current.Id != id {
			t.Fatalf("new uploads must use the chosen default, got %+v %v", current, err)
		}
		if err := StorageConfig().Delete(ctx, id); err == nil || !strings.Contains(err.Error(), "默认") {
			t.Fatalf("the default config cannot be deleted, got %v", err)
		}
		if err := StorageConfig().SetDefault(ctx, 1); err != nil {
			return err
		}

		if err := markStorageConfigInUseTx(ctx, tx, config); err != nil {
			return err
		}
		if err := StorageConfig().Delete(ctx, id); err == nil || !strings.Contains(err.Error(), "已有附件") {
			t.Fatalf("a config used by attachments cannot be deleted, got %v", err)
		}
		input.Bucket = "other"
		if _, err := StorageConfig().Edit(ctx, input); err == nil || !strings.Contains(err.Error(), "存储位置") {
			t.Fatalf("a used config cannot move its storage location, got %v", err)
		}

		for _, invalid := range []model.StorageConfigEditInput{
			{Name: "OSS", Driver: "oss", Endpoint: "https://oss.example.com", Bucket: "b", Status: 1},
			{Name: "S3", Driver: "s3", Endpoint: "ftp://s3.example.com", Bucket: "b", Status: 1},
			{Name: "本地", Driver: "local", Status: 1},
		} {
			if _, err := StorageConfig().Edit(ctx, invalid); err == nil {
				t.Fatalf("invalid storage config must be rejected: %+v", invalid)
			}
		}
		return nil
	})
}

func TestStorageConfigConnectivityForLocalDirectoryPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", testStorageSecretKey)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root := t.TempDir()
		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "临时目录", Driver: "local", LocalPath: root, Status: 1})
		if err != nil {
			return err
		}
		if err := StorageConfig().Test(ctx, id); err != nil {
			t.Fatalf("a writable directory must pass the connectivity test: %v", err)
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() != storageProbeDir {
				t.Fatalf("connectivity test must clean up its probe files, found %s", entry.Name())
			}
			left, _ := os.ReadDir(filepath.Join(root, entry.Name()))
			if len(left) != 0 {
				t.Fatalf("connectivity test left probe files behind: %v", left)
			}
		}

		file := filepath.Join(root, "not-a-dir")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			return err
		}
		broken, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "坏目录", Driver: "local", LocalPath: file, Status: 1})
		if err != nil {
			return err
		}
		if err := StorageConfig().Test(ctx, broken); err == nil {
			t.Fatal("a path that is not a directory must fail the connectivity test")
		}
		return nil
	})
}

func TestAttachmentsUseTheirRecordedStorageConfigPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", testStorageSecretKey)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root := t.TempDir()
		driver, err := attachmentDriverFor(storageConfig{Id: 77, Driver: "local", LocalPath: root})
		if err != nil {
			return err
		}
		source := attachmentUploadSource{name: "a.txt", size: 3, mimeType: "text/plain", open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("abc")), nil
		}}
		object, locator, err := driver.Plan(ctx, "default", 1, source)
		if err != nil {
			return err
		}
		canonicalRoot, err := canonicalAttachmentPath(root)
		if err != nil {
			return err
		}
		if locator.CredentialRef != storageCredentialRef(77) || locator.LocalRoot != canonicalRoot || !strings.HasPrefix(object.Path, canonicalRoot) {
			t.Fatalf("local upload must be planned inside its storage config, got %+v %+v", locator, object)
		}

		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "OSS", Driver: "oss", Endpoint: "https://oss.example.com", Bucket: "files", AccessKey: "OSS-AK", SecretKey: "OSS-SK", Status: 1})
		if err != nil {
			return err
		}
		creds, err := resolveStorageCredentials(ctx, AttachmentObjectLocator{CredentialRef: storageCredentialRef(id)})
		if err != nil {
			return err
		}
		if creds.AccessKey != "OSS-AK" || creds.SecretKey != "OSS-SK" {
			t.Fatalf("download and delete must use the recorded storage credentials, got %+v", creds)
		}
		if _, err := resolveStorageCredentials(ctx, AttachmentObjectLocator{CredentialRef: "server-config:upload.oss"}); err == nil {
			t.Fatal("a locator without a storage config must be rejected")
		}
		return nil
	})
}

// 上传先写文件、后记录配置已被使用；这期间配置被改位置或删除，这次上传必须失败，由补偿队列清理已写入的文件。
func TestMarkingStorageInUseRejectsConfigChangedDuringUploadPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", testStorageSecretKey)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "上传中", Driver: "local", LocalPath: t.TempDir(), Status: 1})
		if err != nil {
			return err
		}
		snapshot, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Id: id, Name: "上传中", Driver: "local", LocalPath: t.TempDir(), Status: 1}); err != nil {
			return err
		}
		if err := markStorageConfigInUseTx(ctx, tx, snapshot); err == nil {
			t.Fatal("an upload must not be recorded against a config whose location changed meanwhile")
		}
		current, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := markStorageConfigInUseTx(ctx, tx, current); err != nil {
			return err
		}

		removed, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "将删除", Driver: "local", LocalPath: t.TempDir(), Status: 1})
		if err != nil {
			return err
		}
		removedSnapshot, err := loadStorageConfigTx(ctx, tx, removed)
		if err != nil {
			return err
		}
		if err := StorageConfig().Delete(ctx, removed); err != nil {
			return err
		}
		if err := markStorageConfigInUseTx(ctx, tx, removedSnapshot); err == nil {
			t.Fatal("an upload must not be recorded against a deleted config")
		}
		return nil
	})
}

// 编辑、删除、设默认先锁住配置行，与上传记录「已使用」互相等待，不会各自读到旧状态。
func TestStorageConfigChangesLockTheConfigRow(t *testing.T) {
	source := sourcecheck.Read(t, "storage_config.go")
	for _, name := range []string{"loadStorageConfigTx", "markStorageConfigInUseTx"} {
		if body := sourcecheck.FunctionBody(t, source, name); !strings.Contains(body, "LockUpdate()") {
			t.Fatalf("%s must lock the config row", name)
		}
	}
}
