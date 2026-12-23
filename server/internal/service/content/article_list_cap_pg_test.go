package content

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 后台文章列表：已删除的文章不列；分类已删除的文章照常列出、分类名为空（连表的「未删除」写在连接条件里）。
// 列表是页面列表：总数先数到 pgmodel.ListTotalCap 条，后面的页照常能翻。
func TestArticleListSkipsDeletedArticlesAndCapsTheTotalPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("cap%d", snowflake.GenID())
		deletedCategory := snowflake.GenID()
		if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{Id: deletedCategory, TenantId: consts.DefaultTenantId, Name: prefix + "分类",
			Slug: prefix + "-category", Type: consts.CmsArticleType, Status: consts.StatusEnabled, DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		insert := func(slug string, categoryID int64, deleted bool) (int64, error) {
			id := snowflake.GenID()
			data := do.CmsArticle{Id: id, TenantId: consts.DefaultTenantId, CategoryId: categoryID, Title: prefix + slug, Slug: prefix + slug,
				Type: consts.CmsArticleType, Status: consts.StatusEnabled, CreatedBy: f.Actor}
			if deleted {
				data.DeletedAt = gtime.Now()
			}
			_, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(data).Insert()
			return id, err
		}
		visible, err := insert("-visible", deletedCategory, false)
		if err != nil {
			return err
		}
		if _, err := insert("-deleted", 0, true); err != nil {
			return err
		}
		list, err := New().ArticleList(ctx, &model.CmsArticleListInput{Page: 1, PageSize: 10, Status: -1, Keyword: prefix})
		if err != nil {
			return err
		}
		if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != visible || list.Items[0].CategoryName != "" {
			return fmt.Errorf("only the undeleted article is listed, without the deleted category's name, got total=%d %+v", list.Total, list.Items)
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO shared.cms_article (id, tenant_id, title, slug, type, status, created_by)
			SELECT $1::bigint + n, $2, $3::text, $3::text || '-' || n, $4, 1, $5 FROM generate_series(1, $6::int) AS n`,
			snowflake.GenID(), consts.DefaultTenantId, prefix+"-bulk", consts.CmsArticleType, f.Actor, pgmodel.ListTotalCap+1); err != nil {
			return err
		}
		list, err = New().ArticleList(ctx, &model.CmsArticleListInput{Page: 1, PageSize: 10, Status: -1})
		if err != nil {
			return err
		}
		if list.Total != pgmodel.ListTotalCap || len(list.Items) != 10 {
			return fmt.Errorf("the total must stop at the list cap %d, got total=%d items=%d", pgmodel.ListTotalCap, list.Total, len(list.Items))
		}
		deep, err := New().ArticleList(ctx, &model.CmsArticleListInput{Page: pgmodel.ListTotalCap/10 + 1, PageSize: 10, Status: -1})
		if err != nil || len(deep.Items) == 0 {
			return fmt.Errorf("rows past the capped total must stay reachable, got %+v err=%v", deep, err)
		}
		return nil
	})
}
