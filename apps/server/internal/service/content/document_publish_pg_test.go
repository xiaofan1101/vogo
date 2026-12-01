package content

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
)

// 发布文档单独要求 cms:doc:publish；只有新增或编辑权限的账号不能借保存接口直接发布、下线文档，只能保存草稿和改内容。
func TestDocumentSaveRequiresPublishPermissionToChangeStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		documentID, err := insertDraftDocumentTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		categoryID, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Value("category_id")
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeAll, []string{"cms:doc:add", "cms:doc:edit"}); err != nil {
			return err
		}
		save := func(id int64, status int) error {
			return Cms().DocumentSave(ctx, &model.CmsArticleEditInput{Id: id, CategoryId: categoryID.Int64(), Title: fmt.Sprintf("文档%d-%d", id, status), Content: "正文", Status: status})
		}
		if err := save(0, consts.StatusEnabled); err == nil {
			return fmt.Errorf("creating a published document without cms:doc:publish succeeded")
		}
		if err := save(documentID, consts.StatusEnabled); err == nil {
			return fmt.Errorf("publishing a draft through save without cms:doc:publish succeeded")
		}
		if err := save(documentID, 0); err != nil {
			return fmt.Errorf("editing a draft without changing its status must stay allowed: %w", err)
		}
		if err := save(0, 0); err != nil {
			return fmt.Errorf("creating a draft must stay allowed: %w", err)
		}
		status, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Value("status")
		if err != nil || status.Int() != 0 {
			return fmt.Errorf("the draft status is %d after denied saves (err=%v)", status.Int(), err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeAll, []string{"cms:doc:edit", "cms:doc:publish"}); err != nil {
			return err
		}
		if err := save(documentID, consts.StatusEnabled); err != nil {
			return fmt.Errorf("an editor with cms:doc:publish must be able to save and publish: %w", err)
		}
		return nil
	})
}
