package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
)

// 启用（发布并投递）通知公告单独要求 system:notice:status；只有新增或编辑权限的账号保存时不能直接启用或停用。
func TestNoticeEditRequiresStatusPermissionToChangeStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeAll, []string{"system:notice:add", "system:notice:edit"}); err != nil {
			return err
		}
		edit := func(id int64, status int) error {
			return Notice().Edit(ctx, &model.NoticeEditInput{Id: id, Title: "公告", Content: "内容", Type: 1, TargetType: "all", Status: status})
		}
		if err := edit(0, 1); err == nil {
			return fmt.Errorf("creating an active notice without system:notice:status succeeded")
		}
		if err := edit(0, 2); err != nil {
			return fmt.Errorf("creating a disabled notice must stay allowed: %w", err)
		}
		id, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{CreatedBy: f.Actor}).OrderDesc("id").Value("id")
		if err != nil || id.Int64() == 0 {
			return fmt.Errorf("the disabled notice was not saved (err=%v)", err)
		}
		if err := edit(id.Int64(), 1); err == nil {
			return fmt.Errorf("activating a notice through edit without system:notice:status succeeded")
		}
		if err := edit(id.Int64(), 2); err != nil {
			return fmt.Errorf("editing a disabled notice must stay allowed: %w", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeAll, []string{"system:notice:edit", "system:notice:status"}); err != nil {
			return err
		}
		if err := edit(id.Int64(), 1); err != nil {
			return fmt.Errorf("an editor with system:notice:status must be able to save and activate: %w", err)
		}
		return nil
	})
}
