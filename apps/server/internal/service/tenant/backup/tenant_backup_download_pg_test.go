package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	"vogo/internal/model"
	systemstorage "vogo/internal/service/system/storage"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 修复前对象存储里的备份用 publicBaseUrl 拼出永久公开地址，列表直接返回，下载也只是跳转过去：
// 只有“查看备份”权限的人也能匿名下载全量备份。现在对象私有，下载时校验权限后再签一个 300 秒的临时地址。
func TestObjectStorageBackupDownloadUsesAShortLivedSignedURLPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	raw, _ := json.Marshal(map[string]any{"tenant": map[string]any{"backup": map[string]any{"path": t.TempDir()}}})
	adapter, err := gcfg.NewAdapterContent(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	// 与真实请求一样经过操作日志中间件。
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1}), 0)
	storageId, err := systemstorage.StorageConfig().Edit(ctx, model.StorageConfigEditInput{
		Name: "备份下载测试", Driver: "s3", Endpoint: "https://s3.example.com", Bucket: "backups", Region: "us-east-1",
		AccessKey: "AKID", SecretKey: "SECRET", PublicBaseUrl: "https://public.example.com", Status: consts.StatusEnabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.sys_storage_config WHERE id=$1", storageId)
	})
	id := fmt.Sprint(snowflake.GenID())
	key := tenant + "/" + tenant + "-backup.json"
	if _, err = g.DB().Exec(ctx, `INSERT INTO public.tenant_backup_record (id,tenant_id,type,status,path,driver,object_key,storage_config_id) VALUES ($1,$2,'manual','success',$3,'s3',$4,$5)`,
		id, tenant, "/var/backups/"+tenant+"-backup.json", key, storageId); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_backup_record WHERE id=$1", id)
	})
	file, err := TenantBackup().Download(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := url.Parse(file.Url)
	// AWS S3 SDK 把桶名写在域名前面。
	if err != nil || signed.Host != "backups.s3.example.com" || signed.Query().Get("X-Amz-Expires") != "300" || signed.Query().Get("X-Amz-Signature") == "" {
		t.Fatalf("the download must be a short-lived signed URL, got %q", file.Url)
	}
	if strings.Contains(file.Url, "public.example.com") {
		t.Fatal("the download must not use the public base URL")
	}
	// 前端直接在浏览器里打开这个地址：必须让对象存储按附件下载并带上文件名，备份是 JSON 也不能在浏览器里直接显示。
	if disposition := signed.Query().Get("response-content-disposition"); !strings.HasPrefix(disposition, "attachment") || !strings.Contains(disposition, file.FileName) {
		t.Fatalf("the signed URL must download as %q, got %q", file.FileName, disposition)
	}
	if signed.Query().Get("response-content-type") != "application/octet-stream" {
		t.Fatalf("the signed URL must not let the browser render the file, got %q", signed.Query().Get("response-content-type"))
	}
}
