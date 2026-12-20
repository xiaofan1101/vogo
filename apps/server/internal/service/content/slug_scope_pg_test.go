package content

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 文章和文档各自公开在不同的地址下，别名只需在同类内唯一：共用一个唯一索引时，只有文章权限的账号能借保存
// 是否报错探测范围外的文档草稿别名，也能抢先占用让文档保存失败。同类重复时返回明确的参数错误，不是内部错误。
func TestArticleAndDocumentSlugsAreUniquePerTypePostgres(t *testing.T) {
	// 唯一约束冲突会让所在事务失效，每个夹具事务只触发一次冲突。
	for _, duplicate := range []string{"article", "doc"} {
		t.Run(duplicate, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				documentID, err := insertDraftDocumentTx(ctx, tx, f.Actor)
				if err != nil {
					return err
				}
				document, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: documentID}).Fields("slug,category_id").One()
				if err != nil {
					return err
				}
				slug := document["slug"].String()
				if err := New().ArticleCreate(ctx, &model.CmsArticleCreateInput{Title: "同名文章", Slug: slug, Content: "正文"}); err != nil {
					return fmt.Errorf("an article must be able to reuse a document slug: %w", err)
				}
				if duplicate == "article" {
					err = New().ArticleCreate(ctx, &model.CmsArticleCreateInput{Title: "重复文章", Slug: slug, Content: "正文"})
				} else {
					err = New().DocumentCreate(ctx, &model.CmsArticleCreateInput{CategoryId: document["category_id"].Int64(), Title: fmt.Sprintf("重复文档%d", snowflake.GenID()), Slug: slug, Content: "正文"})
				}
				if err == nil || gerror.Code(err).Code() != consts.CodeParamInvalid {
					return fmt.Errorf("a duplicate %s slug must be a parameter error, got %v", duplicate, err)
				}
				return nil
			})
		})
	}
}
