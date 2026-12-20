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
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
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
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"cms:doc:add", "cms:doc:edit"}); err != nil {
			return err
		}
		create := func(status int) error {
			return New().DocumentCreate(ctx, &model.CmsArticleCreateInput{CategoryId: categoryID.Int64(), Title: fmt.Sprintf("文档%d-%d", 0, status), Content: "正文", Status: status})
		}
		update := func(id int64, status int) error {
			return New().DocumentUpdate(ctx, &model.CmsArticleUpdateInput{Id: id, CmsArticleCreateInput: model.CmsArticleCreateInput{CategoryId: categoryID.Int64(), Title: fmt.Sprintf("文档%d-%d", id, status), Content: "正文", Status: status}})
		}
		if err := create(consts.StatusEnabled); err == nil {
			return fmt.Errorf("creating a published document without cms:doc:publish succeeded")
		}
		if err := update(documentID, consts.StatusEnabled); err == nil {
			return fmt.Errorf("publishing a draft through save without cms:doc:publish succeeded")
		}
		if err := update(documentID, 0); err != nil {
			return fmt.Errorf("editing a draft without changing its status must stay allowed: %w", err)
		}
		if err := create(0); err != nil {
			return fmt.Errorf("creating a draft must stay allowed: %w", err)
		}
		status, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Value("status")
		if err != nil || status.Int() != 0 {
			return fmt.Errorf("the draft status is %d after denied saves (err=%v)", status.Int(), err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"cms:doc:edit", "cms:doc:publish"}); err != nil {
			return err
		}
		if err := update(documentID, consts.StatusEnabled); err != nil {
			return fmt.Errorf("an editor with cms:doc:publish must be able to save and publish: %w", err)
		}
		return nil
	})
}

// 已发布的文档改内容会立即公开，只有编辑权限的账号不能改；草稿和已下线的文档照常可以改。
func TestPublishedDocumentEditsRequirePublishPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		documentID, err := insertDraftDocumentTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		categoryID, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Value("category_id")
		if err != nil {
			return err
		}
		save := func(title string, status int) error {
			return New().DocumentUpdate(ctx, &model.CmsArticleUpdateInput{Id: documentID, CmsArticleCreateInput: model.CmsArticleCreateInput{CategoryId: categoryID.Int64(), Title: title, Content: title, Status: status}})
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"cms:doc:edit", "cms:doc:publish"}); err != nil {
			return err
		}
		if err := save("已发布", consts.StatusEnabled); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"cms:doc:edit"}); err != nil {
			return err
		}
		if err := save("编辑员改写", consts.StatusEnabled); err == nil {
			return fmt.Errorf("an editor without cms:doc:publish rewrote a published document")
		}
		title, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Value("title")
		if err != nil || title.String() != "已发布" {
			return fmt.Errorf("the published document title is %q after a denied save (err=%v)", title.String(), err)
		}
		return nil
	})
}
