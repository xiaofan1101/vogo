package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/datadir"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/sourcecheck"
)

// newUploadTestDir 在数据目录的 upload/ 下建一个空子目录，返回本地存储配置里要填的相对路径和它的绝对路径。
func newUploadTestDir(t *testing.T) (string, string) {
	t.Helper()
	uploadRoot, err := datadir.Ensure(datadir.Upload)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(uploadRoot, "storage-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Base(dir), dir
}

// uploadTestDir 和 newUploadTestDir 一样，只返回相对路径。
func uploadTestDir(t *testing.T) string {
	t.Helper()
	rel, _ := newUploadTestDir(t)
	return rel
}

func storageItem(items []model.StorageConfigItem, id int64) (model.StorageConfigItem, bool) {
	for _, item := range items {
		if item.Id == id {
			return item, true
		}
	}
	return model.StorageConfigItem{}, false
}

func TestStorageConfigKeepsSecretsAndGuardsUsedConfigsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		input := model.StorageConfigEditInput{Name: "测试 S3", Driver: "s3", Endpoint: "https://s3.example.com", Bucket: "files", Region: "us-east-1", AccessKey: "AK", SecretKey: "SK", Status: 1}
		id, err := StorageConfig().Edit(ctx, input)
		if err != nil {
			return err
		}
		stored, err := pgmodel.PublicTX(ctx, tx, dao.SysStorageConfig).Where("id", id).Value("secret_cipher")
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

		// 设为默认要先通过连通性测试，这里用本地临时目录代替无法访问的 S3。
		local, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "本地默认", Driver: "local", LocalPath: uploadTestDir(t), Status: 1})
		if err != nil {
			return err
		}
		if err := StorageConfig().SetDefault(ctx, local); err != nil {
			return err
		}
		current, err := systemattachment.DefaultStorageConfig(ctx)
		if err != nil || current.Id != local {
			t.Fatalf("new uploads must use the chosen default, got %+v %v", current, err)
		}
		if err := StorageConfig().Delete(ctx, local); err == nil || !strings.Contains(err.Error(), "默认") {
			t.Fatalf("the default config cannot be deleted, got %v", err)
		}

		if err := systemattachment.MarkStorageConfigInUseTx(ctx, tx, config); err != nil {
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

// 腾讯云 COS、阿里云 OSS 必须填 Region（SDK 签名要用存储桶所在地域，不能用默认的 us-east-1）和 AccessKey、SecretKey；
// UCloud US3 必须填 AccessKey、SecretKey，Region 不填时用默认值。两种存储都按填写的内容保存。
func TestStorageConfigCloudVendorRulesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		cos := model.StorageConfigEditInput{Name: "腾讯云", Driver: "cos", Endpoint: "https://cos.ap-guangzhou.myqcloud.com",
			Bucket: "files-1250000000", Region: "ap-guangzhou", AccessKey: "AK", SecretKey: "SK", Status: 1}
		us3 := model.StorageConfigEditInput{Name: "UCloud", Driver: "us3", Endpoint: "https://s3-cn-bj.ufileos.com",
			Bucket: "files", AccessKey: "AK", SecretKey: "SK", Status: 1}
		noRegion, noCOSKeys, noUS3Keys := cos, cos, us3
		noRegion.Region = ""
		ossNoRegion := model.StorageConfigEditInput{Name: "阿里云", Driver: "oss", Endpoint: "https://oss-cn-hangzhou.aliyuncs.com",
			Bucket: "files", AccessKey: "AK", SecretKey: "SK", Status: 1}
		noCOSKeys.SecretKey = ""
		noUS3Keys.AccessKey = ""
		for _, test := range []struct {
			input model.StorageConfigEditInput
			key   string
		}{
			{noRegion, "storage.region_required"},
			{ossNoRegion, "storage.region_required"},
			{noCOSKeys, "storage.keys_required"},
			{noUS3Keys, "storage.keys_required"},
		} {
			_, err := StorageConfig().Edit(ctx, test.input)
			if message, ok := inputerror.Message(err); !ok || message.Key != test.key {
				t.Fatalf("%s %+v must be rejected with %s, got %v", test.input.Driver, test.input, test.key, err)
			}
		}
		for _, input := range []model.StorageConfigEditInput{cos, us3} {
			id, err := StorageConfig().Edit(ctx, input)
			if err != nil {
				t.Fatalf("%s must be saved, got %v", input.Driver, err)
			}
			list, err := StorageConfig().List(ctx)
			if err != nil {
				return err
			}
			item, ok := storageItem(list, id)
			wantRegion := map[string]string{"cos": "ap-guangzhou", "us3": defaultStorageRegion}[input.Driver]
			if !ok || item.Driver != input.Driver || item.Region != wantRegion || !item.HasSecret {
				t.Fatalf("%s saved as %+v", input.Driver, item)
			}
		}
		return nil
	})
}

func TestStorageConfigConnectivityForLocalDirectoryPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rel, root := newUploadTestDir(t)
		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "临时目录", Driver: "local", LocalPath: rel, Status: 1})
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
		broken, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "坏目录", Driver: "local", LocalPath: filepath.Join(rel, "not-a-dir"), Status: 1})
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
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root := t.TempDir()
		driver, err := systemattachment.AttachmentDriverFor(systemattachment.StorageConfig{Id: 77, Driver: "local", LocalPath: root})
		if err != nil {
			return err
		}
		source := systemattachment.AttachmentUploadSource{Name: "a.txt", Size: 3, MimeType: "text/plain", Open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("abc")), nil
		}}
		object, locator, err := driver.Plan(ctx, "default", 1, source)
		if err != nil {
			return err
		}
		canonicalRoot, err := systemattachment.CanonicalAttachmentPath(root)
		if err != nil {
			return err
		}
		if locator.CredentialRef != systemattachment.StorageCredentialRef(77) || locator.LocalRoot != canonicalRoot || !strings.HasPrefix(object.Path, canonicalRoot) {
			t.Fatalf("local upload must be planned inside its storage config, got %+v %+v", locator, object)
		}

		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "OSS", Driver: "oss", Endpoint: "https://oss.example.com", Bucket: "files", Region: "cn-hangzhou", AccessKey: "OSS-AK", SecretKey: "OSS-SK", Status: 1})
		if err != nil {
			return err
		}
		creds, err := systemattachment.ResolveStorageCredentials(ctx, systemattachment.AttachmentObjectLocator{CredentialRef: systemattachment.StorageCredentialRef(id)})
		if err != nil {
			return err
		}
		if creds.AccessKey != "OSS-AK" || creds.SecretKey != "OSS-SK" {
			t.Fatalf("download and delete must use the recorded storage credentials, got %+v", creds)
		}
		if _, err := systemattachment.ResolveStorageCredentials(ctx, systemattachment.AttachmentObjectLocator{CredentialRef: "server-config:upload.oss"}); err == nil {
			t.Fatal("a locator without a storage config must be rejected")
		}
		return nil
	})
}

// 上传先写文件、后记录配置已被使用；这期间配置被改位置或删除，这次上传必须失败，由补偿队列清理已写入的文件。
func TestMarkingStorageInUseRejectsConfigChangedDuringUploadPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "上传中", Driver: "local", LocalPath: uploadTestDir(t), Status: 1})
		if err != nil {
			return err
		}
		snapshot, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Id: id, Name: "上传中", Driver: "local", LocalPath: uploadTestDir(t), Status: 1}); err != nil {
			return err
		}
		if err := systemattachment.MarkStorageConfigInUseTx(ctx, tx, snapshot); err == nil {
			t.Fatal("an upload must not be recorded against a config whose location changed meanwhile")
		}
		current, err := loadStorageConfigTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := systemattachment.MarkStorageConfigInUseTx(ctx, tx, current); err != nil {
			return err
		}

		removed, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "将删除", Driver: "local", LocalPath: uploadTestDir(t), Status: 1})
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
		if err := systemattachment.MarkStorageConfigInUseTx(ctx, tx, removedSnapshot); err == nil {
			t.Fatal("an upload must not be recorded against a deleted config")
		}
		return nil
	})
}

// 编辑、删除、设默认先锁住配置行，与上传记录「已使用」互相等待，不会各自读到旧状态。
func TestStorageConfigChangesLockTheConfigRow(t *testing.T) {
	for file, name := range map[string]string{"storage_config.go": "loadStorageConfigTx", "../attachment/storage_store.go": "MarkStorageConfigInUseTx"} {
		if body := sourcecheck.FunctionBody(t, sourcecheck.Read(t, file), name); !strings.Contains(body, "LockUpdate()") {
			t.Fatalf("%s must lock the config row", name)
		}
	}
}

// 默认配置决定所有租户的新上传，不能把连不通的配置设为默认，也不能把默认配置改成连不通的设置。
func TestDefaultStorageMustPassConnectivityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		before, err := systemattachment.DefaultStorageConfig(ctx)
		if err != nil {
			return err
		}
		dirRel, dirAbs := newUploadTestDir(t)
		notADir := filepath.Join(dirRel, "file")
		if err := os.WriteFile(filepath.Join(dirAbs, "file"), []byte("x"), 0o600); err != nil {
			return err
		}
		broken, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "坏目录", Driver: "local", LocalPath: notADir, Status: 1})
		if err != nil {
			return err
		}
		if err := StorageConfig().SetDefault(ctx, broken); err == nil || !strings.Contains(err.Error(), "连通性") {
			return fmt.Errorf("a config that fails the connectivity test must not become the default, got %v", err)
		}
		if current, err := systemattachment.DefaultStorageConfig(ctx); err != nil || current.Id != before.Id {
			return fmt.Errorf("the default must stay unchanged, got %+v %v", current, err)
		}

		good, err := StorageConfig().Edit(ctx, model.StorageConfigEditInput{Name: "好目录", Driver: "local", LocalPath: uploadTestDir(t), Status: 1})
		if err != nil {
			return err
		}
		if err := StorageConfig().SetDefault(ctx, good); err != nil {
			return err
		}
		_, err = StorageConfig().Edit(ctx, model.StorageConfigEditInput{Id: good, Name: "好目录", Driver: "local", LocalPath: notADir, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "连通性") {
			return fmt.Errorf("the default config must not be changed to settings that fail the connectivity test, got %v", err)
		}
		saved, err := loadStorageConfigTx(ctx, tx, good)
		if err != nil || saved.LocalPath == notADir {
			return fmt.Errorf("a rejected edit must keep the working settings, got %+v %v", saved, err)
		}
		return nil
	})
}
