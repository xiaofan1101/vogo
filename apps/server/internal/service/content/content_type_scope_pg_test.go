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
	contentschema "vogo/internal/service/content/schema"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// insertDraftDocumentTx 在默认租户插入一个文档分类和一篇草稿文档，返回文档 ID。
func insertDraftDocumentTx(ctx context.Context, tx gdb.TX, actor int64) (int64, error) {
	categoryID, documentID := snowflake.GenID(), snowflake.GenID()
	if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
		Id: categoryID, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("范围分类%d", categoryID), Slug: fmt.Sprintf("scope-%d", categoryID),
		Type: contentschema.DocumentType, Status: consts.StatusEnabled, CreatedBy: actor,
	}).Insert(); err != nil {
		return 0, err
	}
	_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(do.CmsArticle{
		Id: documentID, TenantId: consts.DefaultTenantId, CategoryId: categoryID, Title: fmt.Sprintf("草稿文档%d", documentID),
		Slug: fmt.Sprintf("draft-doc-%d", documentID), Content: "草稿正文", Type: contentschema.DocumentType, Status: 0, CreatedBy: actor,
	}).Insert()
	return documentID, err
}

// 文章和文档同表：文章接口只能处理文章，不能借文档 ID 读取、修改、发布或删除文档，否则就绕过了 cms:doc:* 权限码。
func TestArticleEndpointsCannotTouchDocumentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		documentID, err := insertDraftDocumentTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		list, err := Cms().ArticleList(ctx, &model.CmsArticleListInput{Page: 1, PageSize: 100, Status: -1, Keyword: fmt.Sprintf("草稿文档%d", documentID)})
		if err != nil {
			return err
		}
		if len(list.Items) != 0 {
			return fmt.Errorf("the article list returned %d documents", len(list.Items))
		}
		if err := Cms().ArticleStatus(ctx, documentID, consts.StatusEnabled); err == nil {
			return fmt.Errorf("publishing a document through the article status endpoint succeeded")
		}
		if err := Cms().ArticleEdit(ctx, &model.CmsArticleEditInput{Id: documentID, Title: "改写", Content: "改写", Status: consts.StatusEnabled}); err == nil {
			return fmt.Errorf("editing a document through the article endpoint succeeded")
		}
		if err := Cms().ArticleDelete(ctx, []int64{documentID}); err == nil {
			return fmt.Errorf("deleting a document through the article endpoint succeeded")
		}
		stored, err := dao.CmsArticle.Ctx(ctx).TX(tx).Unscoped().Where(do.CmsArticle{Id: documentID}).Fields("title,type,status,deleted_at").One()
		if err != nil {
			return err
		}
		if stored["type"].String() != contentschema.DocumentType || stored["status"].Int() != 0 || !stored["deleted_at"].IsNil() || stored["title"].String() == "改写" {
			return fmt.Errorf("the document changed through article endpoints: %v", stored.Map())
		}
		return nil
	})
}
