package access

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	systemcsvio "vogo/internal/service/system/csvio"
	"vogo/internal/test/bizfixture"
)

// restrictActorFields 让操作人只有一个全部数据范围的角色，并把这个角色的字段权限换成 codes。
func restrictActorFields(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, codes ...string) error {
	if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, nil); err != nil {
		return err
	}
	role, err := bizfixture.ActorRoleID(ctx, tx, f)
	if err != nil {
		return err
	}
	return bizfixture.SetRoleFieldPermissions(ctx, tx, role, codes...)
}

// 字段导出整份写进只有本进程能读的临时文件，写完才交给调用方，下载关闭后删除临时文件；对操作人隐藏的列不导出。
// 防的情形：导出边查边写进响应或内存，失败时把半份文件发出去；隐藏的姓名照样出现在导出文件里。
// 手机号默认隐藏，这里给了只读权限，用来确认按权限放出的列照常导出。
func TestFieldCSVDownloadStagesOnlyVisibleColumnsInAPrivateFilePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := restrictActorFields(ctx, tx, f, "system:user.realName:hidden", "system:user.phone:readonly"); err != nil {
			return err
		}
		download, _, err := PrepareFieldCSVDownload(ctx, "system:user", func(writer *systemcsvio.CsvDownloadWriter) error {
			if err := writer.Write([]string{"username", "real_name", "phone"}); err != nil {
				return err
			}
			return writer.Write([]string{"alice", "爱丽丝", "13800000000"})
		})
		if err != nil {
			return err
		}
		info, statErr := os.Stat(download.Path)
		content, readErr := io.ReadAll(download)
		if closeErr := download.Close(); closeErr != nil {
			return closeErr
		}
		if statErr != nil || info.Mode().Perm() != 0o600 {
			return fmt.Errorf("the export must be staged in a private temporary file, got %v err=%v", info, statErr)
		}
		if readErr != nil {
			return readErr
		}
		if got := string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))); got != "username,phone\nalice,13800000000\n" {
			return fmt.Errorf("hidden columns must be left out of the export, got %q", got)
		}
		if _, err := os.Stat(download.Path); !os.IsNotExist(err) {
			return fmt.Errorf("closing the download must remove its temporary file, got %v", err)
		}
		return nil
	})
}

// 导出按当前的字段权限复核：已经开始的导出里，某个导出列在中途变成隐藏，这次导出失败，不按开始时的权限把它导完。
// 防的情形：长时间的导出期间管理员收回了字段权限，文件里仍带着已经不让看的列。
func TestFieldCSVDownloadFailsWhenAnExportedColumnIsHiddenMidwayPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := restrictActorFields(ctx, tx, f); err != nil {
			return err
		}
		download, _, err := PrepareFieldCSVDownload(ctx, "system:user", func(writer *systemcsvio.CsvDownloadWriter) error {
			if err := writer.Write([]string{"username", "real_name"}); err != nil {
				return err
			}
			if err := writer.Write([]string{"alice", "爱丽丝"}); err != nil {
				return err
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			if err := restrictActorFields(ctx, tx, f, "system:user.realName:hidden"); err != nil {
				return err
			}
			return writer.Write([]string{"bob", "鲍勃"})
		})
		if download != nil {
			_ = download.Close()
		}
		if gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("an export must fail once one of its columns is hidden from the actor, got %v", err)
		}
		return nil
	})
}
