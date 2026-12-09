package exporttask

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// exportFileContent 是测试导出文件的内容，长度与 insertStoredFile 登记的 12 字节一致。
const exportFileContent = "id,name\n1,a\n"

// errorKey 取出按编码创建的报错的编码，其他报错返回空串。
func errorKey(err error) string {
	message, ok := inputerror.Message(err)
	if !ok {
		return ""
	}
	return message.Key
}

// commitExportFile 在默认租户提交一个本地导出文件（文件放在 t.TempDir 里），测试结束删除登记记录。
// 下载在独立事务里打开文件，夹具事务里未提交的附件记录看不到，所以文件登记要先提交。
func commitExportFile(t *testing.T) int64 {
	t.Helper()
	pgtest.RequireDB(t)
	root := t.TempDir()
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId})
	var id int64
	if err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		id, err = insertStoredFile(ctx, tx, consts.DefaultTenantId, root, time.Now(), true)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.sys_attachment_delete_queue WHERE tenant_id=$1 AND attachment_id=$2",
			"DELETE FROM shared.sys_attachment WHERE tenant_id=$1 AND id=$2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, id); err != nil {
				t.Errorf("cleanup export file: %v", err)
			}
		}
	})
	dir := filepath.Join(root, consts.DefaultTenantId)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.csv", id)), []byte(exportFileContent), 0o600); err != nil {
		t.Fatal(err)
	}
	return id
}

// insertSucceededUserExport 在夹具事务里插入 owner 创建的、已生成好的用户导出任务：生成时数据范围为全部，文件只含用户名列。
func insertSucceededUserExport(ctx context.Context, tx gdb.TX, owner, attachmentID int64) (int64, error) {
	id := snowflake.GenID()
	query := map[string]any{"actorUserId": owner, "actorSessionVersion": 1, "filters": map[string]any{},
		"fieldRefs": []string{"system:user.username"}, "dataScope": map[string]any{"all": true}}
	_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user", Query: gjson.New(query),
		Status: "succeeded", AttachmentId: attachmentID, FileName: "users.csv", ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Hour)), CreatedBy: owner}).Insert()
	return id, err
}

// downloadContent 下载导出文件并读出全部内容。
func downloadContent(ctx context.Context, id int64) (string, error) {
	output, err := ExportTask().Download(ctx, id)
	if err != nil {
		return "", err
	}
	defer output.Reader.Close()
	content, err := io.ReadAll(output.Reader)
	return string(content), err
}

// 导出文件只能由创建任务的人下载：同租户的其他人（即使是超级管理员）下载别人的任务，按文件不存在处理。
func TestExportDownloadIsLimitedToTheTaskOwnerPostgres(t *testing.T) {
	attachmentID := commitExportFile(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, err := insertSucceededUserExport(ctx, tx, f.Actor, attachmentID)
		if err != nil {
			return err
		}
		others, err := insertSucceededUserExport(ctx, tx, f.User, attachmentID)
		if err != nil {
			return err
		}
		// 对照：同样的任务，提交人自己能下载到文件。
		if content, err := downloadContent(ctx, own); err != nil || content != exportFileContent {
			return fmt.Errorf("the owner must download the export file, got %q, %v", content, err)
		}
		if _, err := ExportTask().Download(ctx, others); errorKey(err) != "export.file_unavailable" {
			return fmt.Errorf("downloading another user's export must be rejected as unavailable, got %v", err)
		}
		return nil
	})
}

// 下载时重新检查导出按钮权限：任务生成后操作人的角色去掉了导出权限，旧文件不能再下载。
func TestExportDownloadRechecksTheExportPermissionPostgres(t *testing.T) {
	attachmentID := commitExportFile(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:export"}); err != nil {
			return err
		}
		id, err := insertSucceededUserExport(ctx, tx, f.Actor, attachmentID)
		if err != nil {
			return err
		}
		if content, err := downloadContent(ctx, id); err != nil || content != exportFileContent {
			return fmt.Errorf("with the export permission the file must download, got %q, %v", content, err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		if _, err := ExportTask().Download(ctx, id); errorKey(err) != "export.data_permission_revoked" {
			return fmt.Errorf("after the export permission is revoked the download must be rejected, got %v", err)
		}
		return nil
	})
}
